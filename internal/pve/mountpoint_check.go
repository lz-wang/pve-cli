package pve

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

type MountExpect struct {
	Mount, UUID     string
	UID, GID        int
	Running, Onboot bool
}

func (h Host) CheckMounts(ctx context.Context, mounts []output.Mountpoint, o MountExpect) ([]output.MountCheck, error) {
	checks := []output.MountCheck{}
	var result error
	for _, m := range mounts {
		add := func(k, status, detail string) {
			checks = append(checks, output.MountCheck{VMID: m.VMID, Slot: m.Slot, Check: k, Status: status, Detail: detail})
			if status == "FAIL" {
				result = ErrTaskFailed
			} else if status == "UNKNOWN" && result == nil {
				result = ErrUncertain
			}
		}
		test := func(key string, pass bool, detail string) {
			if pass {
				add(key, "PASS", detail)
			} else {
				add(key, "FAIL", detail)
			}
		}
		if m.Backup == "excluded" {
			add("BACKUP", "WARN", "vzdump excludes this mount")
		} else if m.Backup == "included" {
			add("BACKUP", "PASS", "configured for backup")
		} else {
			add("BACKUP", "UNKNOWN", "unrecognized mount")
		}
		if m.Type != "bind" {
			add("SOURCE", "SKIP", m.Type)
			continue
		}
		if o.Onboot {
			add("ONBOOT", "WARN", "verify host mount ordering before autostart")
		}
		f, e := h.Stat(ctx, m.Source)
		if e != nil {
			if errors.Is(e, ErrInvalid) || errors.Is(e, ErrConflict) {
				add("SOURCE", "FAIL", e.Error())
			} else {
				add("SOURCE", "UNKNOWN", e.Error())
			}
			continue
		}
		test("SOURCE", f.Exists && f.Kind == "directory", m.Source)
		test("FILESYSTEM", !f.IsRootFilesystem, f.Source+" at "+f.Mountpoint)
		if o.Mount != "" {
			test("EXPECTED_MOUNT", f.Mountpoint == o.Mount, f.Mountpoint)
		}
		if o.UUID != "" {
			test("UUID", f.UUID == o.UUID, f.UUID)
		}
		test("WRITABLE", m.ReadOnly || !f.ReadOnly, fmt.Sprintf("host ro=%t, bind ro=%t", f.ReadOnly, m.ReadOnly))
		if !f.Exists || f.Kind != "directory" {
			continue
		}
		if o.UID >= 0 {
			if _, ok := m.Options["idmap"]; ok {
				add("OWNER", "UNKNOWN", "mount-specific ID mapping")
			} else {
				uid, gid, _, e := h.owner(ctx, m.VMID, o.UID, o.GID)
				if e != nil {
					add("OWNER", "UNKNOWN", e.Error())
				} else {
					test("OWNER", f.UID == uid && f.GID == gid, fmt.Sprintf("%d:%d expected %d:%d", f.UID, f.GID, uid, gid))
					mode, err := strconv.ParseUint(f.Mode, 8, 16)
					need := uint64(0700)
					if m.ReadOnly {
						need = 0500
					}
					test("OWNER_MODE", err == nil && mode&need == need, f.Mode+" (static permission bits only)")
				}
			}
		} else {
			add("OWNER", "SKIP", fmt.Sprintf("%d:%d %s. Specify container IDs to compare", f.UID, f.GID, f.Mode))
		}
		if !o.Running {
			add("RUNTIME", "SKIP", "container is not running")
			continue
		}
		var live bool
		if err := h.call(ctx, "runtime", []any{m.VMID, m.Target, m.Source, m.ReadOnly}, &live, false); err != nil {
			add("RUNTIME", "UNKNOWN", "cannot verify current mount")
		} else {
			test("RUNTIME", live, strings.Join([]string{m.Source, m.Target}, " -> "))
		}
	}
	return checks, result
}
