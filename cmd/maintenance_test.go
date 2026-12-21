package cmd

import (
	"bytes"
	"github.com/lz-wang/pve-cli/v3/internal/output"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaintenanceRecovery(t *testing.T) {
	b := &commandBackend{nodes: []output.NodeRow{{Name: "n", Status: "online"}}, lxcs: map[string][]output.GuestRow{"n": {{Kind: "lxc", VMID: 200, Node: "n", Status: "running"}}}, guestConfigs: map[int]map[string]any{200: {"onboot": 1, "dev0": "/dev/test"}}}
	var out bytes.Buffer
	args := []string{"pve", "--config", writeTwoProfileConfig(t), "--profile", "n150", "node", "maintenance", "n", "-o", "json"}
	run := func() error {
		out.Reset()
		return RunWithDependencies(args, "test", commandDeps(&out, &bytes.Buffer{}, b))
	}
	if e := run(); e != nil || !strings.Contains(out.String(), "dependency") {
		t.Fatalf("%v %s", e, out.String())
	}
	f := filepath.Join(t.TempDir(), "before.json")
	if e := os.WriteFile(f, out.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	args = append(args, "--baseline", f)
	b.lxcs["n"][0].Status = "stopped"
	if e := run(); e == nil || !strings.Contains(out.String(), "recovery") {
		t.Fatalf("%v %s", e, out.String())
	}
}

func TestRejectTruncatedMaintenance(t *testing.T) {
	b := &commandBackend{nodes: []output.NodeRow{{Name: "n", Status: "online"}}}
	f := filepath.Join(t.TempDir(), "before.json")
	if err := os.WriteFile(f, []byte(`[{"check":"node","resource":"n150/n","status":"ok"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if RunWithDependencies([]string{"pve", "--config", writeTwoProfileConfig(t), "--profile", "n150", "node", "maintenance", "n", "--baseline", f}, "test", commandDeps(&bytes.Buffer{}, &bytes.Buffer{}, b)) == nil {
		t.Fatal("accepted truncated report")
	}
}
