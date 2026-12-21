package output

type FileResult struct {
	Operation   string `json:"operation" yaml:"operation"`
	Node        string `json:"node" yaml:"node"`
	VMID        int    `json:"vmid" yaml:"vmid"`
	Destination string `json:"destination" yaml:"destination"`
	Bytes       int64  `json:"bytes" yaml:"bytes"`
	SHA256      string `json:"sha256" yaml:"sha256"`
	Verified    bool   `json:"verified" yaml:"verified"`
	Status      string `json:"status" yaml:"status"`
}
