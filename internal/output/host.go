package output

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

type HostDisk struct {
	Node   string `json:"node" yaml:"node"`
	Device string `json:"devpath" yaml:"devpath"`
	Parent string `json:"parent" yaml:"parent"`
	Type   string `json:"type" yaml:"type"`
	Size   uint64 `json:"size" yaml:"size"`
	Model  string `json:"model" yaml:"model"`
	Health string `json:"health" yaml:"health"`
	Used   string `json:"used" yaml:"used"`
}

type HostSMART struct {
	Node       string           `json:"node" yaml:"node"`
	Device     string           `json:"device" yaml:"device"`
	Health     string           `json:"health" yaml:"health"`
	Type       string           `json:"type" yaml:"type"`
	Attributes []map[string]any `json:"attributes" yaml:"attributes"`
	Text       string           `json:"text" yaml:"text"`
}

type Filesystem struct {
	Inode            uint64 `json:"inode" yaml:"inode"`
	MountID          int    `json:"mount_id" yaml:"mount_id"`
	Node             string `json:"node" yaml:"node"`
	Path             string `json:"path" yaml:"path"`
	Exists           bool   `json:"exists" yaml:"exists"`
	ResolvedParent   string `json:"resolved_parent" yaml:"resolved_parent"`
	Source           string `json:"source" yaml:"source"`
	Mountpoint       string `json:"mountpoint" yaml:"mountpoint"`
	Fstype           string `json:"fstype" yaml:"fstype"`
	UUID             string `json:"uuid" yaml:"uuid"`
	Size             uint64 `json:"size" yaml:"size"`
	Available        uint64 `json:"available" yaml:"available"`
	Used             uint64 `json:"used" yaml:"used"`
	ReadOnly         bool   `json:"read_only" yaml:"read_only"`
	IsRootFilesystem bool   `json:"is_root_filesystem" yaml:"is_root_filesystem"`
	UID              int    `json:"uid" yaml:"uid"`
	GID              int    `json:"gid" yaml:"gid"`
	Mode             string `json:"mode" yaml:"mode"`
	Kind             string `json:"kind" yaml:"kind"`
}

func WriteRows(w io.Writer, format string, data any, header string, rows [][]any) error {
	return Write(w, format, data, func(w io.Writer) error {
		tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, strings.ReplaceAll(header, " ", "\t"))
		for _, row := range rows {
			for i, v := range row {
				if i != 0 {
					fmt.Fprint(tw, "\t")
				}
				s := fmt.Sprint(v)
				if s == "" {
					s = "-"
				}
				fmt.Fprint(tw, strings.Map(func(r rune) rune {
					if r < 32 || r == 127 {
						return ' '
					}
					return r
				}, s))
			}
			fmt.Fprintln(tw)
		}
		return tw.Flush()
	})
}

type MapRange struct {
	Kind      string `json:"kind" yaml:"kind"`
	Container int    `json:"container" yaml:"container"`
	Host      int    `json:"host" yaml:"host"`
	Count     int    `json:"count" yaml:"count"`
}

type IDMapping struct {
	VMID          int        `json:"vmid" yaml:"vmid"`
	Unprivileged  bool       `json:"unprivileged" yaml:"unprivileged"`
	Source        string     `json:"source" yaml:"source"`
	Ranges        []MapRange `json:"ranges" yaml:"ranges"`
	Runtime       string     `json:"runtime" yaml:"runtime"`
	RuntimeRanges []MapRange `json:"runtime_ranges" yaml:"runtime_ranges"`
	UID           *MappedID  `json:"uid" yaml:"uid"`
	GID           *MappedID  `json:"gid" yaml:"gid"`
}

type MappedID struct {
	Container int  `json:"container" yaml:"container"`
	Host      *int `json:"host" yaml:"host"`
	Mapped    bool `json:"mapped" yaml:"mapped"`
}

type Mountpoint struct {
	VMID     int               `json:"vmid" yaml:"vmid"`
	Slot     string            `json:"slot" yaml:"slot"`
	Type     string            `json:"type" yaml:"type"`
	Source   string            `json:"source" yaml:"source"`
	Target   string            `json:"target" yaml:"target"`
	ReadOnly bool              `json:"read_only" yaml:"read_only"`
	Backup   string            `json:"backup" yaml:"backup"`
	Options  map[string]string `json:"options" yaml:"options"`
}

type MountCheck struct {
	VMID   int    `json:"vmid" yaml:"vmid"`
	Slot   string `json:"slot" yaml:"slot"`
	Check  string `json:"check" yaml:"check"`
	Status string `json:"status" yaml:"status"`
	Detail string `json:"detail" yaml:"detail"`
}
