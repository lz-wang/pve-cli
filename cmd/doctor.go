package cmd

import (
	"fmt"

	"context"

	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
)

func newDoctorCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "doctor",
		Usage: "Diagnose pve config and Proxmox API connectivity",
		Flags: append(
			[]cli.Flag{
				&cli.BoolFlag{Name: "ssh", Usage: "run read-only SSH node and tool probes with strict host-key checking"},
				&cli.BoolFlag{Name: "offline", Usage: "check local config only without connecting to Proxmox VE"},
				&cli.StringFlag{Name: "node", Usage: "verify that a node exists during online checks"},
			},
			commonOutputFlags()...,
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 0); err != nil {
				return err
			}

			outputSet := flagIsSet(c, "output")
			outputFormat := stringFlag(c, "output")
			if outputSet {
				outputFormat = output.NormalizeFormat(outputFormat)
				if err := output.ValidateFormat(outputFormat); err != nil {
					return err
				}
			}

			result := pve.NewDoctorService(deps.BackendFactory).WithSSH(deps.SSHRunnerFactory).Run(ctx, pve.DoctorOptions{
				ConfigPath:  c.String("config"),
				ProfileName: c.String("profile"),
				Offline:     c.Bool("offline"),
				SSH:         c.Bool("ssh"),
				Node:        c.String("node"),
				Timeout:     durationFlag(c, "api-timeout"),
				Insecure:    boolFlag(c, "insecure"),
				Output:      outputFormat,
				OutputSet:   outputSet,
			})

			if err := output.WriteDoctorRows(c.Root().Writer, result.Format, result.Rows); err != nil {
				return err
			}
			if result.Failed {
				return fmt.Errorf("doctor checks failed")
			}
			return nil
		},
	}
}
