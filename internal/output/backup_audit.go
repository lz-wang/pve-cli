package output

import (
	"fmt"
	"io"
	"strings"
)

type BackupAuditReport struct {
	Complete bool             `json:"complete" yaml:"complete"`
	Rows     []BackupAuditRow `json:"rows" yaml:"rows"`
	Errors   []string         `json:"errors" yaml:"errors"`
}
type BackupAuditRow struct {
	Node            string      `json:"node" yaml:"node"`
	Kind            string      `json:"kind" yaml:"kind"`
	VMID            uint64      `json:"vmid" yaml:"vmid"`
	Name            string      `json:"name" yaml:"name"`
	Status          string      `json:"status" yaml:"status"`
	LatestCTime     uint64      `json:"latest_ctime,omitempty" yaml:"latest_ctime,omitempty"`
	Archives        []BackupRow `json:"archives" yaml:"archives"`
	Association     string      `json:"association" yaml:"association"`
	OffHostCopy     string      `json:"off_host_copy" yaml:"off_host_copy"`
	RestoreVerified string      `json:"restore_verified" yaml:"restore_verified"`
	Findings        []string    `json:"findings" yaml:"findings"`
}

func WriteBackupAudit(w io.Writer, format string, r BackupAuditReport) error {
	return Write(w, format, r, func(w io.Writer) error {
		for _, e := range r.Errors {
			if _, err := fmt.Fprintln(w, "UNKNOWN:", singleLine(e)); err != nil {
				return err
			}
		}
		if !r.Complete && len(r.Rows) == 0 {
			_, err := fmt.Fprintln(w, "Backup inventory incomplete.")
			return err
		}
		return auditTable(w, single(r.Rows), false)
	})
}

// These findings apply to every guest. Keep them in each structured row
// but show each once below the table.
const (
	AuditIdentity = "archive identity and application consistency are unverified"
	AuditRecovery = "off-host copy and restore-test evidence are unavailable"
)

func auditTable(w io.Writer, rows []entry[BackupAuditRow], multi bool) error {
	t := grid("PROFILE", "NODE", "KIND", "VMID", "NAME", "FILES", "STATUS", "EXCLUDED")
	counts := map[string]int{}
	common := map[string]bool{}
	var excluded int
	for _, e := range rows {
		r := e.row
		counts[r.Status]++
		var disks, other []string
		for _, f := range r.Findings {
			switch f {
			case AuditIdentity, AuditRecovery:
				common[f] = true
			default:
				if disk, ok := strings.CutSuffix(f, ": excluded from backup"); ok {
					disks = append(disks, disk)
					excluded++
				} else {
					other = append(other, f)
				}
			}
		}
		files := fmt.Sprint(len(r.Archives))
		if len(r.Archives) == 0 && r.Status == "unknown" {
			files = "-"
		}
		t.row(e.profile, r.Node, r.Kind, r.VMID, r.Name, files, r.Status, strings.Join(disks, ","))
		for _, f := range other {
			t.note(f)
		}
	}
	t.omitProfile(multi)
	if len(rows) > 0 {
		parts := []string{fmt.Sprintf("%d guests", len(rows))}
		for _, s := range []string{"missing", "stale", "unknown", "recent_candidate"} {
			if counts[s] > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", counts[s], s))
			}
		}
		if excluded > 0 {
			parts = append(parts, fmt.Sprintf("%d excluded", excluded))
		}
		if err := summary(w, "BACKUP AUDIT", strings.Join(parts, "    ")); err != nil {
			return err
		}
	}
	if err := t.print(w, "guests", "EXCLUDED", "NAME"); err != nil {
		return err
	}
	for _, message := range []string{AuditIdentity, AuditRecovery} {
		if common[message] {
			if _, err := fmt.Fprintln(w, strings.ToUpper(message[:1])+message[1:]+"."); err != nil {
				return err
			}
		}
	}
	return nil
}
