package cmd

import (
	"fmt"

	"context"

	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
)

func guestRestoreCommand(kind string, deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:      "restore",
		Usage:     "Restore a backup archive into a new, non-existing guest (preflighted)",
		ArgsUsage: "ARCHIVE",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "node", Usage: "target PVE node name", Required: true},
			&cli.IntFlag{Name: "vmid", Usage: "new VMID/CTID; it must not exist yet", Required: true},
			&cli.StringFlag{Name: "storage", Usage: "target storage for guest disks"},
			&cli.StringSliceFlag{Name: "bridge-map", Usage: "repeatable source=target bridge rewrite applied after the restore (--wait)"},
			&cli.BoolFlag{Name: "wait", Usage: "wait for async task completion"},
			&cli.DurationFlag{Name: "wait-timeout", Usage: "task wait timeout"},
			&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "output format: table,json,yaml"},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 1); err != nil {
				return err
			}
			vmid := c.Int("vmid")
			if vmid <= 0 {
				return fmt.Errorf("invalid vmid %d", vmid)
			}
			bridgeMap, err := parseMigrationMap(c.StringSlice("bridge-map"))
			if err != nil {
				return fmt.Errorf("%w: --bridge-map: %v", pve.ErrInvalid, err)
			}
			// Fail fast on the rejected argument combination before any
			// runtime is built: no connection, no submission, no task.
			if len(bridgeMap) > 0 && !c.Bool("wait") {
				return fmt.Errorf("%w: --bridge-map requires --wait", pve.ErrInvalid)
			}

			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			result, err := pve.NewRestoreService(rt.backend, rt.tasks).Restore(ctx, pve.RestoreOptions{
				Kind:      kind,
				Archive:   c.Args().First(),
				Node:      c.String("node"),
				VMID:      vmid,
				Storage:   c.String("storage"),
				BridgeMap: bridgeMap,
			})
			// Write the structured result on success, and also when the
			// wait fails after the task was submitted, so automation can
			// inspect the UPID; a failed submission keeps its unknown/failed
			// status observable the same way RemoteMigrate reports its own.
			if err == nil || result.Task != "" || result.Status != "" {
				if writeErr := output.WriteRestoreResult(rt.stdout, rt.format, result); writeErr != nil {
					return writeErr
				}
			}
			return err
		},
	}
}
