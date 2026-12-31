package output

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

func TestProfileStatusTable(t *testing.T) {
	const now = 1800000000
	const gib = 1 << 30
	profile := func(name string, cpu float64, mem, limit, uptime uint64, guests GuestSummary, backups BackupSummary, local, lvm uint64) ProfileStatus {
		node := "pve-" + name
		return ProfileStatus{Profile: name, Report: StatusReport{
			Complete: true,
			Nodes:    NodeSummary{Rows: []NodeRow{{Name: node, Status: "online", CPU: cpu, Mem: mem, MaxMem: limit, Uptime: uptime}}},
			Guests:   guests,
			Backups:  backups,
			Storages: StorageSummary{Rows: []StorageRow{
				{Node: node, Storage: "local", Active: true, Enabled: true, Used: local, Total: 96 * gib},
				{Node: node, Storage: "local-lvm", Active: true, Enabled: true, Used: lvm, Total: 512 * gib},
			}},
		}}
	}
	rows := []ProfileStatus{
		profile("3965u", .05, 24*gib/10, 155*gib/10, 192*86400+6*3600+59*60,
			GuestSummary{Total: 2, Running: 2, LXC: 2}, BackupSummary{}, 173*gib/10, 102*gib/10),
		profile("8600k", .04, 142*gib/10, 154*gib/10, 54*86400+40*60,
			GuestSummary{Total: 3, Running: 1, Stopped: 2, VM: 3},
			BackupSummary{Count: 2, LatestCtime: now - 391*86400 - 3600 - 12*60}, 73*gib, 3021*gib/10),
	}
	want := `NODES ─────────────────────────────────────────────────────────────
PROFILE  NODE       STATUS   CPU   MEMORY (GiB)   USED       UPTIME
3965u    pve-3965u  online    5%     2.4 / 15.5    15%  192d 6h 59m
8600k    pve-8600k  online    4%    14.2 / 15.4    92%      54d 40m

GUESTS ──────────────────────────────────   BACKUPS ───────────────
PROFILE  TOTAL  RUNNING  STOPPED  VM  LXC   COUNT  LATEST
3965u        2        2        0   0    2       0  -
8600k        3        1        2   3    0       2  391d 1h 12m ago

STORAGE ───────────────────────────────────────────────────────────
PROFILE  NODE       STORAGE     CAPACITY (GiB)   USED  STATUS
3965u    pve-3965u  local          17.3 / 96.0    18%  active
                    local-lvm     10.2 / 512.0     2%  active
8600k    pve-8600k  local          73.0 / 96.0    76%  active
                    local-lvm    302.1 / 512.0    59%  active
`
	got := renderStatus(rows, now, terminal{width: 80, color: false}, true)
	if got != want {
		t.Errorf("unexpected table:\n%s", got)
	}
	colored := renderStatus(rows, now, terminal{width: 80, color: true}, true)
	for _, marker := range []string{cyan + "NODES", gray + "─", bold + "3965u", green + "online", green + "active", red + "92%"} {
		if !strings.Contains(colored, marker) {
			t.Errorf("missing color marker %q", marker)
		}
	}
	if regexp.MustCompile("\x1b\\[[0-9;]+m").ReplaceAllString(colored, "") != got {
		t.Error("colors changed the table layout")
	}
}

func TestProfileStatusFailures(t *testing.T) {
	rows := []ProfileStatus{
		{Profile: "lab", Report: StatusReport{
			Nodes:           NodeSummary{Rows: []NodeRow{{Name: "good", Status: "online"}, {Name: "down", Status: "offline"}}},
			Guests:          GuestSummary{Total: 1, LXC: 1, Running: 1},
			ComponentErrors: map[string][]string{"guest": {"vm denied"}, "storage": {"storage denied"}},
			Issues:          []StatusIssue{{Component: "guest", Message: "vm denied"}, {Component: "storage", Message: "storage denied"}},
		}},
		{Profile: "missing", Error: "connection timeout"},
		{Profile: "denied", Report: StatusReport{ComponentErrors: map[string][]string{"node": {"sensitive detail"}}, Issues: []StatusIssue{{Component: "node", Message: "node inventory unavailable"}}}},
	}
	got := renderStatus(rows, 100, terminal{width: 80, color: false}, true)
	if !strings.HasPrefix(got, "! 1 partial, 2 failed\n") || strings.Contains(got, "sensitive detail") {
		t.Fatalf("failure summary:\n%s", got)
	}
	fields := strings.Join(strings.Fields(got), " ")
	for _, want := range []string{
		"lab PARTIAL guest: vm denied", "lab PARTIAL storage: storage denied", "missing FAILED connection timeout",
		"denied FAILED node inventory unavailable", "observed results only", "lab good online 0% - - -", "lab down offline - - - -",
		"missing - unknown - - - -", "lab 1 1 - - 1 - -", "missing - - - - - - -", "lab - - - - unknown",
	} {
		if !strings.Contains(fields, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	colored := renderStatus(rows, 100, terminal{width: 80, color: true}, true)
	for _, marker := range []string{yellow + "PARTIAL", red + "FAILED", red + "offline"} {
		if !strings.Contains(colored, marker) {
			t.Errorf("missing color marker %q", marker)
		}
	}
}

func TestStatusStorageCapacity(t *testing.T) {
	rows := []ProfileStatus{{Profile: "lab", Report: StatusReport{
		Complete: true,
		Storages: StorageSummary{Rows: []StorageRow{
			{Node: "n1", Storage: "empty", Enabled: true, Active: true, Total: 128 << 30},
			{Node: "n1", Storage: "cold", Enabled: true},
			{Node: "n1", Storage: "large", Enabled: true, Active: true, Used: 1 << 20, Total: 4 << 40},
		}},
	}}}
	for _, multi := range []bool{false, true} {
		got := renderStatus(rows, 100, terminal{width: 80}, multi)
		fields := strings.Join(strings.Fields(got), " ")
		for _, want := range []string{"empty 0.0 / 128.0 0% active", "cold - - inactive", "large <0.1 / 4096.0 <1% active"} {
			if !strings.Contains(fields, want) {
				t.Errorf("missing %q in:\n%s", want, got)
			}
		}
		narrow := renderStatus(rows, 100, terminal{width: 40}, multi)
		if !strings.Contains(narrow, "large") || !strings.Contains(narrow, "<1%  active\n  CAPACITY (GiB)  <0.1 / 4096.0") {
			t.Errorf("missing capacity below its storage row:\n%s", narrow)
		}
	}
}

func TestProfileStatusShortensWrappedErrors(t *testing.T) {
	const detail = "list backups on n1/local: Get \"https://example.invalid/nodes/n1/storage/local/content\": permission denied: GET /nodes/n1/storage/local/content: PVE HTTP 403 Forbidden"
	rows := []ProfileStatus{
		{Profile: "lab", Report: StatusReport{
			Nodes:           NodeSummary{Rows: []NodeRow{{Name: "n1", Status: "online"}}},
			ComponentErrors: map[string][]string{"backup": {detail}},
			Issues:          []StatusIssue{{Component: "backup", Message: detail}},
		}},
		{Profile: "测试集群", Error: "connection\ntimeout"},
	}
	got := renderStatus(rows, 100, terminal{width: 80, color: false}, true)
	if !strings.Contains(got, "  lab       PARTIAL  backup: list backups on n1/local … PVE HTTP 403 Forbidden\n  测试集群  FAILED   connection timeout\n") ||
		strings.Contains(got, "example.invalid") || rows[0].Report.Issues[0].Message != detail {
		t.Fatalf("unexpected issue details:\n%s", got)
	}
}

func TestProfileStatusWidthsAndThresholds(t *testing.T) {
	rows := []ProfileStatus{
		{Profile: "测试集群", Report: StatusReport{
			Complete: true,
			Nodes: NodeSummary{Rows: []NodeRow{
				{Name: "alpha", Status: "online", CPU: .8, Mem: 9, MaxMem: 10},
				{Name: "beta", Status: "online", CPU: .79, Mem: 8, MaxMem: 10},
			}},
			Storages: StorageSummary{Rows: []StorageRow{
				{Node: "alpha", Storage: "pool", Enabled: true, Active: true, Total: 1 << 30},
				{Node: "beta", Storage: "pool", Enabled: true, Active: true, Used: 90 << 30, Total: 100 << 30, UsedFraction: .9},
			}},
			Backups: BackupSummary{Count: 1, LatestCtime: 101},
		}},
		{Profile: "lab", Report: StatusReport{Complete: true, Nodes: NodeSummary{Rows: []NodeRow{{Name: "gamma"}}}}},
	}
	got := renderStatus(rows, 100, terminal{width: 80, color: false}, true)
	for _, want := range []string{"测试集群  alpha", "测试集群  beta", "lab       gamma", "测试集群  beta   pool", "0%  active"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, " ago") {
		t.Errorf("invalid future backup age:\n%s", got)
	}
	colored := renderStatus(rows, 100, terminal{width: 80, color: true}, true)
	if strings.Count(colored, yellow+"80%") != 2 || strings.Count(colored, red+"90%") != 2 || strings.Contains(colored, yellow+"79%") {
		t.Errorf("unexpected usage colors: %q", colored)
	}
}

type failedStatusWriter struct{ err error }

func (w failedStatusWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWriteProfileStatusTableWriteFailure(t *testing.T) {
	want := errors.New("write failed")
	if err := WriteProfileStatusTable(failedStatusWriter{want}, nil); !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}
