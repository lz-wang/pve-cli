package cmd

import (
	"fmt"

	"context"

	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
)

// newLXCExecCommand runs commands inside LXC containers through the host SSH
// transport (`pct exec`). The REST API has no equivalent endpoint, so this
// command requires a profile with an ssh section.
func newLXCExecCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:      "exec",
		Usage:     "Run a command inside an LXC container via the host SSH transport",
		ArgsUsage: "VMID -- COMMAND [ARGS...]",
		Flags: append(append(commonNodeFlag(), commonOutputFlags()...),
			&cli.BoolFlag{Name: "stdin", Usage: "forward standard input to the container command"},
			&cli.DurationFlag{Name: "timeout", Usage: "terminate the command after this duration"},
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() < 2 {
				return fmt.Errorf("%w: expected VMID -- COMMAND [ARGS...]", pve.ErrInvalid)
			}
			args := c.Args().Slice()
			command, arguments := splitRemoteCommand(args[1:])
			if command == "" {
				return fmt.Errorf("%w: a command is required after --", pve.ErrInvalid)
			}
			if err := output.ValidateFormat(output.NormalizeFormat(c.String("output"))); err != nil {
				return err
			}
			if c.IsSet("timeout") && c.Duration("timeout") <= 0 {
				return fmt.Errorf("%w: timeout must be positive", pve.ErrInvalid)
			}

			id, err := resolveGuestID(ctx, c, "lxc", deps, args[0])
			if err != nil {
				return err
			}
			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			if rt.sshRunner == nil {
				return missingSSH(rt.profileName)
			}

			options := pve.LXCExecOptions{
				Node:    c.String("node"),
				Command: command,
				Args:    arguments,
				Timeout: c.Duration("timeout"),
			}
			if c.Bool("stdin") {
				options.Stdin = deps.Stdin
			}
			if rt.format == output.FormatTable {
				options.Stdout = rt.stdout
				options.Stderr = rt.stderr
			}

			result, err := pve.NewLXCExecService(guestService("lxc", rt), rt.sshRunner, rt.sshNode).Exec(ctx, id, options)
			if rt.format != output.FormatTable {
				if writeErr := output.WriteAgentExecResult(rt.stdout, rt.format, result); writeErr != nil {
					return writeErr
				}
			}
			return err
		},
	}
}

// splitRemoteCommand accepts the raw argument tail (with or without the
// leading --) and returns the command and its arguments.
func splitRemoteCommand(args []string) (string, []string) {
	if len(args) == 0 {
		return "", nil
	}
	if args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return "", nil
	}
	return args[0], args[1:]
}

func missingSSH(name string) error {
	return fmt.Errorf("%w: profile has no ssh section; configure with pve config ssh set %q --host <host> --node <node>, then run pve --profile %q doctor --ssh", pve.ErrInvalid, name, name)
}
