package pve

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

// Ask for active tasks explicitly. A paginated history can omit long jobs.
type ActiveTaskReader interface {
	ActiveTasks(context.Context, string) ([]output.TaskRow, error)
}

func (b *ProxmoxBackend) ActiveTasks(ctx context.Context, node string) ([]output.TaskRow, error) {
	var rows []output.TaskRow
	e := b.client.Get(ctx, "/nodes/"+url.PathEscape(node)+"/tasks?source=active&limit=0", &rows)
	return rows, ClassifyError(e)
}

func Maintenance(ctx context.Context, b Backend, profile, node string, baseline []output.CheckRow) ([]output.CheckRow, error) {
	root := profile + "/" + node
	rows := []output.CheckRow{}
	failed := false
	add := func(check, resource string, status output.DoctorStatus, msg string) {
		rows = append(rows, output.CheckRow{Check: check, Resource: resource, Status: status, Message: msg})
		if status == output.DoctorStatusFail || status == output.DoctorStatusUnknown {
			failed = true
		}
	}
	if baseline != nil && !validBaseline(baseline, root) {
		return nil, fmt.Errorf("%w: expected complete maintenance baseline for %s", ErrInvalid, root)
	}
	nodes, e := b.Nodes(ctx)
	online := false
	for _, n := range nodes {
		if n.Name == node && n.Status == "online" {
			online = true
		}
	}
	if e != nil || !online {
		add("node", root, output.DoctorStatusUnknown, "online state unavailable")
		return rows, ErrUnavailable
	}
	add("node", root, output.DoctorStatusOK, "online")
	add("access", root, output.DoctorStatusWarn, "verify independent console access and gateway/DNS dependencies before reboot")
	var tasks []output.TaskRow
	if a, ok := b.(ActiveTaskReader); ok {
		tasks, e = a.ActiveTasks(ctx, node)
	} else {
		tasks, e = NewTaskService(b, nil, false).List(ctx, TaskListOptions{Node: node, Status: TaskStatusRunning})
	}
	if e != nil {
		add("tasks", root, output.DoctorStatusUnknown, "active tasks unavailable")
	} else {
		for _, t := range tasks {
			add("task", t.UPID, output.DoctorStatusFail, "wait for "+t.Type+" to finish")
		}
	}
	guests, e := NewGuestAggregateService(b, nil, false).List(ctx, GuestListOptions{Node: node, Type: GuestTypeAll, RequireComplete: true})
	if e != nil {
		add("inventory", root, output.DoctorStatusUnknown, "guest inventory unavailable")
		return rows, ErrUnavailable
	}
	reader, ok := b.(NativeConfigBackend)
	running := map[string]bool{}
	for _, g := range guests {
		key := fmt.Sprintf("%s/%s/%d", root, g.Kind, g.VMID)
		running[key] = g.Status == "running"
		status := output.DoctorStatusOK
		if !running[key] && g.Status != "stopped" {
			status = output.DoctorStatusUnknown
		}
		add("guest", key, status, g.Status)
		if !ok {
			add("config", key, output.DoctorStatusUnknown, "configuration unavailable")
			continue
		}
		cfg, err := reader.GuestConfig(ctx, g.Kind, node, int(g.VMID))
		if err != nil || len(cfg) == 0 {
			add("config", key, output.DoctorStatusUnknown, "configuration unavailable")
			continue
		}
		on := fmt.Sprint(cfg["onboot"])
		startup := fmt.Sprint(cfg["startup"])
		if cfg["onboot"] == nil {
			on = "0"
		}
		if cfg["startup"] == nil {
			startup = "default"
		}
		status = output.DoctorStatusOK
		if running[key] && on != "1" && on != "true" {
			status = output.DoctorStatusWarn
		}
		add("startup", key, status, fmt.Sprintf("%s onboot=%s startup=%s", g.Name, on, startup))
		for _, finding := range backupConfigFindings(cfg) {
			add("dependency", key, output.DoctorStatusWarn, finding)
		}
	}
	add("inventory", root, output.DoctorStatusOK, strconv.Itoa(len(guests)))
	for _, row := range baseline {
		if row.Status == output.DoctorStatusUnknown || row.Status == output.DoctorStatusFail {
			return rows, fmt.Errorf("%w: incomplete or blocked baseline", ErrInvalid)
		}
		if row.Check != "guest" || !strings.HasPrefix(row.Resource, root+"/") {
			continue
		}
		now, found := running[row.Resource]
		if !found || now != (row.Message == "running") {
			add("recovery", row.Resource, output.DoctorStatusFail, "missing or state changed since "+row.Message)
		}
	}
	if failed {
		return rows, fmt.Errorf("%w: maintenance checks incomplete or blocked", ErrConflict)
	}
	return rows, nil
}

func validBaseline(rows []output.CheckRow, root string) bool {
	if len(rows) < 3 || rows[0].Check != "node" || rows[0].Resource != root || rows[0].Status != "ok" || rows[1].Check != "access" || rows[1].Resource != root {
		return false
	}
	last := rows[len(rows)-1]
	seen := map[string]bool{}
	current := ""
	for _, r := range rows[2 : len(rows)-1] {
		switch r.Check {
		case "guest":
			parts := strings.Split(strings.TrimPrefix(r.Resource, root+"/"), "/")
			if !strings.HasPrefix(r.Resource, root+"/") || len(parts) != 2 || (parts[0] != "vm" && parts[0] != "lxc") || r.Status != "ok" || (r.Message != "running" && r.Message != "stopped") {
				return false
			}
			if id, e := strconv.Atoi(parts[1]); e != nil || id <= 0 {
				return false
			}
			if _, ok := seen[r.Resource]; ok {
				return false
			}
			current = r.Resource
			seen[current] = false
		case "startup", "dependency":
			if current == "" || r.Resource != current {
				return false
			}
			if r.Check == "startup" {
				if seen[current] {
					return false
				}
				seen[current] = true
			}
		default:
			return false
		}
	}
	for _, r := range rows {
		if r.Status != "ok" && r.Status != "warn" {
			return false
		}
	}
	for _, complete := range seen {
		if !complete {
			return false
		}
	}
	return last.Check == "inventory" && last.Resource == root && last.Status == "ok" && last.Message == strconv.Itoa(len(seen))
}
