package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
	"github.com/urfave/cli/v2"
)

func maintenanceCommand(deps Dependencies) *cli.Command {
	return &cli.Command{Name: "maintenance", Usage: "Check maintenance risks and compare recovery with a baseline", ArgsUsage: "NODE", Flags: append(commonOutputFlags(), &cli.StringFlag{Name: "baseline", Usage: "previous maintenance JSON report"}), Action: func(c *cli.Context) error {
		if c.NArg() != 1 {
			return fmt.Errorf("%w: expected NODE", pve.ErrInvalid)
		}
		rt, e := buildRuntime(c, deps)
		if e != nil {
			return e
		}
		var prior []output.CheckRow
		if c.IsSet("baseline") {
			data, e := os.ReadFile(c.String("baseline"))
			if e != nil {
				return e
			}
			if json.Unmarshal(data, &prior) != nil || len(prior) == 0 {
				return fmt.Errorf("%w: invalid maintenance report", pve.ErrInvalid)
			}
		}
		rows, e := pve.Maintenance(c.Context, rt.backend, rt.profileName, c.Args().First(), prior)
		if err := output.WriteCheckRows(rt.stdout, rt.format, rows); err != nil {
			return err
		}
		return e
	}}
}
