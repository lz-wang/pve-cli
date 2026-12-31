package output

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// ProfileStatus is the table view of a single status query.
type ProfileStatus struct {
	Profile string
	Error   string
	Report  StatusReport
}

func WriteProfileStatusTable(w io.Writer, profiles []ProfileStatus) error {
	return writeStatus(w, profiles, true)
}

func writeStatus(w io.Writer, profiles []ProfileStatus, multi bool) error {
	_, err := io.WriteString(w, renderStatus(profiles, uint64(time.Now().Unix()), terminalFor(w), multi))
	return err
}

func renderStatus(profiles []ProfileStatus, now uint64, term terminal, multi bool) string {
	color := term.color
	nodes := newTable([]column{
		{"PROFILE", 0, false}, {"NODE", 2, false}, {"STATUS", 2, false}, {"CPU", 3, true},
		{"MEMORY (GiB)", 3, true}, {"USED", 3, true}, {"UPTIME", 2, true},
	})
	guests := newTable([]column{
		{"PROFILE", 0, false}, {"TOTAL", 2, true}, {"RUNNING", 2, true}, {"STOPPED", 2, true},
		{"VM", 2, true}, {"LXC", 2, true}, {"COUNT", 3, true}, {"LATEST", 2, false},
	})
	storage := newTable([]column{
		{"PROFILE", 0, false}, {"NODE", 2, false}, {"STORAGE", 2, false},
		{"CAPACITY (GiB)", 3, true}, {"USED", 3, true}, {"STATUS", 2, false},
	})
	issues := newTable([]column{{"", 2, false}, {"", 2, false}, {"", 2, false}})
	var partial, failed int
	for _, p := range profiles {
		profile := cell{singleLine(p.Profile), bold}
		r := p.Report
		unavailable := p.Error != "" || (!r.Complete && len(r.Nodes.Rows) == 0)
		switch {
		case unavailable:
			failed++
			message := p.Error
			if message == "" {
				message = "node inventory unavailable"
			}
			issues.add(profile, statusValue("FAILED"), plain(message))
		case !r.Complete:
			partial++
			for _, issue := range r.Issues {
				issues.add(profile, statusValue("PARTIAL"), plain(issue.Component+": "+shortStatusIssue(issue.Message)))
			}
		}
		addStatusNodes(nodes, profile, r.Nodes.Rows, unavailable)
		addStatusSummary(guests, profile, r, unavailable, now)
		addStatusStorage(storage, profile, r.Storages.Rows, unavailable || len(r.ComponentErrors["storage"]) > 0)
	}

	if !multi {
		for _, t := range []*table{nodes, guests, storage, issues} {
			t.remove(0, false)
		}
	}
	var out strings.Builder
	if partial+failed > 0 {
		var summary []string
		if partial > 0 {
			summary = append(summary, fmt.Sprintf("%d partial", partial))
		}
		if failed > 0 {
			summary = append(summary, fmt.Sprintf("%d failed", failed))
		}
		fmt.Fprintln(&out, "! "+strings.Join(summary, ", "))
		issues.fit(term.width, "MESSAGE")
		issues.writeRows(&out, color)
		if partial > 0 {
			out.WriteString("  Partial counts include observed results only.\n")
		}
		out.WriteByte('\n')
	}
	nodes.fit(term.width, "UPTIME", "MEMORY (GiB)")
	guests.fit(term.width, "LATEST", "COUNT")
	storage.fit(term.width, "CAPACITY (GiB)", "STATUS")
	span := min(term.width, max(nodes.width(), guests.width(), storage.width()))
	nodes.write(&out, "NODES", span, color)
	out.WriteByte('\n')
	guestTitle := "GUESTS"
	if guests.columns[len(guests.columns)-1].label != "LATEST" {
		guestTitle = "GUESTS / BACKUPS"
	}
	guests.write(&out, guestTitle, span, color)
	out.WriteByte('\n')
	storage.write(&out, "STORAGE", span, color)
	return out.String()
}

// Long wrapped errors can repeat the request URL and path. Keep the operation
// and the final cause in the table. Structured output retains the full issue.
func shortStatusIssue(message string) string {
	if displayWidth(message) > 55 {
		first, last := strings.Index(message, ": "), strings.LastIndex(message, ": ")
		if first >= 0 && first < last {
			return message[:first] + " … " + message[last+2:]
		}
	}
	return message
}

func addStatusNodes(t *table, profile cell, rows []NodeRow, unavailable bool) {
	if len(rows) == 0 {
		t.add(profile, plain("-"), missingStatus(unavailable), plain("-"), plain("-"), plain("-"), plain("-"))
	}
	for _, node := range rows {
		cpu, memory, used := nodeUsage(node)
		t.add(profile, plain(empty(node.Name)), statusValue(empty(node.Status)), cpu, memory, used, plain(formatUptime(node.Uptime, " ")))
	}
}

func addStatusSummary(t *table, profile cell, r StatusReport, unavailable bool, now uint64) {
	guestPartial := unavailable || len(r.ComponentErrors["guest"]) > 0
	// Missing storage inventory also hides potential backup sources.
	backupPartial := unavailable || len(r.ComponentErrors["storage"]) > 0 || len(r.ComponentErrors["backup"]) > 0
	count := func(n int, partial bool) cell {
		if partial && n == 0 {
			return plain("-")
		}
		return plain(strconv.Itoa(n))
	}
	latest := "-"
	if timestamp := r.Backups.LatestCtime; timestamp > 0 && timestamp <= now {
		latest = formatUptime(max(1, now-timestamp), " ") + " ago"
	}
	g := r.Guests
	t.add(profile, count(g.Total, guestPartial), count(g.Running, guestPartial), count(g.Stopped, guestPartial),
		count(g.VM, guestPartial), count(g.LXC, guestPartial), count(r.Backups.Count, backupPartial), plain(latest))
}

func addStatusStorage(t *table, profile cell, rows []StorageRow, unavailable bool) {
	if len(rows) == 0 {
		t.add(profile, plain("-"), plain("-"), plain("-"), plain("-"), missingStatus(unavailable))
	}
	for i, row := range rows {
		name, node := profile, plain(empty(row.Node))
		if i > 0 && rows[i-1].Node == row.Node {
			name, node = plain(""), plain("")
		}
		capacity := "-"
		if row.Total > 0 {
			capacity = gib(row.Used) + " / " + gib(row.Total)
		}
		t.add(name, node, plain(empty(row.Storage)), plain(capacity), storageUsage(row), statusValue(storageStatusText(row)))
	}
}

func missingStatus(unavailable bool) cell {
	if unavailable {
		return statusValue("unknown")
	}
	return plain("-")
}

func nodeUsage(node NodeRow) (cell, cell, cell) {
	cpu, memory, used := plain("-"), plain("-"), plain("-")
	if node.CPU != 0 || strings.EqualFold(node.Status, "online") {
		cpu = statusPercent(node.CPU)
	}
	if node.MaxMem > 0 {
		const gib = 1 << 30
		memory = plain(fmt.Sprintf("%.1f / %.1f", float64(node.Mem)/gib, float64(node.MaxMem)/gib))
		used = statusPercent(float64(node.Mem) / float64(node.MaxMem))
	}

	return cpu, memory, used
}
