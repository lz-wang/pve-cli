package output

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	FormatTable = "table"
	FormatJSON  = "json"
	FormatYAML  = "yaml"
)

type DoctorStatus string

const DoctorStatusUnknown DoctorStatus = "unknown"

const (
	DoctorStatusOK   DoctorStatus = "ok"
	DoctorStatusWarn DoctorStatus = "warn"
	DoctorStatusFail DoctorStatus = "fail"
	DoctorStatusSkip DoctorStatus = "skip"
)

type NodeRow struct {
	Name    string  `json:"name" yaml:"name"`
	Status  string  `json:"status" yaml:"status"`
	CPU     float64 `json:"cpu" yaml:"cpu"`
	Mem     uint64  `json:"mem" yaml:"mem"`
	MaxMem  uint64  `json:"max_mem" yaml:"max_mem"`
	Disk    uint64  `json:"disk" yaml:"disk"`
	MaxDisk uint64  `json:"max_disk" yaml:"max_disk"`
	Uptime  uint64  `json:"uptime" yaml:"uptime"`
}

type NodeDetail struct {
	Name          string  `json:"name" yaml:"name"`
	Status        string  `json:"status" yaml:"status"`
	CPU           float64 `json:"cpu" yaml:"cpu"`
	Mem           uint64  `json:"mem" yaml:"mem"`
	MaxMem        uint64  `json:"max_mem" yaml:"max_mem"`
	Disk          uint64  `json:"disk" yaml:"disk"`
	MaxDisk       uint64  `json:"max_disk" yaml:"max_disk"`
	Uptime        uint64  `json:"uptime" yaml:"uptime"`
	PVEVersion    string  `json:"pve_version" yaml:"pve_version"`
	KernelVersion string  `json:"kernel_version" yaml:"kernel_version"`
	LoadAverage   string  `json:"load_average" yaml:"load_average"`
	CPUModel      string  `json:"cpu_model" yaml:"cpu_model"`
	CPUCores      int     `json:"cpu_cores" yaml:"cpu_cores"`
	CPUSockets    int     `json:"cpu_sockets" yaml:"cpu_sockets"`
}

type GuestRow struct {
	Kind       string  `json:"kind" yaml:"kind"`
	VMID       uint64  `json:"vmid" yaml:"vmid"`
	Name       string  `json:"name" yaml:"name"`
	Node       string  `json:"node" yaml:"node"`
	Status     string  `json:"status" yaml:"status"`
	CPUs       int     `json:"cpus" yaml:"cpus"`
	CPUMissing bool    `json:"cpu_missing,omitempty" yaml:"cpu_missing,omitempty"`
	MemMissing bool    `json:"mem_missing,omitempty" yaml:"mem_missing,omitempty"`
	CPU        float64 `json:"cpu" yaml:"cpu"`
	Mem        uint64  `json:"mem" yaml:"mem"`
	MaxMem     uint64  `json:"max_mem" yaml:"max_mem"`
	MaxDisk    uint64  `json:"max_disk" yaml:"max_disk"`
	Uptime     uint64  `json:"uptime" yaml:"uptime"`
	Tags       string  `json:"tags,omitempty" yaml:"tags,omitempty"`
}

type CloneResult struct {
	Resource string `json:"resource" yaml:"resource"`
	Status   string `json:"status" yaml:"status"`
	Error    string `json:"error,omitempty" yaml:"error,omitempty"`
	VMID     int    `json:"vmid" yaml:"vmid"`
	Node     string `json:"node" yaml:"node"`

	Kind       string `json:"kind" yaml:"kind"`
	SourceVMID uint64 `json:"source_vmid" yaml:"source_vmid"`
	NewVMID    uint64 `json:"new_vmid" yaml:"new_vmid"`
	SourceNode string `json:"source_node" yaml:"source_node"`
	TargetNode string `json:"target_node" yaml:"target_node"`
	Name       string `json:"name" yaml:"name"`
	Task       string `json:"task,omitempty" yaml:"task,omitempty"`
}

type SnapshotRow struct {
	Kind        string `json:"kind" yaml:"kind"`
	VMID        uint64 `json:"vmid" yaml:"vmid"`
	Node        string `json:"node" yaml:"node"`
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description" yaml:"description"`
	Parent      string `json:"parent" yaml:"parent"`
	Snaptime    int64  `json:"snaptime" yaml:"snaptime"`
	VMState     int    `json:"vmstate" yaml:"vmstate"`
	State       string `json:"state" yaml:"state"`
}

type BackupRow struct {
	Node        string `json:"node" yaml:"node"`
	Storage     string `json:"storage" yaml:"storage"`
	Kind        string `json:"kind" yaml:"kind"`
	VMID        uint64 `json:"vmid" yaml:"vmid"`
	VolID       string `json:"volid" yaml:"volid"`
	Format      string `json:"format" yaml:"format"`
	Size        uint64 `json:"size" yaml:"size"`
	Used        uint64 `json:"used,omitempty" yaml:"used,omitempty"`
	CTime       uint64 `json:"ctime" yaml:"ctime"`
	Protected   string `json:"protected,omitempty" yaml:"protected,omitempty"`
	Encrypted   string `json:"encrypted,omitempty" yaml:"encrypted,omitempty"`
	VerifyState string `json:"verify_state,omitempty" yaml:"verify_state,omitempty"`
	Notes       string `json:"notes,omitempty" yaml:"notes,omitempty"`
}

type BackupResult struct {
	Resource string `json:"resource" yaml:"resource"`
	Status   string `json:"status" yaml:"status"`
	Error    string `json:"error,omitempty" yaml:"error,omitempty"`

	Kind    string `json:"kind" yaml:"kind"`
	VMID    uint64 `json:"vmid" yaml:"vmid"`
	Node    string `json:"node" yaml:"node"`
	Storage string `json:"storage" yaml:"storage"`
	// Mode is the requested backup mode (legacy alias of RequestedMode).
	Mode string `json:"mode" yaml:"mode"`
	// RequestedMode always records what the operator asked for.
	RequestedMode string `json:"requested_mode" yaml:"requested_mode"`
	// EffectiveMode reports the mode the task actually used. It is only set
	// from reliable task-log evidence ("snapshot"/"suspend"/"stop") and is
	// "unknown" whenever the task did not finish, the log was unreadable,
	// or the log has no unambiguous mode marker. Success is never used to
	// infer the mode.
	EffectiveMode string `json:"effective_mode" yaml:"effective_mode"`
	// EffectiveModeSource names where EffectiveMode came from; empty when
	// the mode is unknown. Currently "task_log".
	EffectiveModeSource string         `json:"effective_mode_source,omitempty" yaml:"effective_mode_source,omitempty"`
	Task                string         `json:"task,omitempty" yaml:"task,omitempty"`
	Receipt             *BackupReceipt `json:"receipt,omitempty" yaml:"receipt,omitempty"`
}

type RestoreResult struct {
	Resource string `json:"resource" yaml:"resource"`
	// Status is the overall operation outcome: succeeded, submitted,
	// failed, unknown — or partial when the archive restored but the
	// post-restore configuration failed. A partial result always pairs
	// with a non-zero exit.
	Status string `json:"status" yaml:"status"`
	Error  string `json:"error,omitempty" yaml:"error,omitempty"`
	// RestoreStatus reports the archive restore task itself (submitted/
	// succeeded/failed/unknown), independent of what came after it.
	RestoreStatus string `json:"restore_status" yaml:"restore_status"`
	// PostConfigStatus reports the post-restore configuration (bridge
	// mapping): succeeded, failed, or skipped when no mapping was
	// requested or the restore never completed.
	PostConfigStatus string `json:"post_config_status" yaml:"post_config_status"`

	Kind    string `json:"kind" yaml:"kind"`
	VMID    uint64 `json:"vmid" yaml:"vmid"`
	Node    string `json:"node" yaml:"node"`
	Archive string `json:"archive" yaml:"archive"`
	Storage string `json:"storage,omitempty" yaml:"storage,omitempty"`
	Task    string `json:"task,omitempty" yaml:"task,omitempty"`
}

type StatusReport struct {
	Complete        bool                `json:"complete" yaml:"complete"`
	ComponentErrors map[string][]string `json:"component_errors,omitempty" yaml:"component_errors,omitempty"`
	Nodes           NodeSummary         `json:"nodes" yaml:"nodes"`
	Guests          GuestSummary        `json:"guests" yaml:"guests"`
	Storages        StorageSummary      `json:"storages" yaml:"storages"`
	Backups         BackupSummary       `json:"backups" yaml:"backups"`
	Issues          []StatusIssue       `json:"issues,omitempty" yaml:"issues,omitempty"`
}

type NodeSummary struct {
	Total   int       `json:"total" yaml:"total"`
	Online  int       `json:"online" yaml:"online"`
	Offline int       `json:"offline" yaml:"offline"`
	Rows    []NodeRow `json:"rows,omitempty" yaml:"rows,omitempty"`
}

type GuestSummary struct {
	Total   int `json:"total" yaml:"total"`
	Running int `json:"running" yaml:"running"`
	Stopped int `json:"stopped" yaml:"stopped"`
	VM      int `json:"vm" yaml:"vm"`
	LXC     int `json:"lxc" yaml:"lxc"`
}

type StorageSummary struct {
	Total  int          `json:"total" yaml:"total"`
	Active int          `json:"active" yaml:"active"`
	Rows   []StorageRow `json:"rows,omitempty" yaml:"rows,omitempty"`
}

type BackupSummary struct {
	Count       int    `json:"count" yaml:"count"`
	LatestCtime uint64 `json:"latest_ctime,omitempty" yaml:"latest_ctime,omitempty"`
}

type StatusIssue struct {
	Component string `json:"component" yaml:"component"`
	Message   string `json:"message" yaml:"message"`
}

type BulkGuestResult struct {
	Kind   string `json:"kind" yaml:"kind"`
	VMID   uint64 `json:"vmid" yaml:"vmid"`
	Node   string `json:"node" yaml:"node"`
	Name   string `json:"name" yaml:"name"`
	Action string `json:"action" yaml:"action"`
	Status string `json:"status" yaml:"status"`
	Task   string `json:"task,omitempty" yaml:"task,omitempty"`
	Error  string `json:"error,omitempty" yaml:"error,omitempty"`
}

type AgentNetworkRow struct {
	Name            string   `json:"name" yaml:"name"`
	HardwareAddress string   `json:"hardware_address,omitempty" yaml:"hardware_address,omitempty"`
	Addresses       []string `json:"addresses,omitempty" yaml:"addresses,omitempty"`
}

type AgentExecResult struct {
	ErrorType string `json:"error_type,omitempty" yaml:"error_type,omitempty"`
	ExitCode  int    `json:"exit_code" yaml:"exit_code"`
	Signal    int    `json:"signal,omitempty" yaml:"signal,omitempty"`
	Stdout    string `json:"stdout,omitempty" yaml:"stdout,omitempty"`
	Stderr    string `json:"stderr,omitempty" yaml:"stderr,omitempty"`
	Truncated bool   `json:"truncated,omitempty" yaml:"truncated,omitempty"`
}

type CloudInitIPConfig struct {
	Device string `json:"device" yaml:"device"`
	Config string `json:"config" yaml:"config"`
}

type CloudInitCustom struct {
	Device string `json:"device" yaml:"device"`
	Volume string `json:"volume" yaml:"volume"`
}

// CloudInitConfig is the normalized PVE-native cloud-init view of a VM. The
// cipassword value is never echoed; only password_configured is reported.
type CloudInitConfig struct {
	VMID               uint64              `json:"vmid" yaml:"vmid"`
	Node               string              `json:"node" yaml:"node"`
	User               string              `json:"user,omitempty" yaml:"user,omitempty"`
	PasswordConfigured bool                `json:"password_configured" yaml:"password_configured"`
	SSHKeys            string              `json:"ssh_keys,omitempty" yaml:"ssh_keys,omitempty"`
	IPConfigs          []CloudInitIPConfig `json:"ip_configs,omitempty" yaml:"ip_configs,omitempty"`
	Nameserver         string              `json:"nameserver,omitempty" yaml:"nameserver,omitempty"`
	SearchDomain       string              `json:"searchdomain,omitempty" yaml:"searchdomain,omitempty"`
	Type               string              `json:"type,omitempty" yaml:"type,omitempty"`
	Custom             []CloudInitCustom   `json:"custom,omitempty" yaml:"custom,omitempty"`
}

type NetworkRow struct {
	Node        string `json:"node" yaml:"node"`
	Name        string `json:"name" yaml:"name"`
	Type        string `json:"type,omitempty" yaml:"type,omitempty"`
	Active      bool   `json:"active" yaml:"active"`
	Autostart   bool   `json:"autostart" yaml:"autostart"`
	Address     string `json:"address,omitempty" yaml:"address,omitempty"`
	CIDR        string `json:"cidr,omitempty" yaml:"cidr,omitempty"`
	Gateway     string `json:"gateway,omitempty" yaml:"gateway,omitempty"`
	BridgePorts string `json:"bridge_ports,omitempty" yaml:"bridge_ports,omitempty"`
	BondSlaves  string `json:"bond_slaves,omitempty" yaml:"bond_slaves,omitempty"`
	VLANAware   bool   `json:"vlan_aware" yaml:"vlan_aware"`
	Comments    string `json:"comments,omitempty" yaml:"comments,omitempty"`
}

type FirewallStatusRow struct {
	Scope   string `json:"scope" yaml:"scope"`
	Node    string `json:"node" yaml:"node"`
	VMID    uint64 `json:"vmid,omitempty" yaml:"vmid,omitempty"`
	Enabled bool   `json:"enabled" yaml:"enabled"`
}

type FirewallRuleRow struct {
	Scope       string `json:"scope" yaml:"scope"`
	Node        string `json:"node" yaml:"node"`
	VMID        uint64 `json:"vmid,omitempty" yaml:"vmid,omitempty"`
	Position    int    `json:"position" yaml:"position"`
	Enabled     bool   `json:"enabled" yaml:"enabled"`
	Direction   string `json:"direction,omitempty" yaml:"direction,omitempty"`
	Action      string `json:"action,omitempty" yaml:"action,omitempty"`
	Interface   string `json:"interface,omitempty" yaml:"interface,omitempty"`
	Source      string `json:"source,omitempty" yaml:"source,omitempty"`
	Destination string `json:"destination,omitempty" yaml:"destination,omitempty"`
	Protocol    string `json:"protocol,omitempty" yaml:"protocol,omitempty"`
	SourcePort  string `json:"source_port,omitempty" yaml:"source_port,omitempty"`
	DestPort    string `json:"dest_port,omitempty" yaml:"dest_port,omitempty"`
	Log         string `json:"log,omitempty" yaml:"log,omitempty"`
	Comment     string `json:"comment,omitempty" yaml:"comment,omitempty"`
}

type StorageRow struct {
	Node         string  `json:"node" yaml:"node"`
	Storage      string  `json:"storage" yaml:"storage"`
	Type         string  `json:"type" yaml:"type"`
	Active       bool    `json:"active" yaml:"active"`
	Enabled      bool    `json:"enabled" yaml:"enabled"`
	Shared       bool    `json:"shared" yaml:"shared"`
	Content      string  `json:"content" yaml:"content"`
	Used         uint64  `json:"used" yaml:"used"`
	Avail        uint64  `json:"avail" yaml:"avail"`
	Total        uint64  `json:"total" yaml:"total"`
	UsedFraction float64 `json:"used_fraction" yaml:"used_fraction"`
}

type StorageContentRow struct {
	Node        string `json:"node" yaml:"node"`
	Storage     string `json:"storage" yaml:"storage"`
	Content     string `json:"content" yaml:"content"`
	VMID        uint64 `json:"vmid,omitempty" yaml:"vmid,omitempty"`
	VolID       string `json:"volid" yaml:"volid"`
	Format      string `json:"format,omitempty" yaml:"format,omitempty"`
	Size        uint64 `json:"size" yaml:"size"`
	Used        uint64 `json:"used,omitempty" yaml:"used,omitempty"`
	CTime       uint64 `json:"ctime,omitempty" yaml:"ctime,omitempty"`
	Protected   string `json:"protected,omitempty" yaml:"protected,omitempty"`
	Encrypted   string `json:"encrypted,omitempty" yaml:"encrypted,omitempty"`
	VerifyState string `json:"verify_state,omitempty" yaml:"verify_state,omitempty"`
	Notes       string `json:"notes,omitempty" yaml:"notes,omitempty"`
}

type DoctorRow struct {
	Check   string       `json:"check" yaml:"check"`
	Status  DoctorStatus `json:"status" yaml:"status"`
	Message string       `json:"message" yaml:"message"`
}

type CheckRow struct {
	LatestBackup uint64       `json:"latest_backup,omitempty" yaml:"latest_backup,omitempty"`
	Value        float64      `json:"value,omitempty" yaml:"value,omitempty"`
	Threshold    float64      `json:"threshold,omitempty" yaml:"threshold,omitempty"`
	Check        string       `json:"check" yaml:"check"`
	Status       DoctorStatus `json:"status" yaml:"status"`
	Resource     string       `json:"resource,omitempty" yaml:"resource,omitempty"`
	Message      string       `json:"message" yaml:"message"`
}

type TaskRow struct {
	UPID       string `json:"upid" yaml:"upid"`
	Node       string `json:"node" yaml:"node"`
	Type       string `json:"type" yaml:"type"`
	ID         string `json:"id,omitempty" yaml:"id,omitempty"`
	User       string `json:"user,omitempty" yaml:"user,omitempty"`
	Status     string `json:"status" yaml:"status"`
	ExitStatus string `json:"exit_status,omitempty" yaml:"exit_status,omitempty"`
	StartTime  int64  `json:"start_time,omitempty" yaml:"start_time,omitempty"`
	EndTime    int64  `json:"end_time,omitempty" yaml:"end_time,omitempty"`
}

type TaskLogRow struct {
	Line int    `json:"line" yaml:"line"`
	Text string `json:"text" yaml:"text"`
}

type VersionInfo struct {
	Version   string `json:"version" yaml:"version"`
	Commit    string `json:"commit" yaml:"commit"`
	Date      string `json:"date" yaml:"date"`
	GoVersion string `json:"go_version" yaml:"go_version"`
	OS        string `json:"os" yaml:"os"`
	Arch      string `json:"arch" yaml:"arch"`
}

func ValidateFormat(format string) error {
	switch strings.ToLower(format) {
	case FormatTable, FormatJSON, FormatYAML:
		return nil
	default:
		return fmt.Errorf("invalid output format %q, expected table, json, or yaml", format)
	}
}

func NormalizeFormat(format string) string {
	if format == "" {
		return FormatTable
	}
	switch lower := strings.ToLower(format); lower {
	case FormatTable, FormatJSON, FormatYAML:
		return lower
	default:
		// Keep invalid input intact for diagnostics.
		return format
	}
}

func Write(w io.Writer, format string, value any, writeTable func(io.Writer) error) error {
	format = NormalizeFormat(format)
	if err := ValidateFormat(format); err != nil {
		return err
	}

	switch format {
	case FormatJSON:
		// Empty result lists are arrays. Leave nested fields and native PVE values intact.
		if v := reflect.ValueOf(value); v.Kind() == reflect.Slice && v.IsNil() {
			value = reflect.MakeSlice(v.Type(), 0, 0).Interface()
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(value)
	case FormatYAML:
		data, err := yaml.Marshal(value)
		if err != nil {
			return fmt.Errorf("encode yaml: %w", err)
		}
		_, err = w.Write(data)
		return err
	case FormatTable:
		if writeTable == nil {
			return errors.New("table renderer is required")
		}
		return writeTable(w)
	default:
		return nil
	}
}

func WriteNodeRows(w io.Writer, format string, rows []NodeRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("NAME", "STATUS", "CPU", "MEMORY (GiB)", "USED", "DISK (GiB)", "UPTIME")
		for _, r := range rows {
			cpu, mem, used := nodeUsage(r)
			disk := "-"
			if r.MaxDisk > 0 {
				disk = gib(r.Disk) + " / " + gib(r.MaxDisk)
			}
			t.row(r.Name, r.Status, cpu, mem, used, disk, formatUptime(r.Uptime, " "))
		}
		return t.print(w, "nodes", "DISK (GiB)", "UPTIME")
	})
}

func WriteCheckRows(w io.Writer, format string, rows []CheckRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		return checkTable(w, single(rows), false)
	})
}

func WriteAgentNetworkRows(w io.Writer, format string, rows []AgentNetworkRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("NAME", "HARDWARE_ADDRESS", "ADDRESSES")
		for _, r := range rows {
			t.row(r.Name, r.HardwareAddress, strings.Join(r.Addresses, ", "))
		}
		return t.print(w, "interfaces", "ADDRESSES")
	})
}

func WriteAgentExecResult(w io.Writer, format string, result AgentExecResult) error {
	return Write(w, format, result, func(w io.Writer) error {
		t := grid("", "")
		t.row("ExitCode:", result.ExitCode)
		t.row("Signal:", result.Signal)
		for _, stream := range [][2]string{{"Stdout:", result.Stdout}, {"Stderr:", result.Stderr}} {
			label := stream[0]
			for _, line := range strings.Split(stream[1], "\n") {
				t.add(plain(label), plain(line))
				label = ""
			}
		}
		t.row("Truncated:", formatBool(result.Truncated))
		return t.print(w, "")
	})
}

func WriteCloudInitConfig(w io.Writer, format string, row CloudInitConfig) error {
	return Write(w, format, row, func(w io.Writer) error {
		lines := []field{
			{"VMID", fmt.Sprint(row.VMID)},
			{"Node", row.Node},
			{"User", empty(row.User)},
			{"PasswordConfigured", formatBool(row.PasswordConfigured)},
			{"SSHKeys", empty(row.SSHKeys)},
			{"Nameserver", empty(row.Nameserver)},
			{"SearchDomain", empty(row.SearchDomain)},
			{"Type", empty(row.Type)},
		}
		for _, ip := range row.IPConfigs {
			lines = append(lines, field{ip.Device, ip.Config})
		}
		for _, c := range row.Custom {
			lines = append(lines, field{"cicustom:" + c.Device, c.Volume})
		}
		return writeFields(w, lines)
	})
}

func WriteNetworkRows(w io.Writer, format string, rows []NetworkRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("NODE", "NAME", "TYPE", "ACTIVE", "AUTO", "ADDRESS", "GATEWAY", "PORTS", "VLAN", "COMMENTS")
		for _, r := range rows {
			ports := r.BridgePorts
			if ports == "" {
				ports = r.BondSlaves
			}
			address := r.CIDR
			if address == "" {
				address = r.Address
			}
			t.row(r.Node, r.Name, r.Type, formatBool(r.Active), formatBool(r.Autostart), address, r.Gateway, ports, formatBool(r.VLANAware), r.Comments)
		}
		return t.print(w, "interfaces", "COMMENTS", "PORTS", "VLAN", "GATEWAY")
	})
}

func WriteNetworkDetail(w io.Writer, format string, row NetworkRow) error {
	return Write(w, format, row, func(w io.Writer) error {
		lines := []field{
			{"Node", row.Node},
			{"Name", row.Name},
			{"Type", empty(row.Type)},
			{"Active", formatBool(row.Active)},
			{"Autostart", formatBool(row.Autostart)},
			{"Address", empty(row.Address)},
			{"CIDR", empty(row.CIDR)},
			{"Gateway", empty(row.Gateway)},
			{"Bridge Ports", empty(row.BridgePorts)},
			{"Bond Slaves", empty(row.BondSlaves)},
			{"VLAN Aware", formatBool(row.VLANAware)},
			{"Comments", empty(row.Comments)},
		}
		return writeFields(w, lines)
	})
}

func WriteFirewallStatus(w io.Writer, format string, row FirewallStatusRow) error {
	return Write(w, format, row, func(w io.Writer) error {
		lines := []field{
			{"Scope", row.Scope},
			{"Node", row.Node},
			{"VMID", formatOptionalUint(row.VMID)},
			{"Enabled", formatBool(row.Enabled)},
		}
		return writeFields(w, lines)
	})
}

func WriteFirewallRuleRows(w io.Writer, format string, rows []FirewallRuleRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("SCOPE", "NODE", "VMID", "POS", "ENABLED", "DIR", "ACTION", "IFACE", "SOURCE", "DEST", "PROTO")
		for _, r := range rows {
			t.row(r.Scope, r.Node, formatOptionalUint(r.VMID), r.Position, formatBool(r.Enabled), r.Direction, r.Action, r.Interface, r.Source, r.Destination, r.Protocol)
			var details []string
			for _, f := range [][2]string{{"SPORT ", r.SourcePort}, {"DPORT ", r.DestPort}, {"LOG ", r.Log}, {"", r.Comment}} {
				if f[1] != "" {
					details = append(details, f[0]+f[1])
				}
			}
			t.note(strings.Join(details, "    "))
		}
		if err := t.context(w, "FIREWALL", 3); err != nil {
			return err
		}
		return t.print(w, "firewall rules", "IFACE", "DEST", "SOURCE")
	})
}

func WriteNodeDetail(w io.Writer, format string, row NodeDetail) error {
	return Write(w, format, row, func(w io.Writer) error {
		lines := []field{
			{"Name", row.Name},
			{"Status", empty(row.Status)},
			{"CPU", cpuPercent(row.CPU)},
			{"Memory", FormatBytes(row.Mem)},
			{"Max Memory", FormatBytes(row.MaxMem)},
			{"Disk", FormatBytes(row.Disk)},
			{"Max Disk", FormatBytes(row.MaxDisk)},
			{"Uptime", formatUptime(row.Uptime, " ")},
			{"PVE Version", empty(row.PVEVersion)},
			{"Kernel Version", empty(row.KernelVersion)},
			{"Load Average", empty(row.LoadAverage)},
			{"CPU Model", empty(row.CPUModel)},
			{"CPU Cores", fmt.Sprint(row.CPUCores)},
			{"CPU Sockets", fmt.Sprint(row.CPUSockets)},
		}
		return writeFields(w, lines)
	})
}

func WriteDoctorRows(w io.Writer, format string, rows []DoctorRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("CHECK", "STATUS", "MESSAGE")
		for _, r := range rows {
			t.row(r.Check, r.Status, r.Message)
		}
		return t.print(w, "checks", "MESSAGE")
	})
}

func WriteTaskRows(w io.Writer, format string, rows []TaskRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		return taskTable(w, single(rows), false)
	})
}

func WriteTaskDetail(w io.Writer, format string, row TaskRow) error {
	return Write(w, format, row, func(w io.Writer) error {
		lines := []field{
			{"UPID", row.UPID},
			{"Node", empty(row.Node)},
			{"Type", empty(row.Type)},
			{"ID", empty(row.ID)},
			{"User", empty(row.User)},
			{"Status", empty(row.Status)},
			{"ExitStatus", empty(row.ExitStatus)},
			{"StartTime", formatUnixTime(row.StartTime)},
			{"EndTime", formatUnixTime(row.EndTime)},
		}
		return writeFields(w, lines)
	})
}

func WriteTaskLogRows(w io.Writer, format string, rows []TaskLogRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("", "")
		t.columns[0].right = true
		for _, r := range rows {
			t.add(plain(fmt.Sprint(r.Line)), plain(r.Text))
		}
		return t.print(w, "log lines")
	})
}

func WriteVersionInfo(w io.Writer, format string, info VersionInfo) error {
	return Write(w, format, info, func(w io.Writer) error {
		t := grid("VERSION", "COMMIT", "DATE", "GO", "OS", "ARCH")
		t.row(info.Version, info.Commit, info.Date, info.GoVersion, info.OS, info.Arch)
		return t.print(w, "", "DATE")
	})
}

func WriteGuestRows(w io.Writer, format string, rows []GuestRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		return guestList(w, single(rows), false, false)
	})
}

func WriteGuestRowsWithKind(w io.Writer, format string, rows []GuestRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		return guestTable(w, single(rows), false)
	})
}

func WriteGuestDetail(w io.Writer, format string, row GuestRow) error {
	return Write(w, format, row, func(w io.Writer) error {
		mem := FormatBytes(row.Mem)
		if row.MemMissing {
			mem = "-"
		}
		lines := []field{
			{"Kind", row.Kind},
			{"VMID", fmt.Sprint(row.VMID)},
			{"Name", empty(row.Name)},
			{"Node", row.Node},
			{"Status", row.Status},
			{"CPUs", fmt.Sprint(row.CPUs)},
			{"CPU", guestCPU(row)},
			{"Memory", mem},
			{"Max Memory", FormatBytes(row.MaxMem)},
			{"Max Disk", FormatBytes(row.MaxDisk)},
			{"Uptime", formatUptime(row.Uptime, " ")},
			{"Tags", empty(row.Tags)},
		}
		return writeFields(w, lines)
	})
}

func WriteCloneResult(w io.Writer, format string, result CloneResult) error {
	return Write(w, format, result, func(w io.Writer) error {
		t := grid("KIND", "SOURCE", "NEWID", "SOURCE_NODE", "TARGET_NODE", "NAME", "STATUS")
		r := result
		t.row(r.Kind, r.SourceVMID, r.NewVMID, r.SourceNode, r.TargetNode, r.Name, r.Status)
		t.note(r.Task)
		t.note(r.Error)
		return t.print(w, "", "NAME")
	})
}

func WriteSnapshotRows(w io.Writer, format string, rows []SnapshotRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("NODE", "KIND", "VMID", "NAME", "PARENT", "SNAPTIME (UTC)", "VMSTATE", "STATE")
		for _, r := range rows {
			t.row(r.Node, r.Kind, r.VMID, r.Name, r.Parent, utcStamp(r.Snaptime), r.VMState, r.State)
			t.note(r.Description)
		}
		if err := t.context(w, "SNAPSHOTS", 3); err != nil {
			return err
		}
		return t.print(w, "snapshots", "VMSTATE", "PARENT", "SNAPTIME (UTC)")
	})
}

func WriteBackupRows(w io.Writer, format string, rows []BackupRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("NODE", "STORAGE", "KIND", "VMID", "FORMAT", "SIZE", "CREATED (UTC)", "PROTECTED", "VERIFY")
		for _, r := range rows {
			t.row(r.Node, r.Storage, r.Kind, r.VMID, r.Format, FormatBytes(r.Size), utcStamp(int64(r.CTime)), r.Protected, r.VerifyState)
			t.note(r.VolID)
		}
		if err := t.context(w, "BACKUPS", 2); err != nil {
			return err
		}
		return t.print(w, "backups", "FORMAT", "PROTECTED", "VERIFY")
	})
}

func WriteBackupResult(w io.Writer, format string, result BackupResult) error {
	return Write(w, format, result, func(w io.Writer) error {
		t := grid("KIND", "VMID", "NODE", "STORAGE", "REQUESTED", "EFFECTIVE", "STATUS")
		r := result
		mode := r.RequestedMode
		if mode == "" {
			mode = r.Mode
		}
		t.row(r.Kind, r.VMID, r.Node, r.Storage, mode, r.EffectiveMode, r.Status)
		if r.Task != "" {
			t.note("TASK  " + r.Task)
		}
		t.note(r.Error)
		return t.print(w, "", "STORAGE")
	})
}

func WriteRestoreResult(w io.Writer, format string, result RestoreResult) error {
	return Write(w, format, result, func(w io.Writer) error {
		t := grid("KIND", "VMID", "NODE", "STORAGE", "STATUS", "RESTORE", "POST_CONFIG")
		r := result
		t.row(r.Kind, r.VMID, r.Node, r.Storage, r.Status, r.RestoreStatus, r.PostConfigStatus)
		t.note(r.Archive)
		t.note(r.Task)
		t.note(r.Error)
		return t.print(w, "", "POST_CONFIG", "STORAGE")
	})
}

func WriteStorageRows(w io.Writer, format string, rows []StorageRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("NODE", "STORAGE", "TYPE", "STATUS", "SHARED", "USED", "AVAIL", "TOTAL", "USED%", "CONTENT")
		for _, r := range rows {
			t.row(r.Node, r.Storage, r.Type, storageStatusText(r), formatBool(r.Shared), storageBytes(r.Used, r), storageBytes(r.Avail, r), storageBytes(r.Total, r), storageUsage(r), r.Content)
		}
		if t.width() > terminalFor(w).width {
			if err := t.context(w, "STORAGE", 1); err != nil {
				return err
			}
		}
		return t.print(w, "storages", "CONTENT", "AVAIL", "SHARED")
	})
}

// WriteStorageUsageRows renders a daily-use storage usage view. Structured
// output reuses StorageRow; no separate schema is introduced.
func WriteStorageUsageRows(w io.Writer, format string, rows []StorageRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		return usageTable(w, single(rows), false)
	})
}

func WriteStorageDetail(w io.Writer, format string, row StorageRow) error {
	return Write(w, format, row, func(w io.Writer) error {
		lines := []field{
			{"Node", row.Node},
			{"Storage", row.Storage},
			{"Type", empty(row.Type)},
			{"Active", formatBool(row.Active)},
			{"Enabled", formatBool(row.Enabled)},
			{"Shared", formatBool(row.Shared)},
			{"Content", empty(row.Content)},
			{"Used", storageBytes(row.Used, row)},
			{"Avail", storageBytes(row.Avail, row)},
			{"Total", storageBytes(row.Total, row)},
			{"Used%", storageUsage(row)},
		}
		return writeFields(w, lines)
	})
}

func WriteStorageContentRows(w io.Writer, format string, rows []StorageContentRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("NODE", "STORAGE", "CONTENT", "VMID", "FORMAT", "SIZE", "USED", "CREATED (UTC)", "PROT", "ENC", "VERIFY")
		for _, r := range rows {
			t.row(r.Node, r.Storage, r.Content, formatOptionalUint(r.VMID), r.Format, FormatBytes(r.Size), formatOptionalBytes(r.Used), utcStamp(int64(r.CTime)), r.Protected, r.Encrypted, r.VerifyState)
			t.note(r.VolID)
		}
		if err := t.context(w, "CONTENT", 2); err != nil {
			return err
		}
		return t.print(w, "storage items", "USED", "FORMAT", "ENC", "PROT", "VERIFY")
	})
}

// WriteBulkPlan renders a bulk-operation selection. Structured output reuses
// GuestRow; the table view shows only the identifying columns.
func WriteBulkPlan(w io.Writer, format string, rows []GuestRow) error {
	return Write(w, format, rows, func(w io.Writer) error {
		t := grid("KIND", "VMID", "NODE", "NAME", "STATUS")
		for _, r := range rows {
			t.row(r.Kind, r.VMID, r.Node, r.Name, r.Status)
		}
		if _, err := fmt.Fprintf(w, "Selected guests: %d\n", len(rows)); err != nil {
			return err
		}
		return t.print(w, "guests", "NAME")
	})
}

func WriteBulkResults(w io.Writer, format string, results []BulkGuestResult) error {
	return Write(w, format, results, func(w io.Writer) error {
		t := grid("KIND", "VMID", "NODE", "NAME", "ACTION", "STATUS")
		counts := make(map[string]int)
		for _, r := range results {
			counts[r.Status]++
			t.row(r.Kind, r.VMID, r.Node, r.Name, r.Action, r.Status)
			t.note(r.Task)
			t.note(r.Error)
		}
		if _, err := fmt.Fprintf(w, "Guests: %d  Submitted: %d  Succeeded: %d  Failed: %d  Unknown: %d\n",
			len(results), counts["submitted"], counts["succeeded"], counts["failed"], counts["unknown"]); err != nil {
			return err
		}
		return t.print(w, "results", "NAME")
	})
}

func WriteStatusReport(w io.Writer, format string, report StatusReport) error {
	return Write(w, format, report, func(w io.Writer) error {
		return writeStatus(w, []ProfileStatus{{Report: report}}, false)
	})
}

func storageStatusText(row StorageRow) string {
	if !row.Enabled {
		return "disabled"
	}
	if !row.Active {
		return "inactive"
	}
	return "active"
}

func FormatBytes(n uint64) string {
	if n == 0 {
		return "0B"
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	value := float64(n)
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%dB", n)
	}
	return fmt.Sprintf("%.1f%s", value, units[unit])
}

func FormatUptime(seconds uint64) string {
	return formatUptime(seconds, "")
}

func formatUptime(seconds uint64, separator string) string {
	if seconds == 0 {
		return "-"
	}
	d := time.Duration(seconds) * time.Second
	days := d / (24 * time.Hour)
	d -= days * 24 * time.Hour
	hours := d / time.Hour
	d -= hours * time.Hour
	mins := d / time.Minute

	parts := make([]string, 0, 3)
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%dd", days))
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%dh", hours))
	}
	if mins > 0 || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%dm", mins))
	}
	return strings.Join(parts, separator)
}

func empty(value string) string {
	if value == "" {
		return "-"
	}
	return value
}

func formatBool(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func formatOptionalBytes(value uint64) string {
	if value == 0 {
		return "-"
	}
	return FormatBytes(value)
}

func formatOptionalUint(value uint64) string {
	if value == 0 {
		return "-"
	}
	return fmt.Sprint(value)
}

func formatUnixTime(value int64) string {
	if value <= 0 {
		return "-"
	}
	return time.Unix(value, 0).UTC().Format(time.RFC3339)
}

func WriteInspection(w io.Writer, format string, r Inspection) error {
	return Write(w, format, r, func(w io.Writer) error {
		t := grid("PROFILE", "NODE", "KIND", "VMID", "TASK", "CURRENT", "IDENTITY", "STATUS")
		t.row(r.Profile, r.Node, r.Kind, r.VMID, r.TaskStatus, r.CurrentState, r.Identity, r.Status)
		t.note(r.UPID)
		t.note(r.Reason)
		return t.print(w, "", "IDENTITY", "CURRENT")
	})
}

func WriteReceiptCheck(w io.Writer, format string, r ReceiptCheck) error {
	return Write(w, format, r, func(w io.Writer) error {
		t := grid("PROFILE", "NODE", "INVENTORY", "CONTENT", "INDEPENDENCE", "RECORDED_RESTORE", "STATUS")
		t.row(r.Profile, r.Node, r.Inventory, r.Content, r.Independence, r.RecordedRestore, r.Status)
		t.note(r.Volid)
		return t.print(w, "", "RECORDED_RESTORE", "INDEPENDENCE")
	})
}

func WriteFileResult(w io.Writer, format string, r FileResult) error {
	return Write(w, format, r, func(w io.Writer) error {
		t := grid("OPERATION", "NODE", "VMID", "BYTES", "VERIFIED", "STATUS")
		t.row(r.Operation, r.Node, r.VMID, r.Bytes, formatBool(r.Verified), r.Status)
		t.note(fmt.Sprintf("Destination  %q", r.Destination))
		if r.SHA256 != "" {
			t.note("SHA256  " + r.SHA256)
		}
		return t.print(w, "")
	})
}
