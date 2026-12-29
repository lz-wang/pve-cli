package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/lz-wang/pve-cli/v3/internal/config"
	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
	"github.com/lz-wang/pve-cli/v3/internal/ssh"
)

type previewRunner struct{ writes int }

func (r *previewRunner) Run(_ context.Context, _ io.Reader, _, _ io.Writer, _ string, a ...string) (ssh.Result, error) {
	switch a[4] {
	case "stat":
		return ssh.Result{Stdout: `{"mount_id":8,"mountpoint":"/mnt/test","kind":"directory","exists":true,"mode":"0755"}`}, nil
	case "preflight":
		return ssh.Result{Stdout: "true"}, nil
	case "identity":
		return ssh.Result{Stdout: `{"custom":[],"unprivileged":true}`}, nil
	default:
		r.writes++
		return ssh.Result{ExitCode: 1}, nil
	}
}
func TestHostCommandPreviews(t *testing.T) {
	cfg := writeSSHTestConfig(t, "pve1")
	for _, tc := range []struct {
		cmd  string
		fail bool
	}{
		{"lxc mountpoint add 200 --source /mnt/test/app --target /app --expect-mount /mnt/test --transport ssh --backup=false --dry-run", false},
		{"lxc mountpoint add 200 --source /mnt/test/app --target /app --expect-mount /mnt/test --transport ssh --backup", true},
		{"lxc mountpoint add 200 --source /mnt/test/app --target /app --expect-mount /mnt/test --transport ssh", true},
		{"lxc mountpoint add 200 --source /mnt/test/app --target /app --expect-mount /mnt/test", true},
		{"lxc config set 200 --set mp0=/mnt/app,mp=/app,backup=0 --dry-run", false},
		{"node dir set /mnt/test/app --expect-mount /mnt/test --lxc 200 --container-uid 23 --container-gid 23 --mode 0700 --dry-run", false},
		{"node dir set /mnt/test/app --expect-mount /mnt/test --uid 12 --gid 12 --mode 0700", true},
		{"node dir set /mnt/test/app --expect-mount /mnt/test --uid 12 --gid 12 --mode 0700 --lxc 200", true},
	} {
		var out, diag bytes.Buffer
		runner := &previewRunner{}
		deps := execTestDeps(t, &out, &diag, runner)
		deps.Stdin = strings.NewReader("")
		backend, _ := deps.BackendFactory(config.Profile{}, pve.ClientOptions{})
		b := backend.(*commandBackend)
		b.guestConfigs = map[int]map[string]any{200: {"digest": strings.Repeat("b", 40)}}
		b.lxcGuests["pve1"][200].row.Status = "stopped"
		args := append([]string{"pve", "--config", cfg}, strings.Fields(tc.cmd)...)
		err := RunWithDependencies(append(args, "-o", "json"), "test", deps)
		if (err != nil) != tc.fail || runner.writes != 0 {
			t.Fatalf("%s: %v %s %s", tc.cmd, err, out.String(), diag.String())
		}
		if !tc.fail {
			var p output.ChangePlan
			if json.Unmarshal(out.Bytes(), &p) != nil || !p.DryRun || !p.Changed {
				t.Fatalf("%s %s", tc.cmd, out.String())
			}
		}
	}
}
