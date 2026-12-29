package output

import "io"

// LXCMountResult reports one offline mount/unmount operation on the host.
type LXCMountResult struct {
	Resource string `json:"resource" yaml:"resource"`
	VMID     int    `json:"vmid" yaml:"vmid"`
	Node     string `json:"node" yaml:"node"`
	Status   string `json:"status" yaml:"status"`
	Mounted  bool   `json:"mounted" yaml:"mounted"`
	Path     string `json:"path,omitempty" yaml:"path,omitempty"`
	Message  string `json:"message,omitempty" yaml:"message,omitempty"`
}

func WriteLXCMountResult(w io.Writer, format string, result LXCMountResult) error {
	return Write(w, format, result, func(w io.Writer) error {
		t := grid("VMID", "NODE", "MOUNTED", "PATH", "STATUS")
		t.row(result.VMID, result.Node, formatBool(result.Mounted), result.Path, result.Status)
		t.note(result.Message)
		return t.print(w, "", "PATH")
	})
}
