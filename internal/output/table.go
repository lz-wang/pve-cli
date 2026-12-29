package output

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"golang.org/x/term"
	"golang.org/x/text/width"
)

// Keep ANSI sequences out of column measurements.
type cell struct {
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
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
}

func plain(s string) cell { return cell{text: singleLine(s)} }

func statusValue(s string) cell {
	cell := plain(s)
	switch strings.ToLower(s) {
	case "online", "active", "running", "ok", "succeeded", "enabled", "recent_candidate", "passed":
		cell.style = green
	case "offline", "failed", "inactive", "error", "fail", "missing":
		cell.style = red
	case "stopped", "skip", "skipped":
		cell.style = gray
	case "partial", "unknown", "disabled", "warn", "warning", "stale":
		cell.style = yellow
	}
	return cell
}

func statusPercent(fraction float64) cell {
	cell := plain(fmt.Sprintf("%.0f%%", fraction*100))
	if fraction > 0 && cell.text == "0%" {
		cell.text = "<1%"
	}
	switch {
	case fraction >= 0.9:
		cell.style = red
	case fraction >= 0.8:
		cell.style = yellow
	}
	return cell
}

func cpuPercent(fraction float64) cell {
	c := statusPercent(fraction)
	c.text = strings.TrimSuffix(fmt.Sprintf("%.1f", fraction*100), ".0") + "%"
	if fraction > 0 && c.text == "0%" {
		c.text = "<0.1%"
	}
	return c
}

func (c cell) render(color bool) string {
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

type column struct {
	label string
	gap   int
	right bool
}

type table struct {
	columns []column
	rows    [][]cell
	widths  []int
	notes   map[int][]cell
}

func newTable(columns []column) *table {
	t := &table{columns: columns, widths: make([]int, len(columns))}
	if columns[0].label == "" {
		return t
	}
	header := make([]cell, len(columns))
	for i, col := range columns {
		header[i] = cell{singleLine(col.label), cyan}
	}
	t.add(header...)
	return t
}

func (t *table) add(row ...cell) {
	for i, cell := range row {
		t.widths[i] = max(t.widths[i], displayWidth(cell.text))
	}
	t.rows = append(t.rows, row)
}

func (t *table) width() int {
	return t.widthBefore(len(t.columns))
}

func (t *table) widthBefore(column int) int {
	n := 0
	for i, w := range t.widths[:column] {
		n += t.columns[i].gap + w
	}
	return n
}

func (t *table) write(out *strings.Builder, title string, span int, color bool) {
	heading := func(name string, size int) {
		out.WriteString(cell{name, cyan}.render(color))
		out.WriteByte(' ')
		out.WriteString(cell{strings.Repeat("─", max(0, size-displayWidth(name)-1)), gray}.render(color))
	}
	if title == "GUESTS" && len(t.columns) >= 2 && t.columns[len(t.columns)-2].label == "COUNT" {
		countColumn := len(t.columns) - 2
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

func (t *table) writeRows(out *strings.Builder, color bool) {
	for index, row := range t.rows {
		for len(row) > 0 && row[len(row)-1].text == "" {
			row = row[:len(row)-1]
		}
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
		for _, note := range t.notes[index] {
			out.WriteString("  ")
			out.WriteString(note.render(color))
			out.WriteByte('\n')
		}
	}
}

// Use a predictable layout when stdout is redirected. A real terminal
// supplies its own width, independently of the color preference.
type terminal struct {
	width int
	color bool
}

func terminalFor(w io.Writer) terminal {
	t := terminal{width: 80}
	if f, ok := w.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		t.color = os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
		if n, _, err := term.GetSize(int(f.Fd())); err == nil && n > 0 {
			t.width = n
		}
	}
	return t
}

func grid(labels ...string) *table {
	cols := make([]column, len(labels))
	for i, label := range labels {
		cols[i] = column{label: label, gap: 2}
		switch label {
		case "VMID", "ID", "CPUS", "CPU", "vCPU", "MEM", "MEM GiB", "MEMORY (GiB)", "DISK GiB", "DISK (GiB)", "DISK", "SIZE", "USED", "AVAILABLE", "AVAIL", "TOTAL", "USAGE", "USED%", "COUNT", "ARCHIVES", "FILES", "POS", "UPTIME", "USED (GiB)", "TOTAL (GiB)", "NEWID", "UID", "GID", "BYTES", "LINE":
			cols[i].right = true
		}
	}
	cols[0].gap = 0
	return newTable(cols)
}

func value(label string, v any) cell {
	if c, ok := v.(cell); ok {
		return c
	}
	s := empty(fmt.Sprint(v))
	switch label {
	case "PROFILE":
		return cell{singleLine(s), bold}
	case "STATUS", "HEALTH", "RESULT", "STATE":
		return statusValue(s)
	}
	return plain(s)
}

func (t *table) row(values ...any) {
	row := make([]cell, len(values))
	for i, v := range values {
		row[i] = value(t.columns[i].label, v)
	}
	t.add(row...)
}

func (t *table) note(text string) {
	if text != "" && text != "-" {
		t.annotate(len(t.rows)-1, plain(text))
	}
}

func (t *table) annotate(index int, c cell) {
	if t.notes == nil {
		t.notes = make(map[int][]cell)
	}
	t.notes[index] = append(t.notes[index], c)
}

// Move secondary columns below their own record. Never shorten identifiers
// or reconstruct user-facing values from already styled strings.
func (t *table) remove(i int, keep bool) {
	label := t.columns[i].label
	for n, row := range t.rows {
		c := row[i]
		if keep && n > 0 && c.text != "" && !(c.text == "-" && (label == "COMMENTS" || label == "TAGS" || label == "EXCLUDED")) {
			c.text = label + "  " + c.text
			t.annotate(n, c)
		}
		t.rows[n] = append(row[:i], row[i+1:]...)
	}
	t.columns = append(t.columns[:i], t.columns[i+1:]...)
	t.widths = append(t.widths[:i], t.widths[i+1:]...)
	if i == 0 {
		t.columns[0].gap = 0
	}
}

func (t *table) fit(limit int, secondary ...string) {
	// A long message or path should not force every short value onto
	// a second line. Keep the column if its heading still fits.
	last := len(t.columns) - 1
	switch label := t.columns[last].label; label {
	case "MESSAGE", "DETAIL", "DETAILS", "VALUE", "":
		room := limit - t.widthBefore(last) - t.columns[last].gap
		if room >= displayWidth(label) && room < t.widths[last] {
			for i, row := range t.rows {
				if displayWidth(row[last].text) > room {
					t.annotate(i, row[last])
					row[last] = plain("")
				}
			}
			t.widths[last] = room
		}
	}
	for _, name := range secondary {
		if t.width() <= limit {
			return
		}
		for i, col := range t.columns {
			if col.label == name && len(t.columns) > 1 {
				t.remove(i, true)
				break
			}
		}
	}
	// Keep the primary identity and place the other values below it on
	// unusually narrow screens. An individual long value stays copyable.
	if t.columns[0].label != "" && t.width() > limit {
		for len(t.columns) > 1 && t.width() > limit {
			t.remove(len(t.columns)-1, true)
		}
	}
}

func (t *table) print(w io.Writer, noun string, secondary ...string) error {
	term := terminalFor(w)
	var out strings.Builder
	if noun != "" && (len(t.rows) == 0 || (len(t.rows) == 1 && t.columns[0].label != "")) {
		fmt.Fprintf(&out, "No matching %s.\n", noun)
	} else {
		t.fit(term.width, secondary...)
		t.writeRows(&out, term.color)
	}
	_, err := io.WriteString(w, out.String())
	return err
}

type field struct {
	name  string
	value any
}

func writeFields(w io.Writer, fields []field) error {
	t := grid("", "")
	for _, f := range fields {
		v := value(strings.ToUpper(f.name), f.value)
		t.add(plain(f.name+":"), v)
	}
	return t.print(w, "")
}

// context moves a common prefix to the heading only if all rows share it.
func (t *table) context(w io.Writer, title string, n int) error {
	if len(t.rows) < 2 {
		return nil
	}
	var parts []string
	for i, col := range t.columns[:n] {
		first := t.rows[1][i].text
		for _, row := range t.rows[2:] {
			if row[i].text != first {
				return nil
			}
		}
		if first != "-" {
			parts = append(parts, col.label+" "+first)
		}
	}
	if err := summary(w, title, strings.Join(parts, "    ")); err != nil {
		return err
	}
	for range n {
		t.remove(0, false)
	}
	return nil
}
