package cmd

import (
	"context"
	"fmt"
	"io"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
	"github.com/urfave/cli/v3"
)

func fileCommand(deps Dependencies, op, args string) *cli.Command {
	return &cli.Command{Name: op, Usage: "Transfer one file with SHA-256 verification", ArgsUsage: args, Flags: append(append(commonNodeFlag(), commonOutputFlags()...),
		&cli.BoolFlag{Name: "verify", Value: true, Usage: "verify file integrity"},
		&cli.StringFlag{Name: "sha256", Usage: "expected SHA-256"},
		&cli.BoolFlag{Name: "overwrite", Usage: "allow replacement"},
		&cli.BoolFlag{Name: "yes", Usage: "skip replacement confirmation"},
		&cli.DurationFlag{Name: "timeout", Usage: "transfer deadline"}),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() != 3 || !c.Bool("verify") || c.IsSet("timeout") && c.Duration("timeout") <= 0 {
				return fmt.Errorf("%w: expected %s with verification enabled and positive timeout if set", pve.ErrInvalid, args)
			}
			id, e := resolveGuestID(ctx, c, "lxc", deps, c.Args().First())
			if e != nil {
				return e
			}
			rt, e := buildRuntime(c, deps)
			if e != nil {
				return e
			}
			if rt.sshRunner == nil {
				return missingSSH(rt.profileName)
			}
			o := pve.FileOptions{Node: c.String("node"), Local: c.Args().Get(1), Remote: c.Args().Get(2), Pull: op == "pull", Overwrite: c.Bool("overwrite"), Expected: c.String("sha256")}
			if o.Pull {
				o.Local, o.Remote = o.Remote, o.Local
			}
			if o.Overwrite && !c.Bool("yes") {
				if e = confirmExact(deps.Stdin, rt.stderr, fmt.Sprintf("%s overwrite for %s LXC %d", op, rt.profileName, id), c.Args().Get(2)); e != nil {
					return e
				}
			}
			if d := c.Duration("timeout"); d > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, d)
				defer cancel()
			}
			r, e := pve.NewLXCExecService(guestService("lxc", rt), rt.sshRunner, rt.sshNode).Transfer(ctx, id, o)
			if werr := output.Write(rt.stdout, rt.format, r, func(w io.Writer) error {
				_, err := fmt.Fprintf(w, "%s %s %d %q %d %s %s\n", r.Operation, r.Node, id, r.Destination, r.Bytes, r.SHA256, r.Status)
				return err
			}); werr != nil {
				return werr
			}
			return e
		}}
}
