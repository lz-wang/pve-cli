package cmd

import (
	"fmt"
	"strings"

	"context"

	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/pve"
)

func guestMigrateCommand(kind string, deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:      "migrate",
		Usage:     "Migrate a guest to another node (cross-profile: see the plan/remote/check subcommands)",
		ArgsUsage: "VMID",
		Flags: append(commonOutputFlags(), []cli.Flag{
			&cli.StringFlag{Name: "node", Usage: "source PVE node name"},
			// --target is validated in the Action instead of the flag layer
			// so the cross-profile subcommands do not inherit the requirement.
			&cli.StringFlag{Name: "target", Usage: "target PVE node name"},
			&cli.BoolFlag{Name: "online", Usage: "request online migration"},
			&cli.BoolFlag{Name: "wait", Usage: "wait for async task completion"},
			&cli.DurationFlag{Name: "wait-timeout", Usage: "task wait timeout"},
		}...),
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 1); err != nil {
				return err
			}
			target := strings.TrimSpace(c.String("target"))
			if target == "" {
				return fmt.Errorf("%w: --target is required", pve.ErrInvalid)
			}
			vmid, err := resolveGuestID(ctx, c, kind, deps, c.Args().First())
			if err != nil {
				return err
			}
			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			return guestService(kind, rt).Migrate(ctx, vmid, c.String("node"), pve.MigrateOptions{
				Target: target,
				Online: c.Bool("online"),
			})
		},
	}
}

func guestResizeCommand(kind string, deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:      "resize",
		Usage:     "Resize a guest disk",
		ArgsUsage: "VMID",
		Flags: append(commonOutputFlags(), []cli.Flag{
			&cli.StringFlag{Name: "node", Usage: "PVE node name"},
			&cli.StringFlag{Name: "disk", Usage: "disk identifier", Required: true},
			&cli.StringFlag{Name: "size", Usage: "new size or increment, for example +20G", Required: true},
			&cli.BoolFlag{Name: "wait", Usage: "wait for async task completion"},
			&cli.DurationFlag{Name: "wait-timeout", Usage: "task wait timeout"},
		}...),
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
			return guestService(kind, rt).Resize(ctx, vmid, c.String("node"), c.String("disk"), c.String("size"))
		},
	}
}
