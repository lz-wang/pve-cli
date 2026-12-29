package cmd

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

func guestConfigCommand(kind string, deps Dependencies) *cli.Command {
	return &cli.Command{Name: "config", Usage: "Read or update native guest configuration", Commands: []*cli.Command{
		{Name: "get", Usage: "Read native PVE configuration (credentials redacted)", ArgsUsage: "VMID", Flags: append(commonNodeFlag(), commonOutputFlags()...), Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 1); err != nil {
				return err
			}
			id, err := resolveGuestID(ctx, c, kind, deps, c.Args().First())
			if err != nil {
				return err
			}
			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			svc := guestService(kind, rt)
			row, err := svc.Get(ctx, id, c.String("node"))
			if err != nil {
				return err
			}
			cfg, err := svc.NativeConfig(ctx, id, row.Node)
			if err != nil {
				return err
			}
			return output.WriteGuestConfig(rt.stdout, rt.format, output.GuestConfig{Resource: kind, VMID: id, Node: row.Node, Config: cfg})
		}},
		{Name: "set", DisableSliceFlagSeparator: true, Usage: "Set native PVE configuration", ArgsUsage: "VMID", Flags: append(commonControlFlags(), &cli.BoolFlag{Name: "dry-run", Usage: "preview changes without writing"}, &cli.StringSliceFlag{Name: "set", Usage: "repeatable key=value"}), Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 1); err != nil {
				return err
			}
			values, err := parseSetFlags(c.StringSlice("set"))
			if err != nil {
				return err
			}
			id, err := resolveGuestID(ctx, c, kind, deps, c.Args().First())
			if err != nil {
				return err
			}
			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			if c.Bool("dry-run") {
				plan, err := guestService(kind, rt).PreviewConfig(ctx, id, c.String("node"), values)
				if err != nil {
					return err
				}
				return plan.Write(rt.stdout, rt.format)
			}
			rt.tasks.ResultWriter = rt.stdout
			return guestService(kind, rt).Config(ctx, id, c.String("node"), values)
		}},
	}}
}
