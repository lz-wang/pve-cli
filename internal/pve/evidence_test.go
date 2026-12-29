package pve

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/ssh"
)

const inspectID = "UPID:n:00000001:00000002:60000000:qmstart:101:root@pam:"

func TestInspectOperation(t *testing.T) {
	for _, tc := range []struct{ status, exit, meta, log, want string }{
		{"ok", "WARNINGS: 2", "", "TASK WARNINGS: 2", "succeeded"},
		{"ok", "WARNINGS: 2", "", "TASK ERROR: conflict", "unknown"},
		{"ok", "WARNINGS: 2", "", "TASK WARNINGS: 1", "unknown"},
		{"error", "failed", "", "TASK WARNINGS: 2", "unknown"},
		{"ok", "OK", "ctime=1", "", "succeeded"}, {"running", "", "", "", "running"}, {"error", "failure", "", "", "failed"},
		{"ok", "OK", "ctime=1800000000", "", "unknown"}, {"ok", "OK", "", "TASK ERROR: conflict", "unknown"}, {"ok", "", "", "", "unknown"},
	} {
		b := &restoreTestBackend{&fakeBackend{
			nodes:        []output.NodeRow{{Name: "n"}},
			taskByName:   map[string]output.TaskRow{inspectID: {UPID: inspectID, Node: "n", Type: "qmstart", ID: "101", StartTime: 0x60000000, Status: tc.status, ExitStatus: tc.exit}},
			taskLogPages: map[string][][]output.TaskLogRow{inspectID: {{{Text: tc.log}}}},
			vms:          map[string]map[int]*fakeGuest{"n": {101: {row: output.GuestRow{Kind: "vm", Node: "n", VMID: 101, Status: "stopped"}}}},
		}, map[string]any{"meta": tc.meta}}
		r, e := InspectOperation(context.Background(), b, "a", "n", "vm", 101, inspectID)
		if tc.want == "succeeded" && tc.exit == "WARNINGS: 2" && r.Reason != tc.exit {
			t.Fatalf("missing warning: %+v", r)
		}
		if r.Status != tc.want || (e == nil) != (tc.want == "succeeded") {
			t.Fatalf("%+v %v", r, e)
		}
	}
}

func TestInspectExpiredHTTP(t *testing.T) {
	calls := 0
	b := contractBackend(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.URL.Path != "/nodes/n/tasks/"+inspectID+"/status" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		http.Error(w, "PRIVATE", 403)
	})
	r, e := InspectOperation(context.Background(), b, "a", "n", "vm", 101, inspectID)
	if calls != 1 || r.Status != "unknown" || r.UPID != inspectID || !errors.Is(e, ErrUncertain) || strings.Contains(e.Error(), "PRIVATE") {
		t.Fatalf("%d %+v %v", calls, r, e)
	}
}

func TestReceiptLifecycle(t *testing.T) {
	ctx := context.Background()
	_, src, _, _, _ := workflowHarness(t)
	b := &transferTestAPI{src, map[string]error{"local": nil}}
	const id = "UPID:n150:00000001:00000002:60000000:vzdump:101:root@pam:"
	src.taskLogPages = map[string][][]output.TaskLogRow{id: {{{Text: "INFO: creating vzdump archive '/dump/" + transferName + "'"}}}}
	sum := strings.Repeat("a", 64)
	runner := newScriptedRunner().on("pvesm path "+transferVolid, ssh.Result{Stdout: "/dump/a"}).on("sha256sum /dump/a", ssh.Result{Stdout: sum})
	r := CreationReceipt(ctx, b, "src", output.BackupResult{Node: "n150", Kind: "lxc", VMID: 101, Storage: "local", Task: id, Status: "succeeded"}, runner, "n150")
	if r.Origin != "task_log" || r.SHA256 != sum || r.SourceVolid != transferVolid {
		t.Fatalf("%+v", r)
	}
	r.TargetProfile = "dst"
	src.storageByName = map[string]map[string]output.StorageRow{"n150": {"local": {Shared: true}}}
	check := func(want string, ok bool) {
		t.Helper()
		c, e := VerifyReceipt(ctx, b, "dst", *r, runner, "n150", true, time.Hour)
		if (e == nil) != ok || c.Content != want || ok && c.Independence != "shared_storage" {
			t.Fatalf("%+v %v", c, e)
		}
	}
	check("matched", true)
	r.SHA256 = strings.Repeat("b", 64)
	check("mismatch", false)
	r.SHA256 = sum
	r.TargetProfile = "wrong"
	check("unknown", false)
	r.TargetProfile = "dst"
	r.RecordedAt -= 7200
	check("unknown", false)
	r.RecordedAt += 7200
	src.backupRows = nil
	check("unknown", false)
}
