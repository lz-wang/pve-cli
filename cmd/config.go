package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/config"
	"github.com/lz-wang/pve-cli/v3/internal/output"
)

func newConfigCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "config",
		Usage: "Manage pve profiles",
		Commands: []*cli.Command{
			newConfigListCommand(deps),
			newConfigShowCommand(deps),
			newConfigAddCommand(deps),
			newConfigSetCommand(deps),
			newConfigUseCommand(),
			newConfigSSHCommand(),
		},
	}
}

// A missing file can start guided setup only in table mode. Setup handles
// its own output and returns no configuration to display.
func loadConfigForDisplay(c *cli.Command, deps Dependencies) (*config.Config, string, error) {
	format, err := resolveOutputFormat(c, config.Profile{})
	if err != nil {
		return nil, "", err
	}
	cfg, err := config.Load(c.String("config"))
	if errors.Is(err, os.ErrNotExist) && format == output.FormatTable {
		return nil, "", guideConfigInit(c, deps)
	}
	if err != nil {
		return nil, "", fmt.Errorf("config error: %w", err)
	}
	return cfg, format, nil
}

func newConfigListCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:  "ls",
		Usage: "List profile names and endpoints",
		Flags: commonOutputFlags(),
		Action: func(_ context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 0); err != nil {
				return err
			}
			cfg, format, err := loadConfigForDisplay(c, deps)
			if err != nil || cfg == nil {
				return err
			}
			rows := make([]output.ConfigProfileSummary, 0, len(cfg.Profiles))
			for _, name := range configProfileNames(cfg) {
				rows = append(rows, output.ConfigProfileSummary{Name: name, Endpoint: cfg.Profiles[name].Endpoint})
			}
			return output.Write(c.Root().Writer, format, rows, func(w io.Writer) error {
				return output.WriteConfigProfileList(w, rows)
			})
		},
	}
}

func newConfigShowCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:      "show",
		Usage:     "Show the current or named profile, or all profiles",
		ArgsUsage: "[NAME]",
		Flags:     append(commonOutputFlags(), &cli.BoolFlag{Name: "all", Usage: "show all profiles"}),
		Action: func(_ context.Context, c *cli.Command) error {
			if c.NArg() > 1 {
				return errors.New("config show accepts at most one profile name")
			}
			name := c.Args().First()
			if name != "" && c.String("profile") != "" {
				return errors.New("choose either a profile name or --profile")
			}
			if name == "" {
				name = c.String("profile")
			}
			if c.Bool("all") && name != "" {
				return errors.New("--all cannot be combined with a profile name or --profile")
			}
			cfg, format, err := loadConfigForDisplay(c, deps)
			if err != nil || cfg == nil {
				return err
			}
			names := configProfileNames(cfg)
			if !c.Bool("all") {
				selected, _, err := cfg.SelectProfile(name)
				if err != nil {
					return fmt.Errorf("config error: %w", err)
				}
				names = []string{selected}
			}
			path, err := config.ExpandPath(c.String("config"))
			if err != nil {
				return err
			}
			path, err = filepath.Abs(path)
			if err != nil {
				return fmt.Errorf("resolve config path: %w", err)
			}
			rows := make([]output.ConfigProfileRow, 0, len(names))
			for _, name := range names {
				profile := cfg.Profiles[name]
				row := output.ConfigProfileRow{
					Name: name, Current: name == cfg.CurrentProfile, Endpoint: profile.Endpoint,
					TokenID: profile.TokenID, TokenSecretFile: profile.TokenSecretFile,
					TokenSecretEnv: profile.TokenSecretEnv, InsecureSkipVerify: profile.InsecureSkipVerify,
					Timeout: profile.Timeout, DefaultOutput: profile.DefaultOutput,
				}
				if profile.SSH != nil {
					row.SSHHost = profile.SSH.Host
					row.SSHNode = profile.SSH.Node
					row.SSHPort = profile.SSH.Port
					if row.SSHPort == 0 {
						row.SSHPort = 22
					}
					row.SSHKnownHosts = profile.SSH.KnownHosts
					row.SSHUser = profile.SSH.User
					row.SSHIdentityFile = profile.SSH.IdentityFile
				}
				rows = append(rows, row)
			}
			report := output.ConfigReport{Path: path, Profiles: rows}
			return output.Write(c.Root().Writer, format, report, func(w io.Writer) error {
				if err := output.WriteConfigProfiles(w, rows); err != nil {
					return err
				}
				return output.WriteConfigPath(w, path)
			})
		},
	}
}

func newConfigSetCommand(deps Dependencies) *cli.Command {
	return &cli.Command{
		Name:      "set",
		Usage:     "Create or replace a profile",
		ArgsUsage: "NAME",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "endpoint", Usage: "PVE API endpoint, for example https://pve.lan:8006/api2/json"},
			&cli.StringFlag{Name: "token-id", Usage: "PVE API token id, for example automation@pve!pve"},
			&cli.StringFlag{Name: "token-secret-file", Usage: "private credential file"},
			&cli.BoolFlag{Name: "token-secret-stdin", Usage: "read token from stdin and store in a private file"},
			&cli.StringFlag{Name: "token-secret-env", Usage: "environment variable containing the PVE API token secret"},
			&cli.BoolFlag{Name: "insecure", Usage: "skip TLS certificate verification for this profile"},
			&cli.StringFlag{Name: "timeout", Value: "30s", Usage: "PVE API request timeout for this profile"},
			&cli.StringFlag{Name: "default-output", Value: output.FormatTable, Usage: "default output format: table,json,yaml"},
		},
		Action: func(_ context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 1); err != nil {
				return err
			}
			defaultOutput := output.NormalizeFormat(c.String("default-output"))
			if err := output.ValidateFormat(defaultOutput); err != nil {
				return err
			}
			if _, err := time.ParseDuration(c.String("timeout")); err != nil {
				return fmt.Errorf("invalid timeout %q: %w", c.String("timeout"), err)
			}
			cfg, err := config.LoadOrEmpty(c.String("config"))
			if err != nil {
				return fmt.Errorf("config error: %w", err)
			}
			secretFile, err := configCredentialSource(c, deps)
			if err != nil {
				return err
			}
			if err := cfg.SetProfile(c.Args().First(), config.Profile{
				Endpoint: c.String("endpoint"), TokenID: c.String("token-id"),
				TokenSecretFile: secretFile, TokenSecretEnv: c.String("token-secret-env"),
				InsecureSkipVerify: c.Bool("insecure"), Timeout: c.String("timeout"), DefaultOutput: defaultOutput,
			}); err != nil {
				return fmt.Errorf("config error: %w", err)
			}
			return config.Save(c.String("config"), cfg)
		},
	}
}

func newConfigUseCommand() *cli.Command {
	return &cli.Command{
		Name:      "use",
		Usage:     "Select the current profile",
		ArgsUsage: "NAME",
		Action: func(_ context.Context, c *cli.Command) error {
			if err := requireNoExtraArgs(c, 1); err != nil {
				return err
			}
			cfg, err := config.Load(c.String("config"))
			if err != nil {
				return fmt.Errorf("config error: %w", err)
			}
			if err := cfg.UseProfile(c.Args().First()); err != nil {
				return fmt.Errorf("config error: %w", err)
			}
			return config.Save(c.String("config"), cfg)
		},
	}
}

func configProfileNames(cfg *config.Config) []string {
	names := make([]string, 0, len(cfg.Profiles))
	for name := range cfg.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
