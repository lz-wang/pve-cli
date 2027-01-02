package output

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestTableWidths(t *testing.T) {
	for _, limit := range []int{48, 80, 120} {
		tab := grid("PROFILE", "VMID", "STATUS", "TAGS")
		tags := strings.Repeat("long-tag,", 7)
		tab.row("测试", 42, "running", tags)
		tab.row("lab", 12345, "stopped", "-")
		tab.fit(limit, "TAGS")
		var out strings.Builder
		tab.writeRows(&out, false)
		got := out.String()
		if !strings.Contains(got, "测试        42  running") || !strings.Contains(got, "lab      12345  stopped") || strings.Count(got, tags) != 1 {
			t.Fatalf("misaligned table or missing data at %d:\n%s", limit, got)
		}
		if strings.Contains(got, "\n  TAGS  ") != (limit < 120) {
			t.Fatalf("wrong detail placement at %d:\n%s", limit, got)
		}
		for _, line := range strings.Split(got, "\n") {
			if displayWidth(line) > limit && !strings.Contains(line, tags) {
				t.Errorf("unexpected overflow at %d: %q", limit, line)
			}
		}
	}
}

func TestTableLongValueAndControls(t *testing.T) {
	var out strings.Builder
	path := "/" + strings.Repeat("p", 72)
	if err := WriteDoctorRows(&out, "table", []DoctorRow{
		{"CONFIG_PATH", DoctorStatusOK, path},
		{"API", DoctorStatusFail, "x\x1b[31m\tbad\r\n\u2028\u2029"},
	}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "\n  "+path+"\n") || !strings.Contains(got, "fail    x [31m bad") || strings.ContainsAny(got, "\x1b\t\r\u2028\u2029") {
		t.Fatalf("unsafe or misplaced message: %q", got)
	}
	out.Reset()
	if err := WriteConfigPath(&out, path); err != nil || out.String() != "Config file:\n  "+path+"\n" {
		t.Fatalf("path=%q err=%v", out.String(), err)
	}
	errWrite := errors.New("closed")
	if err := WriteTaskRows(failedStatusWriter{errWrite}, "table", nil); !errors.Is(err, errWrite) {
		t.Fatal(err)
	}
}

func TestUsageUnknownAndZero(t *testing.T) {
	unknown := StorageRow{Node: "n", Storage: "cold", Enabled: true}
	zero := StorageRow{Node: "n", Storage: "empty", Enabled: true, Active: true, Total: 1 << 30}
	for _, write := range []func(io.Writer, string, []StorageRow) error{WriteStorageRows, WriteStorageUsageRows} {
		var out strings.Builder
		if err := write(&out, "table", []StorageRow{unknown, zero}); err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(out.String(), "\n") {
			if strings.Contains(line, "cold") && (strings.Contains(line, "0") || !strings.Contains(line, "inactive")) ||
				strings.Contains(line, "empty") && !strings.Contains(line, "0%") {
				t.Errorf("unknown/zero mismatch: %q", line)
			}
		}
	}
	var out strings.Builder
	if err := WriteStorageDetail(&out, "table", unknown); err != nil || strings.Contains(out.String(), "0B") || strings.Contains(out.String(), "0%") {
		t.Fatalf("%s %v", out.String(), err)
	}
	if storageUsage(StorageRow{Used: 1, Total: 10}).text != "10%" || storageUsage(StorageRow{Used: 1, Total: 10000}).text != "<1%" {
		t.Error("missing or small fraction")
	}
}

func TestGuestMetricsAndEmptyList(t *testing.T) {
	var out strings.Builder
	rows := []GuestRow{{Kind: "lxc", VMID: 101, MaxMem: 2 << 30, CPUMissing: true, MemMissing: true}, {Kind: "lxc", VMID: 102, MaxMem: 2 << 30}}
	if err := WriteGuestRows(&out, "table", rows); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "-/2.0") || !strings.Contains(out.String(), "0.0/2.0") {
		t.Fatal(out.String())
	}
	out.Reset()
	if err := WriteGuestDetail(&out, "table", rows[0]); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(strings.Fields(out.String()), " "), "CPU: - Memory: -") {
		t.Fatal(out.String())
	}
	out.Reset()
	if err := WriteGuestRows(&out, "table", nil); err != nil || out.String() != "No matching guests.\n" {
		t.Fatalf("%q %v", out.String(), err)
	}
}

func TestCombinedCheckAndAudit(t *testing.T) {
	var out strings.Builder
	results := []ProfileResult{
		{Profile: "alpha", Complete: true, Data: []CheckRow{{Check: "good", Status: DoctorStatusOK}, {Check: "warm", Status: DoctorStatusWarn}}},
		{Profile: "beta", Complete: true, Data: []CheckRow{{Check: "down", Status: DoctorStatusFail}}},
		{Profile: "gamma", Error: "connection timeout"},
		{Profile: "delta", Complete: true, Data: []CheckRow{}},
	}
	if err := WriteProfileLists(&out, "check", results); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{"gamma FAILED connection timeout", "delta - No matching checks.", "3 checks 1 fail 1 warn 1 ok", "beta fail down - - alpha warn warm - - alpha ok good"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
	out.Reset()
	audit := BackupAuditReport{Errors: []string{"access denied"}, Rows: []BackupAuditRow{
		{VMID: 101, Status: "unknown", Findings: []string{AuditIdentity, AuditRecovery, "configuration unavailable"}},
		{VMID: 102, Status: "missing", Findings: []string{AuditIdentity, AuditRecovery, "scsi1: excluded from backup"}},
	}}
	if err := WriteProfileLists(&out, "backup audit", []ProfileResult{{Profile: "lab", Data: audit}}); err != nil {
		t.Fatal(err)
	}
	got = strings.ToLower(strings.Join(strings.Fields(out.String()), " "))
	for _, want := range []string{"lab partial access denied", "2 guests 1 missing 1 unknown 1 excluded", "101 - - unknown", "configuration unavailable", "102 - 0 missing scsi1", AuditIdentity, AuditRecovery} {
		if strings.Count(got, want) != 1 {
			t.Fatalf("expected %q once in %s", want, got)
		}
	}
}

func TestTaskTimesAndLongIdentifiers(t *testing.T) {
	var out strings.Builder
	upid := "UPID:" + strings.Repeat("copy-me:", 14)
	tasks := []TaskRow{{UPID: upid, StartTime: 86399, EndTime: 86401, Status: "ok", ExitStatus: "WARNINGS: 2"}}
	if err := WriteTaskRows(&out, "table", tasks); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"UTC", "1970-01-01 23:59:59", "1970-01-02 00:00:01", "ok, 2 warn", "\n  " + upid + "\n"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
	out.Reset()
	volid := "local:backup/" + strings.Repeat("abc", 30) + ".vma.zst"
	if err := WriteBackupRows(&out, "table", []BackupRow{{Node: "n", Storage: "local", VolID: volid}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "NODE n    STORAGE local") || !strings.Contains(out.String(), "\n  "+volid+"\n") {
		t.Fatal(out.String())
	}
}

func TestEmptyTaskListJSON(t *testing.T) {
	var out strings.Builder
	if err := WriteTaskRows(&out, "json", nil); err != nil || strings.TrimSpace(out.String()) != "[]" {
		t.Fatalf("empty tasks: %v, %q", err, out.String())
	}
}

func TestBulkTableSummary(t *testing.T) {
	var out strings.Builder
	if err := WriteBulkPlan(&out, "table", []GuestRow{{VMID: 101}}); err != nil || !strings.HasPrefix(out.String(), "Selected guests: 1\n") {
		t.Fatalf("plan: %v, %q", err, out.String())
	}
	out.Reset()
	results := []BulkGuestResult{{VMID: 101, Status: "submitted"}, {VMID: 102, Status: "failed"}, {VMID: 103, Status: "unknown", Task: "UPID:节点"}}
	if err := WriteBulkResults(&out, "table", results); err != nil || !strings.HasPrefix(out.String(), "Guests: 3  Submitted: 1  Succeeded: 0  Failed: 1  Unknown: 1\n") || !strings.Contains(out.String(), "UPID:节点") {
		t.Fatalf("results: %v, %q", err, out.String())
	}
}
