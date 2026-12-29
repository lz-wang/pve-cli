package pve

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

var evidenceNode = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]*$`)
var createdAt = regexp.MustCompile(`(?:^|,)ctime=([0-9]+)(?:,|$)`)

// InspectOperation keeps task history separate from the current guest occupying the ID.
func InspectOperation(ctx context.Context, b Backend, profile, node, kind string, id int, upid string) (output.Inspection, error) {
	r := output.Inspection{Profile: profile, Node: node, Kind: kind, VMID: id, UPID: upid, Status: "unknown", TaskStatus: "unknown", CurrentState: "unknown", Identity: "unconfirmed"}
	unknown := func(reason string) (output.Inspection, error) {
		r.Reason = reason
		return r, fmt.Errorf("%w: %s", ErrUncertain, reason)
	}
	info, e := ParseUPID(upid)
	if !evidenceNode.MatchString(node) || strings.ContainsAny(upid, "/?#\\\r\n") || e != nil || info.StartTime <= 0 || info.User == "" || profile == "" || info.Node != node || info.ID != strconv.Itoa(id) || id <= 0 {
		return unknown("missing or inconsistent task identity")
	}
	r.TaskType = info.Type
	switch kind {
	case "vm", "lxc":
	default:
		return unknown("expected vm or lxc")
	}
	prefix := map[string]string{"vm": "qm", "lxc": "vz"}[kind]
	if info.Type != "vzdump" && !strings.HasPrefix(info.Type, prefix) {
		return unknown("guest type conflicts with task")
	}
	tasks := NewTaskService(b, nil, false)
	task, e := tasks.Get(ctx, upid)
	if e != nil || (task.User != "" && task.User != info.User) || task.UPID != upid || task.Node != node || task.ID != info.ID || task.Type != info.Type || task.StartTime != info.StartTime {
		return unknown("task unavailable or inconsistent")
	}
	r.TaskStatus = task.Status
	logs, e := tasks.Log(ctx, upid, TaskLogOptions{})
	if e != nil {
		return unknown("cannot read task log")
	}
	matched := false
	for _, line := range logs {
		text := strings.TrimSpace(line.Text)
		marker, isMarker := strings.CutPrefix(text, "TASK ")
		if isMarker && taskSucceeded(marker) && (task.Status == "error" || task.Status == "ok" && task.ExitStatus != marker) {
			return unknown("task log conflicts with status")
		}
		if strings.HasPrefix(text, "TASK ERROR:") && task.Status == "ok" {
			return unknown("task log conflicts with status")
		}
		if info.Type == "vzdump" {
			if m := vzdumpArchiveMarker.FindStringSubmatch(text); m != nil {
				if inferBackupKind(m[1]) != kind || inferBackupVMID(0, m[1]) != uint64(id) {
					return unknown("archive identity conflicts with task")
				}
				matched = true
			}
		}
	}
	if info.Type == "vzdump" && !matched {
		return unknown("backup type unconfirmed")
	}
	svc := NewVMService(b, TaskRunner{}, nil, false)
	if kind == "lxc" {
		svc = NewLXCService(b, TaskRunner{}, nil, false)
	}
	row, e := svc.Get(ctx, id, node)
	if e != nil || row.Kind != kind || row.Node != node || row.VMID != uint64(id) || row.Status == "" || row.Status == "unknown" {
		return unknown("current guest unavailable")
	}
	r.CurrentState = row.Status
	if kind == "vm" {
		cfg, e := svc.NativeConfig(ctx, id, node)
		if e != nil {
			return unknown("cannot check VM metadata")
		}
		if m := createdAt.FindStringSubmatch(fmt.Sprint(cfg["meta"])); m != nil {
			t, err := strconv.ParseInt(m[1], 10, 64)
			if err != nil || t > info.StartTime {
				r.Identity = "possible_reuse"
				return unknown("VM metadata postdates task")
			}
		}
	}
	switch {
	case task.Status == "ok" && taskSucceeded(task.ExitStatus):
		if taskWarning.MatchString(task.ExitStatus) {
			r.Reason = task.ExitStatus
		}
		r.Status = "succeeded"
		return r, nil
	case task.Status == "error" && task.ExitStatus != "" && !taskSucceeded(task.ExitStatus):
		r.Status = "failed"
		return r, ErrTaskFailed
	case task.Status == "running" && task.ExitStatus == "":
		r.Status = "running"
		return r, ErrUncertain
	default:
		return unknown("task result unavailable or inconsistent")
	}
}
