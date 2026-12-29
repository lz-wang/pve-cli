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
		target := p.Path
		if p.VMID != 0 {
			target = fmt.Sprint(p.VMID, " ", target)
		}
		if _, e := fmt.Fprintf(w, "%s %s %s [%s] %s (activation=%s, applicable=%t, changed=%t)\n", p.Operation, p.Node, target, p.Transport, p.Status, p.Activation, p.Applicable, p.Changed); e != nil {
			return e
		}
		for _, c := range p.Changes {
			if _, e := fmt.Fprintf(w, "%s\t%v -> %v\n", c.Key, c.Before, c.After); e != nil {
				return e
			}
		}
		for _, m := range p.Warnings {
			if _, e := fmt.Fprintln(w, "Warning:", m); e != nil {
				return e
			}
		}
		return nil
	})
}
