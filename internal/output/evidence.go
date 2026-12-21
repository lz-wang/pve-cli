package output

type Inspection struct {
	Profile      string `json:"profile" yaml:"profile"`
	Node         string `json:"node" yaml:"node"`
	Kind         string `json:"kind" yaml:"kind"`
	VMID         int    `json:"vmid" yaml:"vmid"`
	UPID         string `json:"upid" yaml:"upid"`
	TaskType     string `json:"task_type" yaml:"task_type"`
	TaskStatus   string `json:"task_status" yaml:"task_status"`
	CurrentState string `json:"current_state" yaml:"current_state"`
	Identity     string `json:"identity" yaml:"identity"`
	Status       string `json:"status" yaml:"status"`
	Reason       string `json:"reason" yaml:"reason"`
}
type BackupReceipt struct {
	SourceProfile string `json:"source_profile" yaml:"source_profile"`
	SourceNode    string `json:"source_node" yaml:"source_node"`
	Kind          string `json:"kind" yaml:"kind"`
	VMID          uint64 `json:"vmid" yaml:"vmid"`
	SourceVolid   string `json:"source_volid" yaml:"source_volid"`
	TargetProfile string `json:"target_profile" yaml:"target_profile"`
	TargetNode    string `json:"target_node" yaml:"target_node"`
	TargetVolid   string `json:"target_volid" yaml:"target_volid"`
	RecordedAt    int64  `json:"recorded_at" yaml:"recorded_at"`
	Bytes         uint64 `json:"bytes" yaml:"bytes"`
	SHA256        string `json:"sha256" yaml:"sha256"`
	BackupUPID    string `json:"backup_upid" yaml:"backup_upid"`
	RestoreUPID   string `json:"restore_upid" yaml:"restore_upid"`
	RestoreVMID   int    `json:"restore_vmid" yaml:"restore_vmid"`
	Origin        string `json:"origin" yaml:"origin"`
	Verification  string `json:"verification" yaml:"verification"`
	RestoreStatus string `json:"restore_status" yaml:"restore_status"`
}
type ReceiptCheck struct {
	Profile         string `json:"profile" yaml:"profile"`
	Node            string `json:"node" yaml:"node"`
	Volid           string `json:"volid" yaml:"volid"`
	Inventory       string `json:"inventory" yaml:"inventory"`
	Content         string `json:"content" yaml:"content"`
	Independence    string `json:"independence" yaml:"independence"`
	RecordedRestore string `json:"recorded_restore" yaml:"recorded_restore"`
	Status          string `json:"status" yaml:"status"`
}
