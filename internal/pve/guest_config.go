package pve

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

// NativeConfigBackend retrieves native dynamic configuration fields.
type NativeConfigBackend interface {
	GuestConfig(context.Context, string, string, int) (map[string]any, error)
}

func guestPath(kind, node string, id int) string {
	apiKind := "qemu"
	if kind == "lxc" {
		apiKind = "lxc"
	}
	return fmt.Sprintf("/nodes/%s/%s/%d", url.PathEscape(node), apiKind, id)
}

func (b *ProxmoxBackend) GuestConfig(ctx context.Context, kind, node string, id int) (map[string]any, error) {
	var cfg map[string]any
	err := b.client.Get(ctx, guestPath(kind, node, id)+"/config", &cfg)
	return cfg, ClassifyError(err)
}

// NativeConfig returns a redacted copy, preserving noncredential native keys.
func (s *GuestService) NativeConfig(ctx context.Context, id int, node string) (map[string]any, error) {
	guest, err := s.resolve(ctx, id, node)
	if err != nil {
		return nil, err
	}
	backend, ok := s.backend.(NativeConfigBackend)
	if !ok {
		return nil, fmt.Errorf("%w: native config unavailable", ErrUnavailable)
	}
	cfg, err := backend.GuestConfig(ctx, s.kind, guest.Row().Node, id)
	if err != nil {
		return nil, err
	}
	result := make(map[string]any, len(cfg))
	for k, v := range cfg {
		if sensitiveConfigKey(k) {
			v = "[REDACTED]"
		}
		result[k] = v
	}
	return result, nil
}

func sensitiveConfigKey(k string) bool {
	k = strings.ToLower(k)
	return strings.Contains(k, "password") || strings.Contains(k, "secret") || strings.Contains(k, "token") || strings.Contains(k, "privatekey")
}

var mpKey = regexp.MustCompile(`^mp(0|[1-9][0-9]*)$`)

const bindHint = "Proxmox requires root@pam for host mounts. For a directory, use lxc mountpoint add or set with --transport ssh and authorized root access. No SSH command ran."

func hostMountRequested(values map[string]string) bool {
	for k, v := range values {
		if (mpKey.MatchString(k) || k == "rootfs") && strings.HasPrefix(strings.TrimPrefix(v, "volume="), "/") {
			return true
		}
	}
	return false
}

func (s *GuestService) PreviewConfig(ctx context.Context, id int, node string, values map[string]string) (output.ChangePlan, error) {
	p := output.ChangePlan{Operation: s.kind + ".config.set", VMID: id, Transport: "api", DryRun: true, Status: "preview", Applicable: true, Activation: "unknown", Changes: []output.Change{}}
	row, err := s.Get(ctx, id, node)
	if err != nil {
		return p, err
	}
	p.Node = row.Node
	cfg, err := s.NativeConfig(ctx, id, row.Node)
	if err != nil {
		return p, err
	}
	for _, k := range slices.Sorted(maps.Keys(values)) {
		var before, after any = cfg[k], values[k]
		if sensitiveConfigKey(k) || strings.Contains(strings.ToLower(k), "keydata") || k == "args" || k == "lxc.environment" || k == "sshkeys" || k == "ssh-public-keys" {
			before, after = redactedPlaceholder, redactedPlaceholder
		} else if before != nil && fmt.Sprint(before) == values[k] {
			continue
		}
		p.Changes = append(p.Changes, output.Change{Key: k, Before: before, After: after})
	}
	p.Changed = len(p.Changes) > 0
	if s.kind == "lxc" && hostMountRequested(values) {
		p.Applicable = false
		p.Warnings = []string{bindHint}
	}
	return p, nil
}
