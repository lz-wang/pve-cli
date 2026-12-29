package pve

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	proxmox "github.com/luthermonson/go-proxmox"
	"github.com/lz-wang/pve-cli/v3/internal/output"
)

func TestTaskWarningHTTP(t *testing.T) {
	const upid = "UPID:n:00000001:00000002:60000000:vzstart:101:root@pam:"
	b := contractBackend(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/nodes/n/tasks/"+upid+"/status" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		fmt.Fprintf(w, `{"data":{"upid":%q,"node":"n","status":"stopped","exitstatus":"WARNINGS: 1","id":"101","type":"vzstart"}}`, upid)
	})
	task, err := b.TaskHandle(upid)
	if err != nil {
		t.Fatal(err)
	}
	var diag, stdout bytes.Buffer
	runner := TaskRunner{Wait: true, ErrWriter: &diag, ResultWriter: &stdout, Format: "json"}
	if err := runner.Handle(t.Context(), task); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil || got["status"] != "succeeded" || got["warning"] != "WARNINGS: 1" || got["task"] != upid || got["error"] != nil || !strings.Contains(diag.String(), "WARNINGS: 1") {
		t.Fatalf("%v %s %s", err, stdout.String(), diag.String())
	}
	row, err := NewTaskService(b, nil, false).Wait(t.Context(), upid, time.Second)
	if err != nil || row.Status != "ok" || row.ExitStatus != "WARNINGS: 1" || row.UPID != upid {
		t.Fatal(row, err)
	}
}

func TestTaskListWarning(t *testing.T) {
	row := taskRow(&proxmox.Task{Status: "WARNINGS: 12"})
	if row.Status != "ok" || row.ExitStatus != "WARNINGS: 12" || len(filterTaskRows([]output.TaskRow{row}, "ok", "")) != 1 {
		t.Fatal(row)
	}
}

func TestTaskWarningBoundary(t *testing.T) {
	for _, exit := range []string{"WARNINGS: 0", "WARNINGS: 1\n", "WARNINGS: -1", "WARNINGS: ", "WARNINGS: 1 failed", "ERROR: WARNINGS: 1", "WARNINGS: 1\nERROR"} {
		task := &fakeTask{upid: inspectID, exitStatus: exit, failed: true}
		result, err := (TaskRunner{Wait: true}).Execute(t.Context(), task)
		if !errors.Is(err, ErrTaskFailed) || result.Status != "failed" || normalizeTaskStatus("stopped", exit) != "error" {
			t.Fatal(exit, result, err)
		}
	}
	task := &fakeTask{upid: inspectID, exitStatus: "WARNINGS: 1", failed: true, waitErr: context.DeadlineExceeded}
	result, err := (TaskRunner{Wait: true}).Execute(t.Context(), task)
	if !errors.Is(err, ErrTaskTimeout) || result.Status != "unknown" {
		t.Fatal(result, err)
	}
}
