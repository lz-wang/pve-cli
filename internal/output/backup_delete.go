package output

import "io"

type BackupDeleteResult struct {
	OperationResult `yaml:",inline"`
	Archive         string `json:"archive" yaml:"archive"`
}

func WriteBackupDelete(w io.Writer, format string, r BackupDeleteResult) error {
	return Write(w, format, r, func(w io.Writer) error {
		t := grid("NODE", "STATUS", "ARCHIVE")
		t.row(r.Node, r.Status, r.Archive)
		t.operationNotes(r.OperationResult)
		return t.print(w, "", "ARCHIVE")
	})
}
