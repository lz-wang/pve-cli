package cmd

import (
	"context"
	"fmt"
	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
	"github.com/urfave/cli/v3"
)

func hostFlags(flags ...cli.Flag) []cli.Flag {
	return append(append(commonNodeFlag(), commonOutputFlags()...), flags...)
}

func nodeStorageCommand(deps Dependencies, kind string) *cli.Command {
	group := &cli.Command{Name: kind, Usage: "Inspect host " + kind + " information"}
	for _, action := range []string{"ls", "smart", "get"} {
		if kind == "disk" && action == "get" || kind == "filesystem" && action == "smart" {
			continue
		}
		sub := &cli.Command{Name: action, Flags: hostFlags(), Usage: "List mounted filesystems over SSH"}
		argc := 0
		switch action {
		case "ls":
			if kind == "disk" {
				sub.Usage = "List physical disks via API"
				sub.Flags = append(sub.Flags, &cli.BoolFlag{Name: "partitions", Usage: "include partitions"})
			}
		case "smart":
			sub.ArgsUsage = "DEVICE"
			sub.Usage = "Read disk SMART data via API"
			argc = 1
		case "get":
			sub.ArgsUsage = "PATH"
			sub.Usage = "Locate a path or its nearest existing parent over SSH"
			argc = 1
		}
		sub.Action = func(ctx context.Context, c *cli.Command) error {
			if e := requireNoExtraArgs(c, argc); e != nil {
				return e
			}
			rt, e := buildRuntime(c, deps)
			if e != nil {
				return e
			}
			h, e := hostForNode(ctx, rt, c.String("node"))
			if e != nil {
				return e
			}
			if kind == "disk" {
				reader, ok := rt.backend.(pve.DiskReader)
				if !ok {
					return pve.ErrUnavailable
				}
				if action == "smart" {
					r, e := reader.HostSMART(ctx, h.Node, c.Args().First())
					if e != nil {
						return e
					}
					rows := [][]any{{r.Node, r.Device, r.Type, r.Health, r.Text}}
					for _, a := range r.Attributes {
						rows = append(rows, []any{"", "", "", "", a})
					}
					return output.WriteRows(rt.stdout, rt.format, r, "NODE DEVICE TYPE HEALTH DETAILS", rows)
				}
				disks, e := reader.HostDisks(ctx, h.Node, c.Bool("partitions"))
				if e != nil {
					return e
				}
				var rows [][]any
				for _, d := range disks {
					rows = append(rows, []any{d.Node, d.Device, d.Parent, d.Type, output.FormatBytes(d.Size), d.Model, d.Health, d.Used})
				}
				return output.WriteRows(rt.stdout, rt.format, disks, "NODE DEVICE PARENT TYPE SIZE MODEL HEALTH USED", rows)
			}
			if rt.sshRunner == nil {
				return missingSSH(rt.profileName)
			}
			if action == "get" {
				return showPath(ctx, rt, h, c.Args().First())
			}
			list, e := h.Filesystems(ctx)
			if e != nil {
				return e
			}
			var rows [][]any
			for _, f := range list {
				rows = append(rows, []any{f.Node, f.Source, f.Mountpoint, f.Fstype, output.FormatBytes(f.Size), output.FormatBytes(f.Used), output.FormatBytes(f.Available), f.ReadOnly})
			}
			return output.WriteRows(rt.stdout, rt.format, list, "NODE SOURCE TARGET TYPE SIZE USED AVAILABLE RO", rows)
		}
		group.Commands = append(group.Commands, sub)
	}
	return group
}

func hostForNode(ctx context.Context, rt *runtime, node string) (pve.Host, error) {
	nodes, err := pve.NewNodeService(rt.backend).List(ctx)
	if err != nil {
		return pve.Host{}, err
	}
	if node == "" && len(nodes) != 1 {
		return pve.Host{}, fmt.Errorf("%w: specify --node", pve.ErrAmbiguous)
	}
	for _, n := range nodes {
		if node == "" || node == n.Name {
			return pve.Host{Node: n.Name, Binding: rt.sshNode, Runner: rt.sshRunner}, nil
		}
	}
	return pve.Host{}, fmt.Errorf("%w: node %s", pve.ErrNotFound, node)
}

func showPath(ctx context.Context, rt *runtime, h pve.Host, p string) error {
	f, e := h.Stat(ctx, p)
	if e != nil {
		return e
	}
	return output.WriteRows(rt.stdout, rt.format, f, "PATH EXISTS RESOLVED SOURCE MOUNT TYPE AVAILABLE RO ROOT UID GID MODE UUID", [][]any{{p, f.Exists, f.ResolvedParent, f.Source, f.Mountpoint, f.Fstype, output.FormatBytes(f.Available), f.ReadOnly, f.IsRootFilesystem, f.UID, f.GID, f.Mode, f.UUID}})
}
