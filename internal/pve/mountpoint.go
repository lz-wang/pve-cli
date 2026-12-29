package pve

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

func parseMount(id int, k string, v any) output.Mountpoint {
	m := output.Mountpoint{VMID: id, Slot: k, Type: "unknown", Backup: "unknown", Options: map[string]string{}}
	s, ok := v.(string)
	if !ok {
		return m
	}
	for i, p := range strings.Split(s, ",") {
		key, val, has := strings.Cut(p, "=")
		if i == 0 && !has {
			key, val, has = "volume", p, true
		}
		if !has || key == "" || val == "" {
			return m
		}
		if _, dup := m.Options[key]; dup {
			return m
		}
		m.Options[key] = val
	}
	m.Source = m.Options["volume"]
	m.Target = m.Options["mp"]
	m.ReadOnly = m.Options["ro"] == "1"
	if !cleanAbsolute(m.Target) || m.Source == "" {
		return m
	}
	switch {
	case strings.HasPrefix(m.Source, "/dev/"):
		m.Type = "device"
		m.Backup = "excluded"
	case strings.HasPrefix(m.Source, "/"):
		m.Type = "bind"
		m.Backup = "excluded"
	case strings.Contains(m.Source, ":"):
		m.Type = "volume"
		m.Backup = "excluded"
		if m.Options["backup"] == "1" {
			m.Backup = "included"
		}
	}
	return m
}

func Mountpoints(id int, cfg map[string]any) []output.Mountpoint {
	rows := []output.Mountpoint{}
	for k, v := range cfg {
		if mpKey.MatchString(k) {
			rows = append(rows, parseMount(id, k, v))
		}
	}
	slices.SortFunc(rows, func(a, b output.Mountpoint) int {
		x, _ := strconv.Atoi(a.Slot[2:])
		y, _ := strconv.Atoi(b.Slot[2:])
		return x - y
	})
	return rows
}

func freeSlot(cfg map[string]any) string {
	for i := 0; i < 256; i++ {
		k := "mp" + strconv.Itoa(i)
		if _, used := cfg[k]; !used {
			return k
		}
	}
	return ""
}

type BindOptions struct {
	Action, Slot, Source, Target, Mount, UUID string
	ReadOnly                                  *bool
	DryRun                                    bool
}

var targetPath = regexp.MustCompile(`^/[a-zA-Z0-9_./+-]+$`)
var digestPattern = regexp.MustCompile(`^[a-fA-F0-9]{40}$`)

func property(opts map[string]string) string {
	parts := []string{opts["volume"], "mp=" + opts["mp"]}
	for _, k := range slices.Sorted(maps.Keys(opts)) {
		if k != "volume" && k != "mp" {
			parts = append(parts, k+"="+opts[k])
		}
	}
	return strings.Join(parts, ",")
}

func bindValue(id int, cfg map[string]any, o BindOptions) (string, error) {
	if !mpKey.MatchString(o.Slot) {
		return "", fmt.Errorf("%w: invalid or unavailable mount slot", ErrInvalid)
	}
	n, e := strconv.Atoi(o.Slot[2:])
	if e != nil || n >= 256 {
		return "", ErrInvalid
	}
	prev, used := cfg[o.Slot]
	opts := map[string]string{"backup": "0"}
	switch o.Action {
	case "add":
		if used {
			return "", fmt.Errorf("%w: slot occupied", ErrConflict)
		}
	case "set", "remove":
		if !used {
			return "", ErrNotFound
		}
		old := parseMount(id, o.Slot, prev)
		if old.Type != "bind" {
			return "", fmt.Errorf("%w: only bind mounts are supported", ErrInvalid)
		}
		if o.Action == "remove" {
			return "", nil
		}
		opts = old.Options
		if _, ok := opts["idmap"]; ok {
			return "", fmt.Errorf("%w: mount-specific mapping", ErrConflict)
		}
		if o.Source == "" && o.Target == "" && o.ReadOnly == nil {
			return "", fmt.Errorf("%w: specify a change", ErrInvalid)
		}
	default:
		return "", ErrInvalid
	}
	if o.Source != "" {
		opts["volume"] = o.Source
	}
	if o.Target != "" {
		opts["mp"] = o.Target
	}
	if o.ReadOnly != nil {
		opts["ro"] = "0"
		if *o.ReadOnly {
			opts["ro"] = "1"
		}
	}
	target := opts["mp"]
	if !safeData(opts["volume"]) || !targetPath.MatchString(target) || !cleanAbsolute(target) || target == "/" {
		return "", fmt.Errorf("%w: unsafe bind source or target", ErrInvalid)
	}
	for _, m := range Mountpoints(id, cfg) {
		if m.Slot != o.Slot && (m.Target == target || m.Type == "unknown") {
			return "", fmt.Errorf("%w: conflicting or unknown target in %s", ErrConflict, m.Slot)
		}
	}
	return property(opts), nil
}

type bindMutation struct {
	pathGuard
	VMID                int
	Slot, Value, Digest string
}

func (h Host) Bind(ctx context.Context, svc *GuestService, id int, status string, cfg map[string]any, o BindOptions, confirm ConfirmChange) (output.ChangePlan, error) {
	p := output.ChangePlan{Operation: "lxc.mountpoint." + o.Action, VMID: id, Node: h.Node, Transport: "ssh", DryRun: o.DryRun, Activation: "next_start", Status: "failed", Changes: []output.Change{}, Warnings: []string{"vzdump excludes bind mount data."}}
	if o.Slot == "" && o.Action == "add" {
		o.Slot = freeSlot(cfg)
		if o.Slot == "" {
			return p, fmt.Errorf("%w: no free slot", ErrConflict)
		}
	}
	v, e := bindValue(id, cfg, o)
	if e != nil {
		return p, e
	}
	digest, _ := cfg["digest"].(string)
	if !digestPattern.MatchString(digest) {
		return p, fmt.Errorf("%w: missing configuration digest", ErrConflict)
	}
	a := bindMutation{VMID: id, Slot: o.Slot, Value: v, Digest: digest}
	var after any
	before := cfg[o.Slot]
	if v != "" {
		m := parseMount(id, o.Slot, v)
		a.pathGuard, _, e = h.guard(ctx, m.Source, o.Mount, o.UUID, false)
		if e != nil {
			return p, e
		}
		after = v
		if before != nil && maps.Equal(parseMount(id, o.Slot, before).Options, m.Options) {
			after = before
		}
	}
	if before != after {
		p.Changes = append(p.Changes, output.Change{Key: o.Slot, Before: before, After: after})
		p.Changed = true
	}
	p.Applicable = status == "stopped" && cfg["lock"] == nil
	if !p.Applicable {
		p.Warnings = append(p.Warnings, "Stop the container and clear pending locks before applying changes.")
	}
	if fmt.Sprint(cfg["onboot"]) == "1" {
		p.Warnings = append(p.Warnings, "Check boot-time mount ordering before autostart.")
	}
	e = h.apply(ctx, &p, "bind", a, confirm, func() bool {
		fresh, err := svc.NativeConfig(ctx, id, h.Node)
		if err != nil {
			return false
		}
		got, exists := fresh[o.Slot]
		if v == "" {
			return !exists
		}
		return exists && maps.Equal(parseMount(id, o.Slot, got).Options, parseMount(id, o.Slot, v).Options)
	})
	return p, e
}
