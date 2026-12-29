package output

import "io"

type SnapshotPlan struct {
	Resource string `json:"resource" yaml:"resource"`
	VMID     int    `json:"vmid" yaml:"vmid"`
	Node     string `json:"node" yaml:"node"`
	Snapshot string `json:"snapshot" yaml:"snapshot"`
	Action   string `json:"action" yaml:"action"`
	Impact   string `json:"impact" yaml:"impact"`
}

func WriteSnapshotPlan(w io.Writer, format string, r SnapshotPlan) error {
	return Write(w, format, r, func(w io.Writer) error {
		t := grid("DRY-RUN", "RESOURCE", "VMID", "NODE", "SNAPSHOT")
		t.row(r.Action, r.Resource, r.VMID, r.Node, r.Snapshot)
		t.note(r.Impact)
		return t.print(w, "", "SNAPSHOT")
	})
}
