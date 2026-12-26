package cmd

import (
	"context"
	"fmt"
	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
)

func guestBackupCommand(kind string, deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:      "backup",
		Usage:     "Create a backup for a guest",
		ArgsUsage: "VMID",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "node", Usage: "PVE node name"},
			&cli.StringFlag{Name: "storage", Usage: "backup storage name", Required: true},
			&cli.StringFlag{Name: "mode", Value: pve.BackupModeSnapshot, Usage: "backup mode: snapshot,suspend,stop"},
			&cli.StringFlag{Name: "compress", Value: pve.BackupCompressZstd, Usage: "compression: zstd,lzo,gzip,none"},
			&cli.StringFlag{Name: "notes-template", Usage: "backup notes template"},
			&cli.UintFlag{Name: "bwlimit", Usage: "bandwidth limit in KiB/s"},
			&cli.BoolFlag{Name: "protected", Usage: "protect the backup from pruning"},
			&cli.BoolFlag{Name: "receipt-sha256", Usage: "record the archive SHA-256 over SSH after --wait"},
			&cli.BoolFlag{Name: "wait", Usage: "wait for async task completion"},
			&cli.DurationFlag{Name: "wait-timeout", Usage: "task wait timeout"},
			&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "output format: table,json,yaml"},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 1); err != nil {
				return err
			}
			vmid, err := resolveGuestID(ctx, c, kind, deps, c.Args().First())
			if err != nil {
				return err
			}
			mode, err := pve.ParseBackupMode(c.String("mode"))
			if err != nil {
				return err
			}
			compress, err := pve.ParseBackupCompress(c.String("compress"))
			if err != nil {
				return err
			}
			// The API takes a 0/1 value; an unset flag means "leave default".
			protected := ""
			if c.IsSet("protected") {
				protected = "0"
				if c.Bool("protected") {
					protected = "1"
				}
			}

			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			if c.Bool("receipt-sha256") && (!c.Bool("wait") || rt.sshRunner == nil || rt.format == "table") {
				return fmt.Errorf("%w: --receipt-sha256 requires --wait, JSON or YAML output and SSH", pve.ErrInvalid)
			}
			result, err := pve.NewBackupService(rt.backend, rt.tasks).BackupGuest(ctx, pve.BackupCreateOptions{
				Kind:          kind,
				VMID:          vmid,
				Node:          c.String("node"),
				Storage:       c.String("storage"),
				Mode:          mode,
				Compress:      compress,
				NotesTemplate: c.String("notes-template"),
				BwLimit:       c.Uint("bwlimit"),
				Protected:     protected,
			})
			// A failed submission keeps its unknown/failed status observable:
			// the structured result survives exactly like RemoteMigrate's.
			if err == nil || result.Task != "" || result.Status != "" {
				if rt.format != "table" && result.Status == "succeeded" {
					var runner pve.CommandRunner
					if c.Bool("receipt-sha256") {
						runner = rt.sshRunner
					}
					result.Receipt = pve.CreationReceipt(ctx, rt.backend, rt.profileName, result, runner, rt.sshNode)
				}
				if err == nil && c.Bool("receipt-sha256") && (result.Receipt == nil || result.Receipt.SHA256 == "") {
					err = fmt.Errorf("%w: archive digest unavailable. Check the backup task before any retry", pve.ErrUncertain)
				}
				if e := output.WriteBackupResult(rt.stdout, rt.format, result); e != nil {
					return e
				}
			}
			return err
		},
	}
}
