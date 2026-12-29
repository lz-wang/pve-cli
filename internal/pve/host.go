package pve

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

type DiskReader interface {
	HostDisks(context.Context, string, bool) ([]output.HostDisk, error)
	HostSMART(context.Context, string, string) (output.HostSMART, error)
}

// PVE 9 returns mixed numeric and string values for rpm, mounted and
// wearout. Decode only stable fields through the configured SDK client.
func (b *ProxmoxBackend) HostDisks(ctx context.Context, node string, parts bool) ([]output.HostDisk, error) {
	endpoint := "/nodes/" + url.PathEscape(node) + "/disks/list"
	if parts {
		endpoint += "?include-partitions=1"
	}
	rows := []output.HostDisk{}
	if err := b.client.Get(ctx, endpoint, &rows); err != nil {
		return nil, ClassifyError(err)
	}
	for i := range rows {
		rows[i].Node = node
	}
	return rows, nil
}

var diskPath = regexp.MustCompile(`^/dev/[a-zA-Z0-9_-]+$`)

func (b *ProxmoxBackend) HostSMART(ctx context.Context, node, device string) (output.HostSMART, error) {
	r := output.HostSMART{Node: node, Device: device}
	if !diskPath.MatchString(device) {
		return r, fmt.Errorf("%w: expected /dev/DEVICE", ErrInvalid)
	}
	n, e := b.client.Node(ctx, node)
	if e != nil {
		return r, ClassifyError(e)
	}
	smart, e := n.DiskSMART(ctx, device, false)
	if e != nil {
		return r, ClassifyError(e)
	}
	if smart == nil {
		return r, ErrUnavailable
	}
	r.Health, r.Type, r.Text, r.Attributes = smart.Health, smart.Type, smart.Text, smart.Attributes
	return r, nil
}

//go:embed host.py
var hostProgram string

type Host struct {
	Runner        CommandRunner
	Node, Binding string
}

func (h Host) call(ctx context.Context, op string, args any, result any, write bool) error {
	if h.Runner == nil || h.Binding == "" || h.Binding != h.Node {
		return fmt.Errorf("%w: SSH profile must bind to node %s", ErrInvalid, h.Node)
	}
	payload, err := json.Marshal(args)
	if err != nil {
		return err
	}
	status, err := h.Runner.Run(ctx, strings.NewReader(hostProgram), nil, nil, "python3", "-I", "-B", "-", h.Node, op, string(payload))
	unknown := ErrUnavailable
	if write {
		unknown = ErrUncertain
	}
	if err != nil || status.StdoutTruncated {
		return fmt.Errorf("%w: SSH %s failed or returned incomplete output", unknown, op)
	}
	if status.ExitCode != 0 {
		switch status.ExitCode {
		case 40:
			return fmt.Errorf("%w: SSH node identity mismatch", ErrConflict)
		case 41:
			return fmt.Errorf("%w: unsafe path, missing parent or symbolic link", ErrInvalid)
		case 42:
			return fmt.Errorf("%w: expected a writable, separate data mount with matching identity", ErrConflict)
		case 43:
			return fmt.Errorf("%w: directory, container or mount configuration changed", ErrConflict)
		case 44:
			return fmt.Errorf("%w: root SSH access required", ErrPermissionDenied)
		case 45:
			return fmt.Errorf("%w: cannot establish container identity mapping", ErrUnavailable)
		}
		return fmt.Errorf("%w: SSH %s failed (exit %d). Check doctor --ssh and verify state before another write", unknown, op, status.ExitCode)
	}
	if json.Unmarshal([]byte(status.Stdout), result) != nil {
		return fmt.Errorf("%w: invalid SSH %s result", unknown, op)
	}
	return nil
}

func (h Host) Filesystems(ctx context.Context) ([]output.Filesystem, error) {
	var rows []output.Filesystem
	err := h.call(ctx, "list", nil, &rows, false)
	return rows, err
}

var dataPath = regexp.MustCompile(`^/(mnt|media|srv)/[a-zA-Z0-9_./+-]+$`)

func cleanAbsolute(p string) bool {
	return path.IsAbs(p) && path.Clean(p) == p && !strings.ContainsAny(p, "\x00\r\n,")
}

func safeData(p string) bool { return cleanAbsolute(p) && dataPath.MatchString(p) }

func (h Host) Stat(ctx context.Context, p string) (output.Filesystem, error) {
	var r output.Filesystem
	if !cleanAbsolute(p) {
		return r, fmt.Errorf("%w: use a clean absolute path", ErrInvalid)
	}
	err := h.call(ctx, "stat", map[string]string{"path": p}, &r, false)
	return r, err
}
