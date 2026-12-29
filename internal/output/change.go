package output

import (
	"fmt"
	"io"
)

type Change struct {
	Key    string `json:"key" yaml:"key"`
	Before any    `json:"before" yaml:"before"`
	After  any    `json:"after" yaml:"after"`
}

type ChangePlan struct {
	Operation  string   `json:"operation" yaml:"operation"`
	Node       string   `json:"node" yaml:"node"`
	VMID       int      `json:"vmid,omitempty" yaml:"vmid,omitempty"`
	Path       string   `json:"path,omitempty" yaml:"path,omitempty"`
	Transport  string   `json:"transport" yaml:"transport"`
	Activation string   `json:"activation" yaml:"activation"`
	DryRun     bool     `json:"dry_run" yaml:"dry_run"`
	Applicable bool     `json:"applicable" yaml:"applicable"`
	Changed    bool     `json:"changed" yaml:"changed"`
	Changes    []Change `json:"changes" yaml:"changes"`
	Warnings   []string `json:"warnings,omitempty" yaml:"warnings,omitempty"`
	Status     string   `json:"status" yaml:"status"`
}

func (p ChangePlan) Write(w io.Writer, format string) error {
	return Write(w, format, p, func(w io.Writer) error {
		t := grid("OPERATION", "NODE", "VMID", "TRANSPORT", "STATUS")
		t.row(p.Operation, p.Node, p.VMID, p.Transport, p.Status)
		t.note(p.Path)
		t.note(fmt.Sprintf("activation=%s  applicable=%t  changed=%t  dry-run=%t", p.Activation, p.Applicable, p.Changed, p.DryRun))
		if err := t.print(w, ""); err != nil {
			return err
		}
		if len(p.Changes) > 0 {
			values := grid("FIELD", "BEFORE", "AFTER")
			for _, c := range p.Changes {
				values.row(c.Key, fmt.Sprint(c.Before), fmt.Sprint(c.After))
			}
			if err := values.print(w, "", "AFTER", "BEFORE"); err != nil {
				return err
			}
		}
		for _, m := range p.Warnings {
			if _, e := fmt.Fprintln(w, "Warning:", singleLine(m)); e != nil {
				return e
			}
		}
		return nil
	})
}
