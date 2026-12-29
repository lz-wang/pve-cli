package output

import "io"

// OperationResult is the v3 mutation result. Unknown never means cancelled.
type OperationResult struct {
	Resource string `json:"resource" yaml:"resource"`
	VMID     int    `json:"vmid,omitempty" yaml:"vmid,omitempty"`
	Node     string `json:"node,omitempty" yaml:"node,omitempty"`
	Task     string `json:"task,omitempty" yaml:"task,omitempty"`
	Status   string `json:"status" yaml:"status"`
	Error    string `json:"error,omitempty" yaml:"error,omitempty"`
	Warning  string `json:"warning,omitempty" yaml:"warning,omitempty"`
	// Verified reports the post-write state check for configuration
	// mutations. nil means the outcome was not verified (submitted async,
	// unverifiable value, or no verification backend); false means the
	// re-read state differs from the requested values.
	Verified *bool `json:"verified,omitempty" yaml:"verified,omitempty"`
	// APIError preserves the original sanitized API failure when a write
	// errored but the follow-up state check confirmed the requested values.
	APIError string `json:"api_error,omitempty" yaml:"api_error,omitempty"`
}

func WriteOperation(w io.Writer, format string, r OperationResult) error {
	return Write(w, format, r, func(w io.Writer) error {
		t := grid("RESOURCE", "VMID", "NODE", "STATUS")
		t.row(r.Resource, r.VMID, r.Node, r.Status)
		t.operationNotes(r)
		return t.print(w, "")
	})
}

func (t *table) operationNotes(r OperationResult) {
	if r.Task != "" {
		t.note(r.Task)
	}
	if r.Warning != "" {
		t.note("Warning: " + r.Warning)
	}
	if r.Error != "" {
		t.note("Error: " + r.Error)
	}
	if r.Verified != nil {
		t.note("Verified: " + formatBool(*r.Verified))
	}
	if r.APIError != "" {
		t.note("API error: " + r.APIError)
	}
}
