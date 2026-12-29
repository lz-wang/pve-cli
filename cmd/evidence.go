package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"context"
	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"

	"github.com/urfave/cli/v3"
)

func operationCommand(deps Dependencies) *cli.Command {
	inspect := &cli.Command{Name: "inspect", Usage: "Compare a guest task with current inventory without retrying it", ArgsUsage: "[UPID]", Flags: append(commonOutputFlags(),
		&cli.StringFlag{Name: "node", Required: true, Usage: "expected task node"},
		&cli.StringFlag{Name: "type", Required: true, Usage: "vm or lxc"},
		&cli.IntFlag{Name: "vmid", Required: true, Usage: "expected guest ID"}),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() > 1 {
				return pve.ErrInvalid
			}
			rt, e := buildRuntime(c, deps)
			if e != nil {
				return e
			}
			r, err := pve.InspectOperation(ctx, rt.backend, rt.profileName, c.String("node"), c.String("type"), c.Int("vmid"), c.Args().First())
			if e = output.WriteInspection(rt.stdout, rt.format, r); e != nil {
				return e
			}
			return err
		}}
	return &cli.Command{Name: "operation", Usage: "Review operation evidence", Commands: []*cli.Command{inspect}}
}

func verifyReceiptCommand(deps Dependencies) *cli.Command {
	return &cli.Command{Name: "verify-receipt", Usage: "Check a saved backup result against the selected profile", ArgsUsage: "RESULT.json", Flags: append(commonOutputFlags(),
		&cli.BoolFlag{Name: "sha256", Usage: "compare the recorded hash with the archive over SSH"},
		&cli.DurationFlag{Name: "max-age", Usage: "reject older receipts"}),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() != 1 || c.IsSet("max-age") && c.Duration("max-age") <= 0 {
				return pve.ErrInvalid
			}
			data, e := os.ReadFile(c.Args().First())
			if e != nil {
				return e
			}
			var result struct {
				Receipt *output.BackupReceipt `json:"receipt"`
			}
			if json.Unmarshal(data, &result) != nil || result.Receipt == nil {
				return fmt.Errorf("%w: expected a JSON result with a receipt", pve.ErrInvalid)
			}
			rt, e := buildRuntime(c, deps)
			if e != nil {
				return e
			}
			r, err := pve.VerifyReceipt(ctx, rt.backend, rt.profileName, *result.Receipt, rt.sshRunner, rt.sshNode, c.Bool("sha256"), c.Duration("max-age"))
			if e = output.WriteReceiptCheck(rt.stdout, rt.format, r); e != nil {
				return e
			}
			return err
		}}
}
