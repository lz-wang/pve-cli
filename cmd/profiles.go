package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/lz-wang/pve-cli/v3/internal/config"
	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
	"github.com/urfave/cli/v3"
)

// Only these read-only entry points accept multiple profiles.
func enableProfileQueries(commands []*cli.Command, prefix string, rebuild func() *cli.Command) {
	for _, command := range commands {
		path := strings.TrimSpace(prefix + " " + command.Name)
		switch path {
		case "status", "check", "guest ls", "storage usage", "task ls", "backup audit":
			wrapProfileQuery(command, path, rebuild)
		}
		enableProfileQueries(command.Commands, path, rebuild)
	}
}

// profileQueryKey marks the context of a single-profile child run issued by
// the multi-profile wrapper: its queries must report partial failures as
// incomplete, like a direct --all-profiles run does.
type profileQueryKey struct{}

// profileQueryComplete reports whether list queries must surface node
// failures instead of skipping them: direct --all-profiles/--profiles runs
// and the wrapper's per-profile children both require complete results.
func profileQueryComplete(ctx context.Context, c *cli.Command) bool {
	if complete, ok := ctx.Value(profileQueryKey{}).(bool); ok {
		return complete
	}
	return c.Bool("all-profiles") || c.IsSet("profiles")
}

func wrapProfileQuery(command *cli.Command, path string, rebuild func() *cli.Command) {
	command.Flags = append(command.Flags,
		&cli.BoolFlag{Name: "all-profiles", Usage: "query all configured profiles (read-only)"},
		&cli.StringSliceFlag{Name: "profiles", Usage: "profile names, comma-separated or repeatable"},
		&cli.IntFlag{Name: "workers", Value: 4, Usage: "parallel profile queries (1-8)"},
	)
	action := command.Action
	command.Action = func(ctx context.Context, c *cli.Command) error {
		if !c.Bool("all-profiles") && !c.IsSet("profiles") {
			return action(ctx, c)
		}
		if c.Bool("all-profiles") && c.IsSet("profiles") || c.String("profile") != "" {
			return fmt.Errorf("%w: choose --profile, --profiles or --all-profiles", pve.ErrInvalid)
		}
		if c.Int("workers") < 1 || c.Int("workers") > 8 {
			return fmt.Errorf("%w: workers must be 1..8", pve.ErrInvalid)
		}
		cfg, err := config.Load(c.String("config"))
		if err != nil {
			return err
		}
		names := []string{}
		if c.Bool("all-profiles") {
			for name := range cfg.Profiles {
				names = append(names, name)
			}
		} else {
			seen := map[string]bool{}
			for _, name := range c.StringSlice("profiles") {
				name = strings.TrimSpace(name)
				if name == "" {
					return fmt.Errorf("%w: empty profile name", pve.ErrInvalid)
				}
				if !seen[name] {
					names = append(names, name)
					seen[name] = true
				}
			}
		}
		if len(names) == 0 {
			return fmt.Errorf("%w: no profiles selected", pve.ErrInvalid)
		}
		sort.Strings(names)
		for _, name := range names {
			if _, ok := cfg.Profiles[name]; !ok {
				return fmt.Errorf("%w: unknown profile %q", pve.ErrInvalid, name)
			}
		}
		format := output.NormalizeFormat(stringFlag(c, "output"))
		if err := output.ValidateFormat(format); err != nil {
			return err
		}
		report := output.ProfileReport{Complete: true, Results: make([]output.ProfileResult, len(names))}
		jobs := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < c.Int("workers"); w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					row := output.ProfileResult{Profile: names[i], Complete: true}
					if err := ctx.Err(); err != nil {
						row.Complete = false
						row.Error = err.Error()
						report.Results[i] = row
						continue
					}
					// Each profile query runs on its own command tree with
					// captured writers, so concurrent queries share no mutable
					// framework state; the rebuild closure reproduces the same
					// constructor, dependencies and build info. The child runs
					// on a fresh context that only carries cancellation over
					// from the parent run: a command tree started with the
					// invoking context would adopt the wrapper's command as
					// its parent and write into the outer writers.
					var stdout, stderr bytes.Buffer
					app := rebuild()
					app.Writer = &stdout
					app.ErrWriter = &stderr
					childCtx, cancel := context.WithCancel(context.WithValue(context.Background(), profileQueryKey{}, true))
					go func() {
						select {
						case <-ctx.Done():
							cancel()
						case <-childCtx.Done():
						}
					}()
					err := app.Run(childCtx, profileQueryArgs(c, names[i]))
					cancel()
					if stdout.Len() > 0 {
						decoder := json.NewDecoder(&stdout)
						decoder.UseNumber()
						if e := decoder.Decode(&row.Data); e != nil {
							err = fmt.Errorf("decode profile result: %w", e)
						}
					}
					row.Data = profileNumbers(row.Data)
					if err != nil {
						row.Complete = false
						row.Error = err.Error()
					}
					if data, ok := row.Data.(map[string]any); ok {
						if complete, exists := data["complete"]; exists && complete == false {
							row.Complete = false
						}
					}
					if path == "check" {
						if rows, ok := row.Data.([]any); ok {
							for _, item := range rows {
								if check, ok := item.(map[string]any); ok && check["status"] == "unknown" {
									row.Complete = false
								}
							}
						}
					}
					report.Results[i] = row
				}
			}()
		}
		for i := range names {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
		for _, row := range report.Results {
			if !row.Complete {
				report.Complete = false
			}
		}
		err = output.Write(c.Root().Writer, format, report, func(w io.Writer) error {
			if path == "status" {
				return renderProfileStatus(w, report.Results)
			}
			for _, row := range report.Results {
				if _, e := fmt.Fprintf(w, "PROFILE %s (complete=%t)\n", row.Profile, row.Complete); e != nil {
					return e
				}
				if row.Data != nil {
					if e := renderProfileData(w, path, row.Data); e != nil {
						return e
					}
				}
				if row.Error != "" {
					if _, e := fmt.Fprintln(w, "ERROR:", row.Error); e != nil {
						return e
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if !report.Complete {
			return fmt.Errorf("profile query incomplete or checks failed")
		}
		return nil
	}
}

// profileQueryArgs rebuilds a single-profile invocation of the wrapped
// command: the same command path, every user-set flag from the current
// invocation, and the positional arguments, with the profile pinned to
// name and the output forced to JSON. The profile-selection flags and any
// output format are excluded so the child run executes exactly one
// profile.
func profileQueryArgs(c *cli.Command, name string) []string {
	skip := map[string]bool{"profile": true, "output": true, "o": true, "all-profiles": true, "profiles": true, "workers": true}
	args := []string{"pve"}
	lineage := c.Lineage()
	// lineage is child-to-root: walk from the command just below the root
	// down to the wrapped leaf to rebuild the subcommand path.
	for i := len(lineage) - 2; i >= 0; i-- {
		args = append(args, lineage[i].Name)
	}
	args = append(args, "--profile", name, "--output", "json")
	for _, cmd := range lineage {
		for _, flag := range cmd.Flags {
			if !flag.IsSet() {
				continue
			}
			names := flag.Names()
			if len(names) == 0 || skip[names[0]] {
				continue
			}
			switch value := flag.Get().(type) {
			case bool:
				// Forward the resolved value in = form: a bare --name would
				// always parse as true and invert an explicit =false
				// request, while a separated "--name true" would leave the
				// value behind as a positional argument.
				args = append(args, "--"+names[0]+"="+strconv.FormatBool(value))
			case []string:
				for _, item := range value {
					args = append(args, "--"+names[0], item)
				}
			case []int:
				for _, item := range value {
					args = append(args, "--"+names[0], strconv.Itoa(item))
				}
			default:
				args = append(args, "--"+names[0], fmt.Sprint(value))
			}
		}
	}
	return append(args, c.Args().Slice()...)
}

func renderProfileStatus(w io.Writer, results []output.ProfileResult) error {
	rows := make([]output.ProfileStatus, len(results))
	for i, result := range results {
		rows[i].Profile = result.Profile
		rows[i].Error = result.Error
		if result.Data == nil {
			continue
		}
		data, err := json.Marshal(result.Data)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &rows[i].Report); err != nil {
			return err
		}
	}
	return output.WriteProfileStatusTable(w, rows)
}

func renderProfileData(w io.Writer, path string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	switch path {
	case "check":
		var v []output.CheckRow
		if err = json.Unmarshal(b, &v); err == nil {
			return output.WriteCheckRows(w, "table", v)
		}
	case "guest ls":
		var v []output.GuestRow
		if err = json.Unmarshal(b, &v); err == nil {
			return output.WriteGuestRowsWithKind(w, "table", v)
		}
	case "storage usage":
		var v []output.StorageRow
		if err = json.Unmarshal(b, &v); err == nil {
			return output.WriteStorageUsageRows(w, "table", v)
		}
	case "backup audit":
		var v output.BackupAuditReport
		if err = json.Unmarshal(b, &v); err == nil {
			return output.WriteBackupAudit(w, "table", v)
		}
	case "task ls":
		var v []output.TaskRow
		if err = json.Unmarshal(b, &v); err == nil {
			return output.WriteTaskRows(w, "table", v)
		}
	default:
		_, err = fmt.Fprintln(w, string(b))
	}
	return err
}

// Keep integer values numeric in YAML as well as JSON.
func profileNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		if n, e := strconv.ParseInt(string(x), 10, 64); e == nil {
			return n
		}
		if n, e := strconv.ParseUint(string(x), 10, 64); e == nil {
			return n
		}
		n, _ := x.Float64()
		return n
	case []any:
		for i := range x {
			x[i] = profileNumbers(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = profileNumbers(x[k])
		}
	}
	return v
}
