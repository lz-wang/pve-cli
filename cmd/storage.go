package cmd

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
)

func newStorageCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "storage",
		Usage: "Inspect Proxmox VE storages",
		Commands: []*cli.Command{
			storageListCommand(deps),
			storageUsageCommand(deps),
			storageGetCommand(deps),
			storageContentCommand(deps),
		},
	}
}

func storageUsageCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "usage",
		Usage: "Show storage usage across nodes",
		Flags: append(
			[]cli.Flag{
				&cli.StringFlag{Name: "node", Usage: "PVE node name"},
				&cli.StringFlag{Name: "content", Usage: "filter by content type, for example backup or iso"},
				&cli.StringFlag{Name: "type", Usage: "filter by storage type, for example dir or lvmthin"},
				&cli.BoolFlag{Name: "active", Usage: "show only active storages"},
				&cli.BoolFlag{Name: "enabled", Usage: "show only enabled storages"},
				&cli.StringFlag{Name: "sort", Usage: "name,node,used-percent,total"},
				&cli.BoolFlag{Name: "desc"},
				&cli.Float64Flag{Name: "min-used-percent", Usage: "minimum known usage percent"},
			},
			commonOutputFlags()...,
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 0); err != nil {
				return err
			}
			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			rows, err := pve.NewStorageService(rt.backend).List(ctx, pve.StorageListOptions{
				RequireComplete: profileQueryComplete(ctx, c),
				Sort:            c.String("sort"), Desc: c.Bool("desc"), MinUsedPercent: c.Float64("min-used-percent"),
				Node:    c.String("node"),
				Content: c.String("content"),
				Type:    c.String("type"),
				Active:  c.Bool("active"),
				Enabled: c.Bool("enabled"),
			})
			if err != nil {
				return err
			}
			return output.WriteStorageUsageRows(rt.stdout, rt.format, rows)
		},
	}
}

func storageListCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "ls",
		Usage: "List storage status",
		Flags: append(
			[]cli.Flag{
				&cli.StringFlag{Name: "node", Usage: "PVE node name"},
				&cli.StringFlag{Name: "content", Usage: "filter by content type, for example backup or iso"},
				&cli.StringFlag{Name: "type", Usage: "filter by storage type, for example dir or lvmthin"},
				&cli.BoolFlag{Name: "active", Usage: "show only active storages"},
				&cli.BoolFlag{Name: "enabled", Usage: "show only enabled storages"},
				&cli.StringFlag{Name: "sort", Usage: "name,node,used-percent,total"},
				&cli.BoolFlag{Name: "desc"},
				&cli.Float64Flag{Name: "min-used-percent", Usage: "minimum known usage percent"},
			},
			commonOutputFlags()...,
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 0); err != nil {
				return err
			}
			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			rows, err := pve.NewStorageService(rt.backend).List(ctx, pve.StorageListOptions{
				RequireComplete: profileQueryComplete(ctx, c),
				Sort:            c.String("sort"), Desc: c.Bool("desc"), MinUsedPercent: c.Float64("min-used-percent"),
				Node:    c.String("node"),
				Content: c.String("content"),
				Type:    c.String("type"),
				Active:  c.Bool("active"),
				Enabled: c.Bool("enabled"),
			})
			if err != nil {
				return err
			}
			return output.WriteStorageRows(rt.stdout, rt.format, rows)
		},
	}
}

func storageGetCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:      "get",
		Usage:     "Show storage status on a node",
		ArgsUsage: "STORAGE",
		Flags: append(
			[]cli.Flag{
				&cli.StringFlag{Name: "node", Usage: "PVE node name", Required: true},
			},
			commonOutputFlags()...,
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 1); err != nil {
				return err
			}
			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			row, err := pve.NewStorageService(rt.backend).Get(ctx, c.String("node"), c.Args().First())
			if err != nil {
				return err
			}
			return output.WriteStorageDetail(rt.stdout, rt.format, row)
		},
	}
}

func storageContentCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "content",
		Usage: "Inspect storage content",
		Commands: []*cli.Command{
			storageContentListCommand(deps),
		},
	}
}

func storageContentListCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "ls",
		Usage: "List content on a storage",
		Flags: append(
			[]cli.Flag{
				&cli.StringFlag{Name: "node", Usage: "PVE node name", Required: true},
				&cli.StringFlag{Name: "storage", Usage: "storage name", Required: true},
				&cli.StringFlag{Name: "content", Usage: "filter by content type, for example backup or iso"},
				&cli.IntFlag{Name: "vmid", Usage: "filter by VMID/CTID"},
			},
			commonOutputFlags()...,
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 0); err != nil {
				return err
			}
			rt, err := buildRuntime(c, deps)
			if err != nil {
				return err
			}
			rows, err := pve.NewStorageService(rt.backend).ListContent(ctx, pve.StorageContentListOptions{

				Node:    c.String("node"),
				Storage: c.String("storage"),
				Content: c.String("content"),
				VMID:    c.Int("vmid"),
			})
			if err != nil {
				return err
			}
			return output.WriteStorageContentRows(rt.stdout, rt.format, rows)
		},
	}
}
