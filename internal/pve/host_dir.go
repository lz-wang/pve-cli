package pve

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

type DirOptions struct {
	Path, Mount, UUID, Mode string
	UID, GID, VMID          int
	Create, DryRun          bool
}

type pathGuard struct {
	Path, Mount, UUID string
	Inode             uint64
	MountID           int
	Exists, Create    bool
}

type dirMutation struct {
	pathGuard
	VMID, UID, GID int
	Mode           string
	Identity       identityData
	Before         []int
}

func (h Host) guard(ctx context.Context, p, mount, uuid string, create bool) (pathGuard, output.Filesystem, error) {
	var a pathGuard
	var ok bool
	if !safeData(p) || !safeData(mount) || !strings.HasPrefix(p, mount+"/") {
		return a, output.Filesystem{}, fmt.Errorf("%w: use a subdirectory of an expected data mount under /mnt, /media or /srv", ErrInvalid)
	}
	f, e := h.Stat(ctx, p)
	if e != nil {
		return a, f, e
	}
	if f.IsRootFilesystem || f.ReadOnly || f.Mountpoint != mount || f.Kind != "directory" || f.MountID <= 0 || uuid != "" && uuid != f.UUID {
		return a, f, fmt.Errorf("%w: expected writable data mount %s, found %s", ErrConflict, mount, f.Mountpoint)
	}
	if !f.Exists && (!create || f.ResolvedParent != path.Dir(p)) {
		return a, f, fmt.Errorf("%w: directory or parent missing", ErrNotFound)
	}
	a = pathGuard{p, mount, f.UUID, f.Inode, f.MountID, f.Exists, create}
	e = h.call(ctx, "preflight", a, &ok, false)
	if e == nil && !ok {
		e = ErrUnavailable
	}
	return a, f, e
}

type ConfirmChange func(output.ChangePlan) error

func (p Host) apply(ctx context.Context, plan *output.ChangePlan, op string, args any, confirm ConfirmChange, verify func() bool) error {
	if plan.DryRun {
		plan.Status = "preview"
		return nil
	}
	if !plan.Applicable {
		return ErrConflict
	}
	if !plan.Changed {
		plan.Status = "unchanged"
		return nil
	}
	if confirm == nil {
		return ErrInvalid
	}
	if err := confirm(*plan); err != nil {
		return err
	}
	var ok bool
	err := p.call(ctx, op, args, &ok, true)
	if err != nil {
		if errors.Is(err, ErrUncertain) {
			plan.Status = "unknown"
		}
		return err
	}
	if !ok || !verify() {
		plan.Status = "unknown"
		return fmt.Errorf("%w: read back %s before another change", ErrUncertain, plan.Operation)
	}
	plan.Status = "succeeded"
	return nil
}

var dirMode = regexp.MustCompile(`^0?[0-7]{3}$`)

func (h Host) Directory(ctx context.Context, o DirOptions, confirm ConfirmChange) (output.ChangePlan, error) {
	plan := output.ChangePlan{Node: h.Node, VMID: o.VMID, Operation: "node.dir.set", Path: o.Path, Transport: "ssh", Status: "failed", Activation: "immediate", DryRun: o.DryRun, Changes: []output.Change{}}
	if o.Create {
		plan.Operation = "node.dir.create"
	}
	if !dirMode.MatchString(o.Mode) || o.UID < 0 || o.GID < 0 || o.UID >= 4294967295 || o.GID >= 4294967295 {
		return plan, fmt.Errorf("%w: specify UID, GID and octal mode", ErrInvalid)
	}
	mode, _ := strconv.ParseUint(o.Mode, 8, 16)
	a, f, e := h.guard(ctx, o.Path, o.Mount, o.UUID, o.Create)
	if e != nil {
		return plan, e
	}
	m := dirMutation{pathGuard: a, VMID: o.VMID, UID: o.UID, GID: o.GID, Mode: fmt.Sprintf("%04o", mode)}
	if o.VMID != 0 {
		m.UID, m.GID, m.Identity, e = h.owner(ctx, o.VMID, o.UID, o.GID)
		if e != nil {
			return plan, e
		}
	}
	before, _ := strconv.ParseUint(f.Mode, 8, 16)
	m.Before = []int{f.UID, f.GID, int(before)}
	for _, change := range []output.Change{{Key: "uid", Before: f.UID, After: m.UID}, {Key: "gid", Before: f.GID, After: m.GID}, {Key: "mode", Before: f.Mode, After: m.Mode}} {
		if !f.Exists {
			change.Before = nil
		}
		if change.Before != change.After {
			plan.Changes = append(plan.Changes, change)
		}
	}
	plan.Changed = len(plan.Changes) > 0
	if f.Exists && o.Create && plan.Changed {
		return plan, fmt.Errorf("%w: existing attributes differ. Use node dir set", ErrConflict)
	}
	plan.Applicable = true
	e = h.apply(ctx, &plan, "directory", m, confirm, func() bool {
		v, err := h.Stat(ctx, o.Path)
		return err == nil && v.Exists && v.Kind == "directory" && v.MountID == f.MountID && v.UID == m.UID && v.GID == m.GID && v.Mode == m.Mode && (!f.Exists || v.Inode == f.Inode)
	})
	return plan, e
}
