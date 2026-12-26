package cmd

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

func newVersionCommand(info BuildInfo) *cli.Command {
	return &cli.Command{
		Name:  "version",
		Usage: "Show pve build and runtime version information",
		Flags: commonOutputFlags(),
		Action: func(_ context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 0); err != nil {
				return err
			}
			format := output.NormalizeFormat(stringFlag(c, "output"))
			if err := output.ValidateFormat(format); err != nil {
				return err
			}
			return output.WriteVersionInfo(c.Root().Writer, format, info.versionInfo())
		},
	}
}
