package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

func TestEnglishOutputPreservesOriginalText(t *testing.T) {
	t.Setenv("LANG", "zh_CN.UTF-8")
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	const name = "报告-Été"
	const upid = "UPID:pve1:備份"
	cfg := writeTestConfig(t, "table")
	guest := &commandGuest{row: output.GuestRow{Kind: "vm", VMID: 9000, Node: "pve1"}, task: &commandTask{upid: upid}, cloneID: 101}
	backend := &commandBackend{nodes: []output.NodeRow{{Name: "pve1"}}, vmGuests: map[string]map[int]*commandGuest{"pve1": {9000: guest}}}
	var stdout, stderr bytes.Buffer
	run := func(args ...string) error {
		stdout.Reset()
		stderr.Reset()
		return RunWithDependencies(append([]string{"pve", "--config", cfg}, args...), "test", commandDeps(&stdout, &stderr, backend))
	}
	if err := run("--help"); err != nil || !strings.Contains(stdout.String(), "Personal HomeLab Proxmox VE CLI") || !strings.Contains(stdout.String(), "USAGE:") {
		t.Fatalf("help: %v, %q", err, stdout.String())
	}
	if err := run("config", "ls", "-o", "未知-Été"); ExitCode(err) != 2 || !strings.Contains(err.Error(), `invalid output format "未知-Été"`) || stdout.Len() != 0 {
		t.Fatalf("invalid format: %v, %q", err, stdout.String())
	}
	if err := confirmRollback(strings.NewReader(""), &stderr, "vm", 101, "节点", name); err == nil || err.Error() != "confirmation aborted" || stderr.String() != `rollback vm 101 on node 节点 to snapshot 报告-Été; type "报告-Été" to confirm: ` {
		t.Fatalf("confirmation: %v, %q", err, stderr.String())
	}
	for _, format := range []string{"table", "json"} {
		if err := run("vm", "clone", "9000", "--newid", "101", "--name", name, "--target", "pve2", "-o", format); err != nil {
			t.Fatal(err)
		}
		if stderr.String() != "task: "+upid+"\n" {
			t.Fatalf("progress: %q", stderr.String())
		}
		if format == "table" {
			for _, want := range []string{"NAME", "STATUS", "submitted", name, upid} {
				if !strings.Contains(stdout.String(), want) {
					t.Errorf("missing %q in %q", want, stdout.String())
				}
			}
			continue
		}
		var result map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &result); err != nil || result["name"] != name || result["task"] != upid || result["status"] != "submitted" {
			t.Fatalf("clone JSON: %v, %q", err, stdout.String())
		}
	}
}
