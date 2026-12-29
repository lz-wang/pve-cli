package output

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/term"
	"golang.org/x/text/width"
)

// ProfileStatus is the table view of a single status query.
type ProfileStatus struct {
	Profile string
	Error   string
	Report  StatusReport
}

func WriteProfileStatusTable(w io.Writer, profiles []ProfileStatus) error {
	file, ok := w.(*os.File)
	color := ok && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" && term.IsTerminal(int(file.Fd()))
	_, err := io.WriteString(w, profileStatusTable(profiles, uint64(time.Now().Unix()), color))
	return err
}

func profileStatusTable(profiles []ProfileStatus, now uint64, color bool) string {
	nodes := newStatusTable([]statusColumn{
		{"PROFILE", 0, false}, {"NODE", 2, false}, {"STATUS", 2, false}, {"CPU", 3, true},
		{"MEMORY (GiB)", 3, true}, {"USED", 3, true}, {"UPTIME", 2, true},
	})
	guests := newStatusTable([]statusColumn{
		{"PROFILE", 0, false}, {"TOTAL", 2, true}, {"RUNNING", 2, true}, {"STOPPED", 2, true},
		{"VM", 2, true}, {"LXC", 2, true}, {"COUNT", 3, true}, {"LATEST", 2, false},
	})
	storage := newStatusTable([]statusColumn{
		{"PROFILE", 0, false}, {"NODE", 2, false}, {"STORAGE", 2, false}, {"USED", 2, true}, {"STATUS", 2, false},
	})
	issues := newStatusTable([]statusColumn{{"", 2, false}, {"", 2, false}, {"", 2, false}})
	var partial, failed int
	for _, p := range profiles {
		profile := statusCell{singleLine(p.Profile), bold}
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
		issues.writeRows(&out, color)
		if partial > 0 {
			out.WriteString("  Partial counts include observed results only.\n")
		}
		out.WriteByte('\n')
	}
	span := max(nodes.width(), guests.width(), storage.width())
	nodes.write(&out, "NODES", span, color)
	out.WriteByte('\n')
	guests.write(&out, "GUESTS", span, color)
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

func addStatusNodes(t *statusTable, profile statusCell, rows []NodeRow, unavailable bool) {
	if len(rows) == 0 {
		t.add(profile, plain("-"), missingStatus(unavailable), plain("-"), plain("-"), plain("-"), plain("-"))
	}
	for _, node := range rows {
		cpu, memory, used := plain("-"), plain("-"), plain("-")
		if node.CPU != 0 || strings.EqualFold(node.Status, "online") {
			cpu = statusPercent(node.CPU)
		}
		if node.MaxMem > 0 {
			const gib = 1 << 30
			memory = plain(fmt.Sprintf("%.1f / %.1f", float64(node.Mem)/gib, float64(node.MaxMem)/gib))
			used = statusPercent(float64(node.Mem) / float64(node.MaxMem))
		}
		t.add(profile, plain(empty(node.Name)), statusValue(empty(node.Status)), cpu, memory, used, plain(formatUptime(node.Uptime, " ")))
	}
}

func addStatusSummary(t *statusTable, profile statusCell, r StatusReport, unavailable bool, now uint64) {
	guestPartial := unavailable || len(r.ComponentErrors["guest"]) > 0
	// Missing storage inventory also hides potential backup sources.
	backupPartial := unavailable || len(r.ComponentErrors["storage"]) > 0 || len(r.ComponentErrors["backup"]) > 0
	count := func(n int, partial bool) statusCell {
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

func addStatusStorage(t *statusTable, profile statusCell, rows []StorageRow, unavailable bool) {
	if len(rows) == 0 {
		t.add(profile, plain("-"), plain("-"), plain("-"), missingStatus(unavailable))
	}
	for i, row := range rows {
		name, node := profile, plain(empty(row.Node))
		if i > 0 && rows[i-1].Node == row.Node {
			name, node = plain(""), plain("")
		}
		used := plain("-")
		if row.Total > 0 || row.UsedFraction != 0 {
			used = statusPercent(row.UsedFraction)
		}
		t.add(name, node, plain(empty(row.Storage)), used, statusValue(storageStatusText(row)))
	}
}

func missingStatus(unavailable bool) statusCell {
	if unavailable {
		return statusValue("unknown")
	}
	return plain("-")
}

// Keep ANSI sequences out of column measurements.
type statusCell struct {
	text  string
	style string
}

const (
	bold   = "\x1b[1m"
	cyan   = "\x1b[1;36m"
	gray   = "\x1b[90m"
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	red    = "\x1b[31m"
)

func singleLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func plain(s string) statusCell { return statusCell{text: singleLine(s)} }

func statusValue(s string) statusCell {
	cell := plain(s)
	switch strings.ToLower(s) {
	case "online", "active":
		cell.style = green
	case "offline", "failed", "inactive":
		cell.style = red
	case "partial", "unknown", "disabled":
		cell.style = yellow
	}
	return cell
}

func statusPercent(fraction float64) statusCell {
	cell := plain(fmt.Sprintf("%.0f%%", fraction*100))
	switch {
	case fraction >= 0.9:
		cell.style = red
	case fraction >= 0.8:
		cell.style = yellow
	}
	return cell
}

func (c statusCell) render(color bool) string {
	if !color || c.style == "" {
		return c.text
	}
	return c.style + c.text + "\x1b[0m"
}

func displayWidth(s string) int {
	n := 0
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		switch width.LookupRune(r).Kind() {
		case width.EastAsianFullwidth, width.EastAsianWide:
			n += 2
		default:
			n++
		}
	}
	return n
}

type statusColumn struct {
	label string
	gap   int
	right bool
}

type statusTable struct {
	columns []statusColumn
	rows    [][]statusCell
	widths  []int
}

func newStatusTable(columns []statusColumn) *statusTable {
	t := &statusTable{columns: columns, widths: make([]int, len(columns))}
	if columns[0].label == "" {
		return t
	}
	header := make([]statusCell, len(columns))
	for i, col := range columns {
		header[i] = plain(col.label)
	}
	t.add(header...)
	return t
}

func (t *statusTable) add(row ...statusCell) {
	for i, cell := range row {
		t.widths[i] = max(t.widths[i], displayWidth(cell.text))
	}
	t.rows = append(t.rows, row)
}

func (t *statusTable) width() int {
	return t.widthBefore(len(t.columns))
}

func (t *statusTable) widthBefore(column int) int {
	n := 0
	for i, w := range t.widths[:column] {
		n += t.columns[i].gap + w
	}
	return n
}

func (t *statusTable) write(out *strings.Builder, title string, span int, color bool) {
	heading := func(name string, size int) {
		out.WriteString(statusCell{name, cyan}.render(color))
		out.WriteByte(' ')
		out.WriteString(statusCell{strings.Repeat("─", size-len(name)-1), gray}.render(color))
	}
	if title == "GUESTS" {
		const countColumn = 6
		guestWidth, gap := t.widthBefore(countColumn), t.columns[countColumn].gap
		heading(title, guestWidth)
		out.WriteString(strings.Repeat(" ", gap))
		heading("BACKUPS", span-guestWidth-gap)
	} else {
		heading(title, span)
	}
	out.WriteByte('\n')
	t.writeRows(out, color)
}

func (t *statusTable) writeRows(out *strings.Builder, color bool) {
	for _, row := range t.rows {
		for i, cell := range row {
			col := t.columns[i]
			out.WriteString(strings.Repeat(" ", col.gap))
			padding := strings.Repeat(" ", t.widths[i]-displayWidth(cell.text))
			if col.right {
				out.WriteString(padding)
				out.WriteString(cell.render(color))
			} else {
				out.WriteString(cell.render(color))
				if i < len(row)-1 {
					out.WriteString(padding)
				}
			}
		}
		out.WriteByte('\n')
	}
}
