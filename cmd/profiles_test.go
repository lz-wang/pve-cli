package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/lz-wang/pve-cli/v3/internal/config"
	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/urfave/cli/v3"
)

func TestProfileQueriesPreservePartialResults(t *testing.T) {
	for _, format := range []string{"json", "yaml", "table"} {
		t.Run(format, func(t *testing.T) {
			var out bytes.Buffer
			var calls atomic.Int32
			err := RunWithDependencies([]string{"pve", "--config", writeTwoProfileConfig(t), "guest", "ls", "--all-profiles", "--workers", "2", "-o", format}, "test", Dependencies{Stdout: &out, Stderr: &bytes.Buffer{}, BackendFactory: func(profile config.Profile, _ pve.ClientOptions) (pve.Backend, error) {
				calls.Add(1)
				if strings.Contains(profile.Endpoint, "pve8845") {
					return nil, errors.New("offline")
				}
				return &commandBackend{nodes: []output.NodeRow{{Name: "n150"}}, vms: map[string][]output.GuestRow{"n150": {{Kind: "vm", VMID: 100, Node: "n150", Name: "test"}}}}, nil
			}})
			if err == nil || calls.Load() != 2 {
				t.Fatalf("err=%v calls=%d", err, calls.Load())
			}
			if !strings.Contains(out.String(), "n150") || !strings.Contains(out.String(), "offline") {
				t.Fatal(out.String())
			}
			if format == "json" {
				var r output.ProfileReport
				if e := json.Unmarshal(out.Bytes(), &r); e != nil {
					t.Fatal(e)
				}
				if r.Complete || len(r.Results) != 2 || !r.Results[0].Complete || r.Results[1].Complete {
					t.Fatalf("%+v", r)
				}
				rows := r.Results[0].Data.([]any)
				if rows[0].(map[string]any)["vmid"] != float64(100) {
					t.Fatal(rows)
				}
			}
		})
	}
}
func TestProfileSelectionRejectedBeforeConnections(t *testing.T) {
	for _, args := range [][]string{
		{"status", "--all-profiles", "--profiles", "n150"},
		{"--profile", "n150", "status", "--all-profiles"},
		{"status", "--profiles", "missing"},
		{"status", "--all-profiles", "--workers", "9"},
		{"guest", "start", "--all-profiles"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			err := RunWithDependencies(append([]string{"pve", "--config", writeTwoProfileConfig(t)}, args...), "test", Dependencies{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, BackendFactory: func(config.Profile, pve.ClientOptions) (pve.Backend, error) {
				t.Fatal("unexpected connection")
				return nil, nil
			}})
			if ExitCode(err) != 2 {
				t.Fatalf("%v exit=%d", err, ExitCode(err))
			}
		})
	}
}
func TestProfileQueriesRespectFiltersAndDeduplicate(t *testing.T) {
	var out bytes.Buffer
	var calls atomic.Int32
	err := RunWithDependencies([]string{"pve", "--config", writeTwoProfileConfig(t), "guest", "ls", "--profiles", "n150,n150", "--type", "vm", "--name", "keep", "-o", "json"}, "test", Dependencies{Stdout: &out, Stderr: &bytes.Buffer{}, BackendFactory: func(config.Profile, pve.ClientOptions) (pve.Backend, error) {
		calls.Add(1)
		return &commandBackend{nodes: []output.NodeRow{{Name: "n150"}}, vms: map[string][]output.GuestRow{"n150": {{Kind: "vm", VMID: 100, Name: "keep"}, {Kind: "vm", VMID: 101, Name: "drop"}}}}, nil
	}})
	if err != nil || calls.Load() != 1 || strings.Contains(out.String(), "drop") || !strings.Contains(out.String(), "keep") {
		t.Fatalf("%v %d %s", err, calls.Load(), out.String())
	}
}

func TestProfileQueriesWorkerLimit(t *testing.T) {
	for _, workers := range []int{1, 2} {
		t.Run(strconv.Itoa(workers), func(t *testing.T) {
			var active, maxActive atomic.Int32
			entered := make(chan struct{}, 2)
			release := make(chan struct{})
			done := make(chan error, 1)
			var out bytes.Buffer
			deps := Dependencies{Stdout: &out, Stderr: &bytes.Buffer{}, BackendFactory: func(config.Profile, pve.ClientOptions) (pve.Backend, error) {
				now := active.Add(1)
				for old := maxActive.Load(); now > old; old = maxActive.Load() {
					if maxActive.CompareAndSwap(old, now) {
						break
					}
				}
				entered <- struct{}{}
				<-release
				active.Add(-1)
				return &commandBackend{nodes: []output.NodeRow{{Name: "n"}}}, nil
			}}
			args := []string{"pve", "--config", writeTwoProfileConfig(t), "guest", "ls", "--all-profiles", "--workers", strconv.Itoa(workers), "-o", "json"}
			go func() { done <- RunWithDependencies(args, "test", deps) }()
			for i := 0; i < workers; i++ {
				select {
				case <-entered:
				case <-time.After(5 * time.Second):
					close(release)
					t.Fatal("workers did not start")
				}
			}
			close(release)
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("workers did not finish")
			}
			if maxActive.Load() != int32(workers) {
				t.Fatalf("max active %d, workers %d", maxActive.Load(), workers)
			}
		})
	}
}
func TestProfileQueriesCancellation(t *testing.T) {
	var out bytes.Buffer
	app := NewAppWithDependencies("test", Dependencies{Stdout: &out, Stderr: &bytes.Buffer{}, BackendFactory: func(config.Profile, pve.ClientOptions) (pve.Backend, error) {
		t.Fatal("cancelled query connected")
		return nil, nil
	}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := app.Run(ctx, []string{"pve", "--config", writeTwoProfileConfig(t), "guest", "ls", "--all-profiles", "-o", "json"})
	var r output.ProfileReport
	if err == nil || json.Unmarshal(out.Bytes(), &r) != nil || r.Complete || len(r.Results) != 2 {
		t.Fatalf("%v %s", err, out.String())
	}
	for _, row := range r.Results {
		if row.Complete || !strings.Contains(row.Error, "canceled") {
			t.Fatalf("%+v", row)
		}
	}
}
func TestProfileQueriesDoNotHideNodeFailures(t *testing.T) {
	for _, command := range [][]string{{"storage", "usage"}, {"task", "ls"}} {
		var out bytes.Buffer
		b := &commandBackend{nodes: []output.NodeRow{{Name: "good"}, {Name: "bad"}}, storageErrs: map[string]error{"bad": errors.New("storage denied")}, taskErrs: map[string]error{"bad": errors.New("task denied")}}
		args := append([]string{"pve", "--config", writeTwoProfileConfig(t)}, command...)
		args = append(args, "--all-profiles", "-o", "json")
		err := RunWithDependencies(args, "test", Dependencies{Stdout: &out, Stderr: &bytes.Buffer{}, BackendFactory: func(config.Profile, pve.ClientOptions) (pve.Backend, error) { return b, nil }})
		var r output.ProfileReport
		if err == nil || json.Unmarshal(out.Bytes(), &r) != nil || r.Complete {
			t.Fatalf("%v %s", err, out.String())
		}
		for _, row := range r.Results {
			if row.Complete || !strings.Contains(row.Error, "denied") {
				t.Fatalf("%+v", row)
			}
		}
	}
}

// TestProfileQueryArgsForwardBoolValues locks the argument reconstruction of
// the multi-profile wrapper: a set bool flag must be forwarded as its actual
// value (--name=true or --name=false), because a bare --name always parses as
// true and would invert an explicit ascending/descending or strict request.
// The tree is a minimal real cli/v3 parent-child invocation; nothing connects
// to a PVE endpoint.
func TestProfileQueryArgsForwardBoolValues(t *testing.T) {
	for _, tc := range []struct {
		name   string
		argv   []string
		assert func(t *testing.T, args []string)
	}{
		{"omitted", []string{"pve", "guest", "ls"}, func(t *testing.T, args []string) {
			if hasForwardedFlag(args, "desc") {
				t.Fatalf("unset --desc must stay omitted: %q", args)
			}
		}},
		{"explicit false", []string{"pve", "--verbose=false", "guest", "ls", "--desc=false"}, func(t *testing.T, args []string) {
			if forwardedFlagValue(args, "desc") != "false" {
				t.Fatalf("--desc=false must be forwarded by value: %q", args)
			}
			if forwardedFlagValue(args, "verbose") != "false" {
				t.Fatalf("root --verbose=false must be forwarded by value: %q", args)
			}
		}},
		{"explicit true", []string{"pve", "guest", "ls", "--desc=true"}, func(t *testing.T, args []string) {
			if forwardedFlagValue(args, "desc") != "true" {
				t.Fatalf("--desc=true must be forwarded by value: %q", args)
			}
		}},
		{"bare flag", []string{"pve", "guest", "ls", "--desc"}, func(t *testing.T, args []string) {
			if forwardedFlagValue(args, "desc") != "true" {
				t.Fatalf("bare --desc must be forwarded as --desc=true: %q", args)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var forwarded []string
			ls := &cli.Command{
				Name:  "ls",
				Flags: []cli.Flag{&cli.BoolFlag{Name: "desc"}},
				Action: func(_ context.Context, c *cli.Command) error {
					forwarded = profileQueryArgs(c, "demo")
					return nil
				},
			}
			guest := &cli.Command{Name: "guest", Commands: []*cli.Command{ls}}
			root := &cli.Command{Name: "pve", Flags: []cli.Flag{&cli.BoolFlag{Name: "verbose"}}, Commands: []*cli.Command{guest}}
			if err := root.Run(context.Background(), tc.argv); err != nil {
				t.Fatalf("run %v: %v", tc.argv, err)
			}
			if len(forwarded) < 3 || forwarded[0] != "pve" || forwarded[1] != "guest" || forwarded[2] != "ls" {
				t.Fatalf("command path not rebuilt: %q", forwarded)
			}
			if forwardedFlagValue(forwarded, "profile") != "demo" || forwardedFlagValue(forwarded, "output") != "json" {
				t.Fatalf("child profile/output injection changed: %q", forwarded)
			}
			tc.assert(t, forwarded)
		})
	}
}

func hasForwardedFlag(args []string, name string) bool {
	for _, arg := range args {
		if arg == "--"+name || strings.HasPrefix(arg, "--"+name+"=") {
			return true
		}
	}
	return false
}

func forwardedFlagValue(args []string, name string) string {
	prefix := "--" + name + "="
	for _, arg := range args {
		if strings.HasPrefix(arg, prefix) {
			return strings.TrimPrefix(arg, prefix)
		}
	}
	for i, arg := range args {
		if arg == "--"+name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// boolFlagForms enumerates the four spellings of a bool flag; each entry also
// carries the value a single-profile run resolves for that spelling, which
// the multi-profile child must reproduce exactly.
func boolFlagForms(name string) []struct {
	label string
	flag  string
	want  bool
} {
	return []struct {
		label string
		flag  string
		want  bool
	}{
		{"omitted", "", false},
		{"explicit false", "--" + name + "=false", false},
		{"explicit true", "--" + name + "=true", true},
		{"bare flag", "--" + name, true},
	}
}

func withFormFlag(args []string, flag string) []string {
	if flag == "" {
		return args
	}
	return append(args, flag)
}

func runOfflineCommand(t *testing.T, args []string, backend pve.Backend) string {
	t.Helper()
	var out bytes.Buffer
	err := RunWithDependencies(args, "test", Dependencies{Stdout: &out, Stderr: &bytes.Buffer{}, BackendFactory: func(config.Profile, pve.ClientOptions) (pve.Backend, error) {
		return backend, nil
	}})
	if err != nil {
		t.Fatalf("run %v: %v", args, err)
	}
	return out.String()
}

func intValue(v any) int {
	switch n := v.(type) {
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	}
	return -1
}

func rowOrder(t *testing.T, rows any, key string) []string {
	t.Helper()
	items, ok := rows.([]any)
	if !ok {
		t.Fatalf("unexpected rows payload %T", rows)
	}
	order := make([]string, 0, len(items))
	for _, item := range items {
		row, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("unexpected row %T", item)
		}
		if s, ok := row[key].(string); ok {
			order = append(order, s)
		} else {
			order = append(order, strconv.Itoa(intValue(row[key])))
		}
	}
	return order
}

func singleRunRows(t *testing.T, out string) []any {
	t.Helper()
	var rows []any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func profileRunRows(t *testing.T, out string) []any {
	t.Helper()
	var report output.ProfileReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Results) != 1 || !report.Results[0].Complete {
		t.Fatalf("incomplete profile report: %s", out)
	}
	rows, ok := report.Results[0].Data.([]any)
	if !ok {
		t.Fatalf("unexpected profile payload %T", report.Results[0].Data)
	}
	return rows
}

func wantOrder(want []int) []string {
	order := make([]string, 0, len(want))
	for _, v := range want {
		order = append(order, strconv.Itoa(v))
	}
	return order
}

// TestProfileQueriesDescMatchesSingleProfile compares guest ls and storage
// usage ordering between a direct single-profile run and the wrapper's child
// invocation for all four bool spellings of --desc.
func TestProfileQueriesDescMatchesSingleProfile(t *testing.T) {
	ascending := []int{100, 200, 300}
	descending := []int{300, 200, 100}
	for _, form := range boolFlagForms("desc") {
		want := ascending
		if form.want {
			want = descending
		}
		t.Run("guest ls "+form.label, func(t *testing.T) {
			backend := func() pve.Backend {
				return &commandBackend{nodes: []output.NodeRow{{Name: "n150"}}, vms: map[string][]output.GuestRow{"n150": {
					{Kind: "vm", VMID: 300, Node: "n150", Name: "c"},
					{Kind: "vm", VMID: 100, Node: "n150", Name: "a"},
					{Kind: "vm", VMID: 200, Node: "n150", Name: "b"},
				}}}
			}
			single := runOfflineCommand(t, withFormFlag([]string{"pve", "--config", writeTestConfig(t, "json"), "guest", "ls", "-o", "json"}, form.flag), backend())
			multi := runOfflineCommand(t, withFormFlag([]string{"pve", "--config", writeTwoProfileConfig(t), "guest", "ls", "--profiles", "n150", "-o", "json"}, form.flag), backend())
			if got := rowOrder(t, singleRunRows(t, single), "vmid"); !equalStringSlices(got, wantOrder(want)) {
				t.Fatalf("single-profile order = %v, want %v", got, want)
			}
			if got := rowOrder(t, profileRunRows(t, multi), "vmid"); !equalStringSlices(got, wantOrder(want)) {
				t.Fatalf("multi-profile order = %v, want %v (single/multi mismatch)", got, want)
			}
		})
	}
	for _, form := range boolFlagForms("desc") {
		want := []string{"astore", "mstore", "zstore"}
		if form.want {
			want = []string{"zstore", "mstore", "astore"}
		}
		t.Run("storage usage "+form.label, func(t *testing.T) {
			backend := func() pve.Backend {
				return &commandBackend{nodes: []output.NodeRow{{Name: "n150"}}, storages: map[string][]output.StorageRow{"n150": {
					{Node: "n150", Storage: "zstore", Type: "dir", Active: true, Enabled: true},
					{Node: "n150", Storage: "astore", Type: "dir", Active: true, Enabled: true},
					{Node: "n150", Storage: "mstore", Type: "dir", Active: true, Enabled: true},
				}}}
			}
			single := runOfflineCommand(t, withFormFlag([]string{"pve", "--config", writeTestConfig(t, "json"), "storage", "usage", "--sort", "name", "-o", "json"}, form.flag), backend())
			multi := runOfflineCommand(t, withFormFlag([]string{"pve", "--config", writeTwoProfileConfig(t), "storage", "usage", "--sort", "name", "--profiles", "n150", "-o", "json"}, form.flag), backend())
			if got := rowOrder(t, singleRunRows(t, single), "storage"); !equalStringSlices(got, want) {
				t.Fatalf("single-profile order = %v, want %v", got, want)
			}
			if got := rowOrder(t, profileRunRows(t, multi), "storage"); !equalStringSlices(got, want) {
				t.Fatalf("multi-profile order = %v, want %v (single/multi mismatch)", got, want)
			}
		})
	}
}

// TestProfileQueriesStrictMatchesSingleProfile compares the check exit code
// of warning-only results between single-profile and multi-profile runs for
// all four spellings of --strict.
func TestProfileQueriesStrictMatchesSingleProfile(t *testing.T) {
	for _, form := range boolFlagForms("strict") {
		t.Run(form.label, func(t *testing.T) {
			backend := func() pve.Backend {
				return &commandBackend{
					nodes:    []output.NodeRow{{Name: "n150", Status: "online", CPU: 0.1, Mem: 100, MaxMem: 1000}},
					storages: map[string][]output.StorageRow{"n150": {{Node: "n150", Storage: "backup", Active: true, Enabled: true, UsedFraction: 0.87}}},
				}
			}
			for _, mode := range []struct {
				label string
				args  []string
			}{
				{"single", withFormFlag([]string{"pve", "--config", writeTestConfig(t, "json"), "check", "-o", "json"}, form.flag)},
				{"multi", withFormFlag([]string{"pve", "--config", writeTwoProfileConfig(t), "check", "--profiles", "n150", "-o", "json"}, form.flag)},
			} {
				var out bytes.Buffer
				err := RunWithDependencies(mode.args, "test", Dependencies{Stdout: &out, Stderr: &bytes.Buffer{}, BackendFactory: func(config.Profile, pve.ClientOptions) (pve.Backend, error) {
					return backend(), nil
				}})
				if (err != nil) != form.want {
					t.Fatalf("%s %s: err=%v, want failure=%t (out=%s)", mode.label, form.label, err, form.want, out.String())
				}
			}
		})
	}
}

// TestProfileQueriesIncludeTemplatesMatchesSingleProfile compares backup
// audit template visibility between single-profile and multi-profile runs
// for all four spellings of --include-templates.
func TestProfileQueriesIncludeTemplatesMatchesSingleProfile(t *testing.T) {
	for _, form := range boolFlagForms("include-templates") {
		t.Run(form.label, func(t *testing.T) {
			backend := func() pve.Backend {
				return &commandBackend{
					nodes: []output.NodeRow{{Name: "n150"}},
					vms: map[string][]output.GuestRow{"n150": {
						{Kind: "vm", VMID: 100, Node: "n150", Name: "tpl-guest"},
						{Kind: "vm", VMID: 200, Node: "n150", Name: "live-guest"},
					}},
					guestConfigs: map[int]map[string]any{
						100: {"template": 1},
						200: {},
					},
				}
			}
			for _, mode := range []struct {
				label string
				args  []string
			}{
				{"single", withFormFlag([]string{"pve", "--config", writeTestConfig(t, "json"), "backup", "audit", "-o", "json"}, form.flag)},
				{"multi", withFormFlag([]string{"pve", "--config", writeTwoProfileConfig(t), "backup", "audit", "--profiles", "n150", "-o", "json"}, form.flag)},
			} {
				out := runOfflineCommand(t, mode.args, backend())
				if strings.Contains(out, "tpl-guest") != form.want {
					t.Fatalf("%s %s: template visible=%t, want %t (out=%s)", mode.label, form.label, strings.Contains(out, "tpl-guest"), form.want, out)
				}
				if !strings.Contains(out, "live-guest") {
					t.Fatalf("%s %s: regular guest missing (out=%s)", mode.label, form.label, out)
				}
			}
		})
	}
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCombinedProfileTables(t *testing.T) {
	path := writeTwoProfileConfig(t)
	for _, tc := range []struct{ command, want string }{
		{"guest ls", "2 running"},
		{"check", "node-online"},
		{"storage usage", "81%"},
		{"task ls", "ok, 1 warn"},
		{"backup audit", "2 missing"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			backend := &commandBackend{
				nodes:        []output.NodeRow{{Name: "n1", Status: "online", MaxMem: 2 << 30}},
				vms:          map[string][]output.GuestRow{"n1": {{Kind: "vm", VMID: 100, Node: "n1", Name: "web", Status: "running"}}},
				guestConfigs: map[int]map[string]any{100: {}},
				taskRows:     map[string][]output.TaskRow{"n1": {{Node: "n1", Type: "vzdump", UPID: "UPID:n1:example", Status: "ok", ExitStatus: "WARNINGS: 1"}}},
				storages:     map[string][]output.StorageRow{"n1": {{Node: "n1", Storage: "local", Enabled: true, Active: true, Total: 100, UsedFraction: .81}}},
			}
			args := append([]string{"pve", "--config", path}, strings.Fields(tc.command)...)
			got := runOfflineCommand(t, append(args, "--all-profiles", "--workers", "1"), backend)
			if !strings.Contains(got, "n150") || !strings.Contains(got, "pve8845") || !strings.Contains(got, tc.want) || strings.Contains(got, "complete=") || strings.Contains(got, "\x1b") {
				t.Fatalf("unexpected combined output:\n%s", got)
			}
		})
	}
}
