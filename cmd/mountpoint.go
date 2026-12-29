package cmd

import (
	"context"
	"fmt"
	"slices"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
	"github.com/urfave/cli/v3"
)

func mountpointCommand(deps Dependencies) *cli.Command {
	group := &cli.Command{Name: "mountpoint", Usage: "Inspect LXC mounts and manage directory bindings"}
	for _, verb := range []string{"ls", "get", "check", "add", "set", "remove"} {
		sub := &cli.Command{Name: verb, Usage: "Inspect LXC mounts via API", ArgsUsage: "VMID", Flags: hostFlags()}
		switch verb {
		case "ls":
		case "get":
			sub.ArgsUsage += " SLOT"
		case "check":
			sub.ArgsUsage += " [SLOT]"
			sub.Usage = "Check backup coverage and verify host paths and active bindings over SSH"
			sub.Flags = append(sub.Flags, expectedMountFlags()...)
			sub.Flags = append(sub.Flags, containerIDs()...)
		default:
			sub.Usage = verb + " a directory binding on a stopped container via SSH"
			sub.Flags = append(sub.Flags, hostWriteFlags()...)
			sub.Flags = append(sub.Flags, &cli.StringFlag{Name: "transport", Required: true, Usage: "specify ssh for bind changes"})
			if verb != "add" {
				sub.ArgsUsage += " SLOT"
			} else {
				sub.Flags = append(sub.Flags, &cli.StringFlag{Name: "slot", Usage: "mpN (default: first free slot)"})
			}
			if verb != "remove" {
				sub.Flags = append(sub.Flags, expectedMountFlags()...)
				sub.Flags = append(sub.Flags, &cli.StringFlag{Name: "source", Required: verb == "add", Usage: "host directory"}, &cli.StringFlag{Name: "target", Required: verb == "add", Usage: "absolute container path"}, &cli.BoolFlag{Name: "read-only", Usage: "mount read-only"}, &cli.BoolFlag{Name: "backup", Usage: "only false is valid for a bind mount"})
			}
		}
		sub.Action = func(ctx context.Context, c *cli.Command) error { return runMountpoint(ctx, c, deps, verb) }
		group.Commands = append(group.Commands, sub)
	}
	return group
}

func runMountpoint(ctx context.Context, c *cli.Command, deps Dependencies, verb string) error {
	argc := 1
	if verb == "get" || verb == "set" || verb == "remove" || verb == "check" && c.NArg() > 1 {
		argc = 2
	}
	if err := requireNoExtraArgs(c, argc); err != nil {
		return err
	}
	slot := c.Args().Get(1)
	if argc == 2 && slot == "" {
		return pve.ErrInvalid
	}
	if verb == "add" {
		slot = c.String("slot")
	}
	if verb == "add" || verb == "set" || verb == "remove" {
		if c.String("transport") != "ssh" {
			return fmt.Errorf("%w: specify --transport ssh", pve.ErrInvalid)
		}
		if c.Bool("backup") {
			return fmt.Errorf("%w: vzdump excludes bind mounts", pve.ErrInvalid)
		}
	}
	rt, e := buildRuntime(c, deps)
	if e != nil {
		return e
	}
	id, e := resolveGuestID(ctx, c, "lxc", deps, c.Args().First())
	if e != nil {
		return e
	}
	svc := guestService("lxc", rt)
	row, e := svc.Get(ctx, id, c.String("node"))
	if e != nil {
		return e
	}
	cfg, e := svc.NativeConfig(ctx, id, row.Node)
	if e != nil {
		return e
	}
	h := pve.Host{Node: row.Node, Runner: rt.sshRunner, Binding: rt.sshNode}
	if verb == "ls" || verb == "get" || verb == "check" {
		ms := pve.Mountpoints(id, cfg)
		if slot != "" {
			ms = slices.DeleteFunc(ms, func(m output.Mountpoint) bool { return m.Slot != slot })
			if len(ms) == 0 {
				return pve.ErrNotFound
			}
		}
		var rows [][]any
		if verb == "check" {
			uid, gid := c.Int("container-uid"), c.Int("container-gid")
			if c.IsSet("container-uid") != c.IsSet("container-gid") || c.IsSet("container-uid") && (uid < 0 || gid < 0) {
				return fmt.Errorf("%w: provide both container IDs", pve.ErrInvalid)
			}
			checks, err := h.CheckMounts(ctx, ms, pve.MountExpect{Mount: c.String("expect-mount"), UUID: c.String("expect-uuid"), UID: uid, GID: gid, Running: row.Status == "running", Onboot: fmt.Sprint(cfg["onboot"]) == "1"})
			for _, x := range checks {
				rows = append(rows, []any{x.Slot, x.Check, x.Status, x.Detail})
			}
			if e := output.WriteRows(rt.stdout, rt.format, checks, "SLOT CHECK STATUS DETAIL", rows); e != nil {
				return e
			}
			return err
		}
		for _, m := range ms {
			rows = append(rows, []any{m.Slot, m.Type, m.Source, m.Target, m.ReadOnly, m.Backup})
		}
		var data any = ms
		if verb == "get" {
			data = ms[0]
		}
		return output.WriteRows(rt.stdout, rt.format, data, "SLOT TYPE SOURCE TARGET RO BACKUP", rows)
	}
	if rt.sshRunner == nil {
		return missingSSH(rt.profileName)
	}
	o := pve.BindOptions{Action: verb, Slot: slot, Source: c.String("source"), Target: c.String("target"), Mount: c.String("expect-mount"), UUID: c.String("expect-uuid"), DryRun: c.Bool("dry-run")}
	if c.IsSet("read-only") {
		v := c.Bool("read-only")
		o.ReadOnly = &v
	}
	p, e := h.Bind(ctx, svc, id, row.Status, cfg, o, changeConfirmation(c, rt, deps))
	return writePlan(rt, p, e)
}
