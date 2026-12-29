package cmd

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
)

func newNodeCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "node",
		Usage: "Inspect PVE nodes",
		Commands: []*cli.Command{
			nodeDirCommand(deps), nodeStorageCommand(deps, "disk"), nodeStorageCommand(deps, "filesystem"),
			maintenanceCommand(deps), nodePowerCommand("reboot", deps),
			nodePowerCommand("shutdown", deps),
			{
				Name:  "ls",
				Usage: "List nodes",
				Flags: commonOutputFlags(),
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := requireNoExtraArgs(c, 0); err != nil {
						return err
					}
					rt, err := buildRuntime(c, deps)
					if err != nil {
						return err
					}
					rows, err := pve.NewNodeService(rt.backend).List(ctx)
					if err != nil {
						return err
					}
					return output.WriteNodeRows(rt.stdout, rt.format, rows)
				},
			},
			{
				Name:      "get",
				Usage:     "Show node details",
				ArgsUsage: "NODE",
				Flags:     commonOutputFlags(),
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := requireNoExtraArgs(c, 1); err != nil {
						return err
					}
					rt, err := buildRuntime(c, deps)
					if err != nil {
						return err
					}
					row, err := pve.NewNodeService(rt.backend).Get(ctx, c.Args().First())
					if err != nil {
						return err
					}
					return output.WriteNodeDetail(rt.stdout, rt.format, row)
				},
			},
		},
	}
}
