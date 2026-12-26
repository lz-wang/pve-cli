package cmd

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
)

// newFirewallCommand is a read-only firewall inventory for node, VM, and LXC
// scopes. Firewall mutation is out of scope by design.
func newFirewallCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "firewall",
		Usage: "Inspect firewall status and rules (read-only)",
		Commands: []*cli.Command{
			firewallStatusCommand(deps),
			firewallListCommand(deps),
		},
	}
}

func firewallScopeFlags() []cli.Flag {
	return append(
		[]cli.Flag{
			&cli.StringFlag{Name: "node", Usage: "PVE node name; required for --scope node, located automatically for vm and lxc"},
			&cli.StringFlag{Name: "scope", Value: pve.FirewallScopeNode, Usage: "firewall scope: node,vm,lxc"},
			&cli.IntFlag{Name: "vmid", Usage: "VMID/CTID; required when --scope is vm or lxc"},
		},
		commonOutputFlags()...,
	)
}

func parseFirewallScopeFromFlags(c *cli.Command) (pve.FirewallScope, error) {
	kind, err := pve.ParseFirewallScopeKind(c.String("scope"))
	if err != nil {
		return pve.FirewallScope{}, err
	}
	return pve.ParseFirewallScope(c.String("node"), kind, c.Int("vmid"))
}

func firewallStatusCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "status",
		Usage: "Show whether the firewall is enabled for a scope",
		Flags: firewallScopeFlags(),
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 0); err != nil {
				return err
			}
			scope, err := parseFirewallScopeFromFlags(c)
			if err != nil {
				return err
			}
			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			row, err := pve.NewFirewallService(rt.backend, rt.logger, rt.verbose).Status(ctx, scope)
			if err != nil {
				return err
			}
			return output.WriteFirewallStatus(rt.stdout, rt.format, row)
		},
	}
}

func firewallListCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "ls",
		Usage: "List firewall rules for a scope",
		Flags: firewallScopeFlags(),
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 0); err != nil {
				return err
			}
			scope, err := parseFirewallScopeFromFlags(c)
			if err != nil {
				return err
			}
			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			rows, err := pve.NewFirewallService(rt.backend, rt.logger, rt.verbose).Rules(ctx, scope)
			if err != nil {
				return err
			}
			return output.WriteFirewallRuleRows(rt.stdout, rt.format, rows)
		},
	}
}
