package cmd

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
)

func guestListCommand(kind string, deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "ls",
		Usage: guestListUsage(kind),
		Flags: append(append(commonNodeFlag(), guestQueryFlags()...), commonOutputFlags()...),
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 0); err != nil {
				return err
			}
			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			svc := guestService(kind, rt)
			rows, err := svc.List(ctx, c.String("node"))
			if err != nil {
				return err
			}
			rows, err = pve.QueryGuests(rows, c.String("name"), c.String("status"), c.String("sort"), c.Bool("desc"))
			if err != nil {
				return err
			}
			return output.WriteGuestRows(rt.stdout, rt.format, rows)
		},
	}
}

// guestListUsage names the guest kind in `vm ls` and `lxc ls` help output.
func guestListUsage(kind string) string {
	if kind == "vm" {
		return "List virtual machines"
	}
	return "List containers"
}

func guestGetCommand(kind string, deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:      "get",
		Usage:     "Show guest details",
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
			svc := guestService(kind, rt)
			row, err := svc.Get(ctx, vmid, c.String("node"))
			if err != nil {
				return err
			}
			return output.WriteGuestDetail(rt.stdout, rt.format, row)
		},
	}
}

func guestControlCommand(kind, name, usage string, deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:      name,
		Usage:     usage,
		ArgsUsage: "VMID",
		Flags:     commonControlFlags(),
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
			svc := guestService(kind, rt)
			switch name {
			case "start":
				return svc.Start(ctx, vmid, c.String("node"))
			case "shutdown":
				return svc.Shutdown(ctx, vmid, c.String("node"))
			case "stop":
				return svc.Stop(ctx, vmid, c.String("node"))
			case "reboot":
				return svc.Reboot(ctx, vmid, c.String("node"))
			default:
				return nil
			}
		},
	}
}
