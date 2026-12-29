package output

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

type entry[T any] struct {
	profile string
	row     T
}

func single[T any](rows []T) []entry[T] {
	out := make([]entry[T], len(rows))
	for i, r := range rows {
		out[i].row = r
	}
	return out
}

// WriteProfileLists combines only the human-readable output. Child command
// results, errors and exit codes stay intact in the structured report.
func WriteProfileLists(w io.Writer, path string, results []ProfileResult) error {
	switch path {
	case "guest ls":
		return combined(w, results, "guests", guestTable)
	case "check":
		return combined(w, results, "checks", checkTable)
	case "storage usage":
		return combined(w, results, "storages", usageTable)
	case "task ls":
		return combined(w, results, "tasks", taskTable)
	case "backup audit":
		return combined(w, results, "guests", auditTable)
	default:
		return fmt.Errorf("unsupported profile table %q", path)
	}
}

func combined[T any](w io.Writer, results []ProfileResult, noun string, render func(io.Writer, []entry[T], bool) error) error {
	var rows []entry[T]
	notices := grid("", "", "")
	for _, r := range results {
		var data []T
		var issues []string
		if r.Data != nil {
			b, err := json.Marshal(r.Data)
			if err != nil {
				return err
			}
			// List responses are arrays. Backup audit also reports inventory errors.
			if len(b) > 0 && b[0] == '{' {
				var report struct {
					Rows   []T      `json:"rows"`
					Errors []string `json:"errors"`
				}
				if err := json.Unmarshal(b, &report); err != nil {
					return err
				}
				data, issues = report.Rows, report.Errors
			} else if err := json.Unmarshal(b, &data); err != nil {
				return err
			}
		}
		name := cell{singleLine(r.Profile), bold}
		if r.Error != "" {
			label := "FAILED"
			if len(data) > 0 {
				label = "ERROR"
			}
			notices.row(name, statusValue(label), r.Error)
		}
		for _, issue := range issues {
			notices.row(name, statusValue("PARTIAL"), issue)
		}
		if !r.Complete && len(issues) == 0 && r.Error == "" {
			notices.row(name, statusValue("PARTIAL"), "Incomplete results")
		}
		if len(data) == 0 && r.Complete {
			notices.row(name, plain("-"), "No matching "+noun+".")
		}
		for _, d := range data {
			rows = append(rows, entry[T]{r.Profile, d})
		}
	}
	if len(notices.rows) > 0 {
		if err := notices.print(w, ""); err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
	}
	return render(w, rows, true)
}

func (t *table) omitProfile(multi bool) {
	if !multi {
		t.remove(0, false)
	}
}

func summary(w io.Writer, title string, counts string) error {
	term := terminalFor(w)
	line := cell{title, cyan}.render(term.color)
	n := displayWidth(title)
	for _, part := range strings.Split(singleLine(counts), "    ") {
		sep := "    "
		if n+4+displayWidth(part) > term.width {
			sep, n = "\n  ", 2
		} else {
			n += 4
		}
		line += sep + part
		n += displayWidth(part)
	}
	_, err := fmt.Fprintln(w, line)
	return err
}

func guestTable(w io.Writer, rows []entry[GuestRow], multi bool) error {
	return guestList(w, rows, multi, true)
}

func gib(n uint64) string {
	if n > 0 && n < (1<<30)/20 {
		return "<0.1"
	}
	return fmt.Sprintf("%.1f", float64(n)/(1<<30))
}

func guestCPU(r GuestRow) cell {
	if r.CPUMissing {
		return plain("-")
	}
	return cpuPercent(r.CPU)
}

func guestList(w io.Writer, rows []entry[GuestRow], multi, kind bool) error {
	t := grid("PROFILE", "NODE", "KIND", "VMID", "NAME", "STATUS", "vCPU", "MEM GiB", "DISK GiB", "CPU", "UPTIME", "TAGS")
	var running, stopped int
	for _, e := range rows {
		r := e.row
		switch r.Status {
		case "running":
			running++
		case "stopped":
			stopped++
		}
		mem, maxMem, disk := "-", "-", "-"
		if !r.MemMissing {
			mem = gib(r.Mem)
		}
		if r.MaxMem > 0 {
			maxMem = gib(r.MaxMem)
		}
		if r.MaxDisk > 0 {
			disk = gib(r.MaxDisk)
		}
		t.row(e.profile, r.Node, r.Kind, r.VMID, r.Name, r.Status, r.CPUs, mem+"/"+maxMem, disk, guestCPU(r), formatUptime(r.Uptime, " "), r.Tags)
	}
	if !kind {
		t.remove(2, false)
	}
	t.omitProfile(multi)
	if len(rows) > 0 {
		if err := summary(w, "GUESTS", fmt.Sprintf("%d total    %d running    %d stopped", len(rows), running, stopped)); err != nil {
			return err
		}
	}
	// Keep the primary inventory contiguous. On narrow terminals, move the
	// optional metadata to a second table keyed by the complete guest identity.
	var detail *table
	if t.width() > terminalFor(w).width {
		for range 3 {
			t.remove(len(t.columns)-1, false)
		}
		detail = grid("PROFILE", "NODE", "KIND", "VMID", "CPU", "UPTIME", "TAGS")
		for _, e := range rows {
			r := e.row
			detail.row(e.profile, r.Node, r.Kind, r.VMID, guestCPU(r), formatUptime(r.Uptime, " "), r.Tags)
		}
		if !kind {
			detail.remove(2, false)
		}
		detail.omitProfile(multi)
	}
	if err := t.print(w, "guests", "DISK GiB", "vCPU", "NAME"); err != nil {
		return err
	}
	if detail != nil && len(detail.rows) > 1 {
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
		return detail.print(w, "", "TAGS")
	}
	return nil
}

func checkTable(w io.Writer, rows []entry[CheckRow], multi bool) error {
	rank := map[DoctorStatus]int{DoctorStatusFail: 0, DoctorStatusUnknown: 1, DoctorStatusWarn: 2, DoctorStatusOK: 3, DoctorStatusSkip: 4}
	counts := map[DoctorStatus]int{}
	sort.SliceStable(rows, func(i, j int) bool { return rank[rows[i].row.Status] < rank[rows[j].row.Status] })
	t := grid("PROFILE", "STATUS", "CHECK", "RESOURCE", "MESSAGE")
	for _, e := range rows {
		r := e.row
		counts[r.Status]++
		t.row(e.profile, r.Status, r.Check, r.Resource, r.Message)
	}
	t.omitProfile(multi)
	if len(rows) > 0 {
		parts := []string{fmt.Sprintf("%d checks", len(rows))}
		for _, s := range []DoctorStatus{DoctorStatusFail, DoctorStatusUnknown, DoctorStatusWarn, DoctorStatusOK, DoctorStatusSkip} {
			if counts[s] > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", counts[s], s))
			}
		}
		if err := summary(w, "CHECK", strings.Join(parts, "    ")); err != nil {
			return err
		}
	}
	return t.print(w, "checks", "MESSAGE")
}

func usageTable(w io.Writer, rows []entry[StorageRow], multi bool) error {
	t := grid("PROFILE", "NODE", "STORAGE", "USED (GiB)", "TOTAL (GiB)", "USAGE", "STATUS")
	for i, e := range rows {
		r := e.row
		used, total := "-", "-"
		if r.Total > 0 {
			used, total = gib(r.Used), gib(r.Total)
		}
		name, node := plain(e.profile), plain(r.Node)
		name.style = bold
		if i > 0 && e.profile == rows[i-1].profile && r.Node == rows[i-1].row.Node {
			name, node = plain(""), plain("")
		}
		t.row(name, node, r.Storage, used, total, storageUsage(r), storageStatusText(r))
	}
	t.omitProfile(multi)
	return t.print(w, "storages", "TOTAL (GiB)", "USED (GiB)")
}

func storageUsage(r StorageRow) cell {
	if r.Total == 0 {
		return plain("-")
	}
	if r.UsedFraction == 0 && r.Used > 0 {
		return statusPercent(float64(r.Used) / float64(r.Total))
	}
	return statusPercent(r.UsedFraction)
}

func storageBytes(n uint64, r StorageRow) string {
	if r.Total == 0 {
		return "-"
	}
	return FormatBytes(n)
}

func taskTable(w io.Writer, rows []entry[TaskRow], multi bool) error {
	t := grid("PROFILE", "NODE", "TYPE", "ID", "USER", "START", "END", "RESULT")
	var day string
	for _, e := range rows {
		for _, ts := range []int64{e.row.StartTime, e.row.EndTime} {
			if ts <= 0 {
				continue
			}
			d := time.Unix(ts, 0).UTC().Format("2006-01-02")
			if day == "" {
				day = d
			} else if day != d {
				day = "mixed"
			}
		}
	}
	stamp := func(ts int64) string {
		if ts <= 0 {
			return "-"
		}
		v := time.Unix(ts, 0).UTC()
		if day == "mixed" {
			return v.Format("2006-01-02 15:04:05")
		}
		return v.Format("15:04:05")
	}
	for _, e := range rows {
		r := e.row
		result := statusValue(empty(r.Status))
		extra := r.ExitStatus
		if r.Status == "ok" && strings.HasPrefix(extra, "WARNINGS: ") {
			result = cell{"ok, " + singleLine(strings.TrimPrefix(extra, "WARNINGS: ")) + " warn", yellow}
			extra = ""
		}
		t.row(e.profile, r.Node, r.Type, r.ID, r.User, stamp(r.StartTime), stamp(r.EndTime), result)
		t.note(r.UPID)
		if extra != "" && !(r.Status == "ok" && extra == "OK") {
			t.note("EXITSTATUS  " + extra)
		}
	}
	t.omitProfile(multi)
	if len(rows) > 0 {
		if day == "mixed" {
			day = ""
		}
		if err := summary(w, "TASKS", strings.TrimSpace(day+" UTC")); err != nil {
			return err
		}
	}
	return t.print(w, "tasks", "USER", "END", "START")
}

func utcStamp(ts int64) string {
	if ts <= 0 {
		return "-"
	}
	return time.Unix(ts, 0).UTC().Format("2006-01-02 15:04:05")
}
