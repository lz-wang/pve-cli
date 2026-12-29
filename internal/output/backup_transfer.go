package output

import "io"

// BackupCopyResult reports one cross-profile backup archive transfer.
type BackupCopyResult struct {
	Resource      string `json:"resource" yaml:"resource"`
	Status        string `json:"status" yaml:"status"`
	Error         string `json:"error,omitempty" yaml:"error,omitempty"`
	SourceVolid   string `json:"source_volid" yaml:"source_volid"`
	TargetStorage string `json:"target_storage" yaml:"target_storage"`
	TargetPath    string `json:"target_path" yaml:"target_path"`
	Bytes         uint64 `json:"bytes" yaml:"bytes"`
	SHA256        string `json:"sha256,omitempty" yaml:"sha256,omitempty"`
	// Resumed reports that an already published, checksum-identical archive
	// was reused instead of transferring again. Unfinished part files of
	// interrupted runs are never adopted.
	Resumed bool           `json:"resumed,omitempty" yaml:"resumed,omitempty"`
	Receipt *BackupReceipt `json:"receipt,omitempty" yaml:"receipt,omitempty"`
}

func WriteBackupCopyResult(w io.Writer, format string, result BackupCopyResult) error {
	return Write(w, format, result, func(w io.Writer) error {
		r := result
		return writeFields(w, []field{
			{"Status", r.Status}, {"Source", r.SourceVolid}, {"Target", r.TargetPath},
			{"Size", FormatBytes(r.Bytes)}, {"SHA256", r.SHA256},
			{"Resumed", formatBool(r.Resumed)}, {"Error", r.Error},
		})
	})
}
