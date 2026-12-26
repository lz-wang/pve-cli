package cmd

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

func guestSnapshotCommand(kind string, deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "snapshot",
		Usage: "Manage guest snapshots",
		Commands: []*cli.Command{
			{
				Name:      "ls",
				Usage:     "List snapshots",
				ArgsUsage: "VMID",
				Flags:     append(commonNodeFlag(), commonOutputFlags()...),
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := requireNoExtraArgs(c, 1); err != nil {
						return err
					}
					vmid, err := resolveGuestID(ctx, c, kind, deps, c.Args().First())
					if err != nil {
						return err
					}
					rt, err := buildRuntime(c, deps)
					if err != nil {
						return err
					}
					rows, err := guestService(kind, rt).ListSnapshots(ctx, vmid, c.String("node"))
					if err != nil {
						return err
					}
					return output.WriteSnapshotRows(rt.stdout, rt.format, rows)
				},
			},
			{
				Name:      "create",
				Usage:     "Create a snapshot",
				ArgsUsage: "VMID SNAPNAME",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "table,json,yaml"},
					&cli.StringFlag{Name: "node", Usage: "PVE node name"},
					&cli.BoolFlag{Name: "wait", Usage: "wait for async task completion"},
					&cli.DurationFlag{Name: "wait-timeout", Usage: "task wait timeout"},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := requireNoExtraArgs(c, 2); err != nil {
						return err
					}
					vmid, err := resolveGuestID(ctx, c, kind, deps, c.Args().Get(0))
					if err != nil {
						return err
					}
					snapshotName, err := parseSnapshotName(c.Args().Get(1))
					if err != nil {
						return err
					}
					rt, err := buildRuntime(c, deps)
					if err != nil {
						return err
					}
					return guestService(kind, rt).CreateSnapshot(ctx, vmid, c.String("node"), snapshotName)
				},
			},
			{
				Name:      "delete",
				Usage:     "Delete a snapshot",
				ArgsUsage: "VMID SNAPNAME",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "table,json,yaml"},
					&cli.StringFlag{Name: "node", Usage: "PVE node name"},
					&cli.BoolFlag{Name: "dry-run", Usage: "preview with zero mutation requests"},
					&cli.BoolFlag{Name: "yes", Usage: "skip local snapshot delete confirmation"},
					&cli.BoolFlag{Name: "wait", Usage: "wait for async task completion"},
					&cli.DurationFlag{Name: "wait-timeout", Usage: "task wait timeout"},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := requireNoExtraArgs(c, 2); err != nil {
						return err
					}
					vmid, err := resolveGuestID(ctx, c, kind, deps, c.Args().Get(0))
					if err != nil {
						return err
					}
					snapshotName, err := parseSnapshotName(c.Args().Get(1))
					if err != nil {
						return err
					}
					rt, err := buildRuntime(c, deps)
					if err != nil {
						return err
					}
					svc := guestService(kind, rt)
					plan, err := svc.PlanSnapshot(ctx, vmid, c.String("node"), snapshotName, c.Name)
					if err != nil {
						return err
					}
					if c.Bool("dry-run") {
						return output.WriteSnapshotPlan(rt.stdout, rt.format, plan)
					}
					if !c.Bool("yes") {
						row, err := svc.Get(ctx, vmid, c.String("node"))
						if err != nil {
							return err
						}
						if err := confirmSnapshotDelete(deps.withDefaults().Stdin, rt.stderr, kind, row.VMID, row.Node, snapshotName); err != nil {
							return err
						}
					}
					return svc.DeleteSnapshot(ctx, vmid, c.String("node"), snapshotName)
				},
			},
			{
				Name:      "rollback",
				Usage:     "Rollback to a snapshot",
				ArgsUsage: "VMID SNAPNAME",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "table,json,yaml"},
					&cli.StringFlag{Name: "node", Usage: "PVE node name"},
					&cli.BoolFlag{Name: "dry-run", Usage: "preview with zero mutation requests"},
					&cli.BoolFlag{Name: "yes", Usage: "skip local rollback confirmation"},
					&cli.BoolFlag{Name: "wait", Usage: "wait for async task completion"},
					&cli.DurationFlag{Name: "wait-timeout", Usage: "task wait timeout"},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := requireNoExtraArgs(c, 2); err != nil {
						return err
					}
					vmid, err := resolveGuestID(ctx, c, kind, deps, c.Args().Get(0))
					if err != nil {
						return err
					}
					snapshotName, err := parseSnapshotName(c.Args().Get(1))
					if err != nil {
						return err
					}
					rt, err := buildRuntime(c, deps)
					if err != nil {
						return err
					}
					svc := guestService(kind, rt)
					plan, err := svc.PlanSnapshot(ctx, vmid, c.String("node"), snapshotName, c.Name)
					if err != nil {
						return err
					}
					if c.Bool("dry-run") {
						return output.WriteSnapshotPlan(rt.stdout, rt.format, plan)
					}
					if !c.Bool("yes") {
						row, err := svc.Get(ctx, vmid, c.String("node"))
						if err != nil {
							return err
						}
						if err := confirmRollback(deps.withDefaults().Stdin, rt.stderr, kind, row.VMID, row.Node, snapshotName); err != nil {
							return err
						}
					}
					return svc.RollbackSnapshot(ctx, vmid, c.String("node"), snapshotName)
				},
			},
		},
	}
}
