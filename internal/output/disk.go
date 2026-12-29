package output

import "io"

type DiskRow struct {
	VMID   int    `json:"vmid" yaml:"vmid"`
	Node   string `json:"node" yaml:"node"`
	Slot   string `json:"slot" yaml:"slot"`
	Volume string `json:"volume" yaml:"volume"`
	Device string `json:"device" yaml:"device"`
	Size   string `json:"size,omitempty" yaml:"size,omitempty"`
	Role   string `json:"role" yaml:"role"`
}
type DiskResult struct {
	OperationResult `yaml:",inline"`
	Slot            string `json:"slot" yaml:"slot"`
	Volume          string `json:"volume,omitempty" yaml:"volume,omitempty"`
}

func WriteDisks(w io.Writer, format string, rows []DiskRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("SLOT", "VOLUME", "DEVICE", "SIZE", "ROLE")
		for _, r := range rows {
			t.row(r.Slot, r.Volume, r.Device, r.Size, r.Role)
		}
		return t.print(w, "disks", "VOLUME")
	})
}
func WriteDiskResult(w io.Writer, format string, r DiskResult) error {
	return Write(w, format, r, func(w io.Writer) error {
		t := grid("RESOURCE", "VMID", "NODE", "SLOT", "STATUS")
		t.row(r.Resource, r.VMID, r.Node, r.Slot, r.Status)
		t.note(r.Volume)
		t.operationNotes(r.OperationResult)
		return t.print(w, "")
	})
}
