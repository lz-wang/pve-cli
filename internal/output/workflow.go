package output

import "io"

// WorkflowStageResult is one stage of a composed workflow. Status is one of
// succeeded, skipped, failed, partial, warning, unknown — every stage keeps
// its own result and error state, independent of the others. partial means
// the stage's task completed while its post-step failed; warning means the
// stage completed with unconfirmed risks that are not observable via the
// API.
type WorkflowStageResult struct {
	Stage  string `json:"stage" yaml:"stage"`
	Status string `json:"status" yaml:"status"`
	Task   string `json:"task,omitempty" yaml:"task,omitempty"`
	Detail string `json:"detail,omitempty" yaml:"detail,omitempty"`
}

// WorkflowResult reports a backup → transfer → verify → restore →
// post-check pipeline.
type WorkflowResult struct {
	Resource   string                `json:"resource" yaml:"resource"`
	VMID       int                   `json:"vmid" yaml:"vmid"`
	TargetVMID int                   `json:"target_vmid" yaml:"target_vmid"`
	TargetNode string                `json:"target_node,omitempty" yaml:"target_node,omitempty"`
	Archive    string                `json:"archive,omitempty" yaml:"archive,omitempty"`
	Status     string                `json:"status" yaml:"status"`
	Stages     []WorkflowStageResult `json:"stages" yaml:"stages"`
	Receipt    *BackupReceipt        `json:"receipt,omitempty" yaml:"receipt,omitempty"`
}

func WriteWorkflowResult(w io.Writer, format string, result WorkflowResult) error {
	return Write(w, format, result, func(w io.Writer) error {
		t := grid("STAGE", "STATUS", "DETAIL")
		for _, s := range result.Stages {
			t.row(s.Stage, s.Status, s.Detail)
			t.note(s.Task)
		}
		if err := summary(w, "WORKFLOW", singleLine(result.Status)); err != nil {
			return err
		}
		return t.print(w, "stages", "DETAIL")
	})
}
