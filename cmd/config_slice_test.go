package cmd

import (
	"context"
	"testing"

	"github.com/urfave/cli/v3"
)

func TestNativePropertyFlags(t *testing.T) {
	for _, tc := range []struct{ kind, key, value string }{{"vm", "scsi0", "pool:32,discard=on,ssd=1"}, {"lxc", "mp0", "/mnt/data/app,mp=/data,backup=0"}, {"lxc", "net0", "name=eth0,bridge=vmbr0,ip=dhcp"}} {
		app := NewApp("test")
		set := findCommand(findCommand(findCommand(app.Commands, tc.kind).Commands, "config").Commands, "set")
		ran := false
		set.Action = func(_ context.Context, c *cli.Command) error {
			ran = true
			v, e := parseSetFlags(c.StringSlice("set"))
			if len(v) != 2 || v[tc.key] != tc.value || v["memory"] != "512" {
				t.Fatalf("%v %v", v, e)
			}
			return e
		}
		args := []string{"pve", tc.kind, "config", "set", "200", "--set", tc.key + "=" + tc.value, "--set", "memory=512"}
		if err := app.Run(t.Context(), normalizeArgs(app, args)); err != nil || !ran {
			t.Fatal(err)
		}
	}
}
