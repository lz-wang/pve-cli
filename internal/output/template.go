package output

import "io"

// TemplateRow distinguishes downloadable templates from local volumes.
type TemplateRow struct {
	Name      string `json:"name" yaml:"name"`
	Section   string `json:"section" yaml:"section"`
	Size      uint64 `json:"size" yaml:"size"`
	Node      string `json:"node" yaml:"node"`
	Storage   string `json:"storage,omitempty" yaml:"storage,omitempty"`
	VolID     string `json:"volid,omitempty" yaml:"volid,omitempty"`
	Available bool   `json:"available" yaml:"available"`
}

func WriteTemplates(w io.Writer, format string, rows []TemplateRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("NAME", "SECTION", "SIZE", "NODE", "STORAGE", "AVAILABLE")
		for _, r := range rows {
			t.row(r.Name, r.Section, FormatBytes(r.Size), r.Node, r.Storage, formatBool(r.Available))
			t.note(r.VolID)
		}
		return t.print(w, "templates", "SECTION", "STORAGE")
	})
}
