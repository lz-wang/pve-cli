package cmd

import (
	"context"
	"fmt"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
	"github.com/urfave/cli/v3"
)

func expectedMountFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "expect-mount", Usage: "required filesystem mount point for writes"},
		&cli.StringFlag{Name: "expect-uuid", Usage: "expected filesystem UUID"},
	}
}

func hostWriteFlags() []cli.Flag {
	return []cli.Flag{
		&cli.BoolFlag{Name: "dry-run", Usage: "preview only"},
		&cli.BoolFlag{Name: "yes", Usage: "skip local confirmation"},
	}
}

func containerIDs() []cli.Flag {
	return []cli.Flag{
		&cli.IntFlag{Name: "container-uid", Value: -1, Usage: "UID inside the container"},
		&cli.IntFlag{Name: "container-gid", Value: -1, Usage: "GID inside the container"},
	}
}

func changeConfirmation(c *cli.Command, rt *runtime, deps Dependencies) pve.ConfirmChange {
	return func(p output.ChangePlan) error {
		if c.Bool("yes") {
			return nil
		}
		p.Status = "pending"
		if err := p.Write(rt.stderr, "table"); err != nil {
			return err
		}
		return confirmExact(deps.withDefaults().Stdin, rt.stderr, "Apply these changes on "+p.Node, p.Node)
	}
}

func writePlan(rt *runtime, p output.ChangePlan, e error) error {
	if err := p.Write(rt.stdout, rt.format); err != nil {
		return err
	}
	return e
}

func nodeDirCommand(deps Dependencies) *cli.Command {
	group := &cli.Command{Name: "dir", Usage: "Manage data directories via SSH"}
	for _, verb := range []string{"stat", "create", "set"} {
		sub := &cli.Command{Name: verb, Usage: "Inspect a path over SSH", ArgsUsage: "PATH", Flags: hostFlags()}
		if verb != "stat" {
			sub.Usage = verb + " directory attributes over SSH without recursion"
			sub.Flags = append(sub.Flags, expectedMountFlags()...)
			sub.Flags = append(sub.Flags, hostWriteFlags()...)
			sub.Flags = append(sub.Flags, containerIDs()...)
			sub.Flags = append(sub.Flags, &cli.StringFlag{Name: "mode", Required: true, Usage: "octal permissions"}, &cli.IntFlag{Name: "uid", Value: -1, Usage: "host UID"}, &cli.IntFlag{Name: "gid", Value: -1, Usage: "host GID"}, &cli.StringFlag{Name: "lxc", Usage: "map IDs for this container"})
		}
		sub.Action = func(ctx context.Context, c *cli.Command) error {
			if e := requireNoExtraArgs(c, 1); e != nil {
				return e
			}
			rt, e := buildRuntime(c, deps)
			if e != nil {
				return e
			}
			if rt.sshRunner == nil {
				return missingSSH(rt.profileName)
			}
			node := c.String("node")
			id := 0
			if verb != "stat" && c.IsSet("lxc") {
				id, e = resolveGuestID(ctx, c, "lxc", deps, c.String("lxc"))
				if e != nil {
					return e
				}
				row, e := guestService("lxc", rt).Get(ctx, id, node)
				if e != nil {
					return e
				}
				node = row.Node
			}
			h, e := hostForNode(ctx, rt, node)
			if e != nil {
				return e
			}
			if verb == "stat" {
				return showPath(ctx, rt, h, c.Args().First())
			}
			uid, gid := c.Int("uid"), c.Int("gid")
			if id != 0 {
				if c.IsSet("uid") || c.IsSet("gid") {
					return fmt.Errorf("%w: use only container IDs with --lxc", pve.ErrInvalid)
				}
				uid, gid = c.Int("container-uid"), c.Int("container-gid")
			} else if c.IsSet("container-uid") || c.IsSet("container-gid") {
				return fmt.Errorf("%w: container IDs require --lxc", pve.ErrInvalid)
			}
			p, e := h.Directory(ctx, pve.DirOptions{Path: c.Args().First(), Mount: c.String("expect-mount"), UUID: c.String("expect-uuid"), Create: verb == "create", DryRun: c.Bool("dry-run"), VMID: id, UID: uid, GID: gid, Mode: c.String("mode")}, changeConfirmation(c, rt, deps))
			return writePlan(rt, p, e)
		}
		group.Commands = append(group.Commands, sub)
	}
	return group
}

func idmapCommand(deps Dependencies) *cli.Command {
	return &cli.Command{Name: "idmap", Usage: "Inspect configured and live container ID mappings over SSH", ArgsUsage: "VMID", Flags: hostFlags(&cli.IntFlag{Name: "uid", Value: -1}, &cli.IntFlag{Name: "gid", Value: -1}), Action: func(ctx context.Context, c *cli.Command) error {
		if e := requireNoExtraArgs(c, 1); e != nil {
			return e
		}
		for _, k := range []string{"uid", "gid"} {
			if c.IsSet(k) && (c.Int(k) < 0 || c.Int(k) >= 4294967295) {
				return pve.ErrInvalid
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
		row, e := guestService("lxc", rt).Get(ctx, id, c.String("node"))
		if e != nil {
			return e
		}
		h := pve.Host{Node: row.Node, Binding: rt.sshNode, Runner: rt.sshRunner}
		m, _, e := h.IDMap(ctx, id, c.Int("uid"), c.Int("gid"))
		if e != nil {
			return e
		}
		var rows [][]any
		for _, r := range m.Ranges {
			rows = append(rows, []any{id, r.Kind, r.Container, r.Host, r.Count, m.Source, m.Runtime})
		}
		for i, x := range []*output.MappedID{m.UID, m.GID} {
			if x != nil {
				var host any = "unmapped"
				if x.Mapped {
					host = *x.Host
				}
				rows = append(rows, []any{id, []string{"uid", "gid"}[i], x.Container, host, 1, m.Source, m.Runtime})
			}
		}
		return output.WriteRows(rt.stdout, rt.format, m, "VMID TYPE CONTAINER HOST COUNT SOURCE RUNTIME", rows)
	}}
}
