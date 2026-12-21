package cmd

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	goruntime "runtime"
	"strings"
	"syscall"
	"time"

	"github.com/urfave/cli/v2"

	"github.com/lz-wang/pve-cli/v3/internal/config"
	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
	"github.com/lz-wang/pve-cli/v3/internal/ssh"
)

type BackendFactory func(config.Profile, pve.ClientOptions) (pve.Backend, error)

// SSHRunnerFactory builds the optional host SSH transport from a profile's
// ssh section.
type SSHRunnerFactory func(profile ssh.Profile) pve.CommandRunner

type Dependencies struct {
	BackendFactory   BackendFactory
	SSHRunnerFactory SSHRunnerFactory
	Stdin            io.Reader
	Stdout           io.Writer
	Stderr           io.Writer
}

type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

type runtime struct {
	profileName string
	backend     pve.Backend
	format      string
	tasks       pve.TaskRunner
	logger      *slog.Logger
	verbose     bool
	stdout      io.Writer
	stderr      io.Writer
	// sshRunner is nil unless the selected profile declares an ssh section.
	sshRunner pve.CommandRunner
	// sshNode is the PVE node the profile's ssh section declares (ssh.node).
	sshNode string
	// sshProfile records the raw section for error messages.
	sshConfigured bool
}

func NewApp(version string) *cli.App {
	return NewAppWithDependencies(version, Dependencies{})
}

func Run(args []string, version string) error {
	return RunWithDependencies(args, version, Dependencies{})
}

func RunWithDependencies(args []string, version string, deps Dependencies) error {
	return RunWithBuildInfoAndDependencies(args, BuildInfo{Version: version}, deps)
}

func RunWithBuildInfo(args []string, info BuildInfo) error {
	return RunWithBuildInfoAndDependencies(args, info, Dependencies{})
}

func RunWithBuildInfoAndDependencies(args []string, info BuildInfo, deps Dependencies) error {
	info = info.withDefaults()
	app := NewAppWithBuildInfoAndDependencies(info, deps)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return app.RunContext(ctx, normalizeArgs(app, args))
}

func NewAppWithDependencies(version string, deps Dependencies) *cli.App {
	return NewAppWithBuildInfoAndDependencies(BuildInfo{Version: version}.withDefaults(), deps)
}

func NewAppWithBuildInfoAndDependencies(info BuildInfo, deps Dependencies) *cli.App {
	info = info.withDefaults()
	deps = deps.withDefaults()

	app := &cli.App{
		ExitErrHandler:         func(*cli.Context, error) {},
		OnUsageError:           func(c *cli.Context, err error, _ bool) error { return fmt.Errorf("%w: %v", pve.ErrInvalid, err) },
		Name:                   "pve",
		Usage:                  "Personal HomeLab Proxmox VE CLI",
		Version:                info.Version,
		UseShortOptionHandling: true,
		Writer:                 deps.Stdout,
		ErrWriter:              deps.Stderr,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "config",
				Value: config.DefaultPath,
				Usage: "config file path",
			},
			&cli.StringFlag{
				Name:  "profile",
				Usage: "profile name",
			},
			&cli.DurationFlag{
				Name:  "api-timeout",
				Usage: "PVE API request timeout",
			},
			&cli.BoolFlag{
				Name:  "insecure",
				Usage: "skip TLS certificate verification",
			},
			&cli.BoolFlag{
				Name:  "verbose",
				Usage: "enable verbose logging",
			},
		},
		Commands: []*cli.Command{
			// HomeLab overview and health checks.
			categorize("Dashboard", newStatusCommand(deps)),
			categorize("Dashboard", newCheckCommand(deps)),
			// Daily guest inspection and lifecycle operations.
			categorize("Guests", newGuestAggregateCommand(deps)),
			categorize("Guests", newVMCommand(deps)),
			categorize("Guests", newLXCCommand(deps)),
			// Infrastructure and task inventory.
			categorize("Infrastructure", newNodeCommand(deps)),
			categorize("Infrastructure", operationCommand(deps)),
			categorize("Infrastructure", newTaskCommand(deps)),
			categorize("Infrastructure", newStorageCommand(deps)),
			categorize("Infrastructure", newBackupCommand(deps)),
			categorize("Infrastructure", newNetworkCommand(deps)),
			categorize("Infrastructure", newFirewallCommand(deps)),
			// Local setup and troubleshooting tools.
			categorize("Local", newConfigCommand(deps)),
			categorize("Dashboard", newDoctorCommand(deps)),
			categorize("Local", newVersionCommand(info)),
			categorize("Local", newCompletionCommand()),
			newCompleteCommand(deps),
		},
	}
	enableProfileQueries(app.Commands, "")
	var configure func([]*cli.Command)
	configure = func(commands []*cli.Command) {
		for _, command := range commands {
			command.OnUsageError = app.OnUsageError
			// Commands that keep a direct action while also exposing
			// subcommands (lxc migrate) keep theirs; everything else with
			// subcommands shows help.
			if len(command.Subcommands) > 0 && command.Action == nil {
				command.Action = func(c *cli.Context) error {
					if c.NArg() > 0 {
						return fmt.Errorf("%w: unknown command %s", pve.ErrInvalid, c.Args().First())
					}
					return cli.ShowSubcommandHelp(c)
				}
			}
			configure(command.Subcommands)
		}
	}
	configure(app.Commands)
	app.Action = func(c *cli.Context) error {
		if c.NArg() > 0 {
			return fmt.Errorf("%w: unknown command %s", pve.ErrInvalid, c.Args().First())
		}
		return cli.ShowAppHelp(c)
	}
	return app
}

// categorize assigns the help category of a top-level command. The CLI
// framework sorts categories lexicographically, so the category names are
// chosen to also read in daily-use order: Dashboard, Guests, Infrastructure,
// Local.
func categorize(category string, command *cli.Command) *cli.Command {
	command.Category = category
	return command
}

func (info BuildInfo) withDefaults() BuildInfo {
	if info.Version == "" {
		info.Version = "dev"
	}
	if info.Commit == "" {
		info.Commit = "unknown"
	}
	if info.Date == "" {
		info.Date = "unknown"
	}
	return info
}

func (info BuildInfo) versionInfo() output.VersionInfo {
	info = info.withDefaults()
	return output.VersionInfo{
		Version:   info.Version,
		Commit:    info.Commit,
		Date:      info.Date,
		GoVersion: goruntime.Version(),
		OS:        goruntime.GOOS,
		Arch:      goruntime.GOARCH,
	}
}

func (d Dependencies) withDefaults() Dependencies {
	if d.BackendFactory == nil {
		d.BackendFactory = pve.NewProxmoxBackend
	}
	if d.SSHRunnerFactory == nil {
		d.SSHRunnerFactory = func(profile ssh.Profile) pve.CommandRunner {
			return ssh.NewRunner(profile)
		}
	}
	if d.Stdin == nil {
		d.Stdin = os.Stdin
	}
	if d.Stdout == nil {
		d.Stdout = os.Stdout
	}
	if d.Stderr == nil {
		d.Stderr = os.Stderr
	}
	return d
}

func buildRuntime(c *cli.Context, deps Dependencies) (*runtime, error) {
	deps = deps.withDefaults()

	cfg, err := config.Load(c.String("config"))
	if err != nil {
		return nil, fmt.Errorf("config error: %w", err)
	}
	profileName, profileCfg, err := cfg.SelectProfile(c.String("profile"))
	if err != nil {
		return nil, fmt.Errorf("config error: %w", err)
	}
	secret, err := config.ResolveTokenSecret(profileCfg)
	if err != nil {
		return nil, fmt.Errorf("config error: %w", err)
	}

	apiTimeout, err := resolveAPIRequestTimeout(c, profileCfg)
	if err != nil {
		return nil, err
	}
	format, err := resolveOutputFormat(c, profileCfg)
	if err != nil {
		return nil, err
	}

	verbose := boolFlag(c, "verbose")
	logger := slog.New(slog.NewTextHandler(c.App.ErrWriter, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	backend, err := deps.BackendFactory(profileCfg, pve.ClientOptions{
		TokenSecret: secret,
		Timeout:     apiTimeout,
		Insecure:    boolFlag(c, "insecure"),
	})
	if err != nil {
		return nil, err
	}

	if flagIsSet(c, "wait-timeout") && durationFlag(c, "wait-timeout") <= 0 {
		return nil, fmt.Errorf("%w: wait-timeout must be positive", pve.ErrInvalid)
	}
	waitTimeout := durationFlag(c, "wait-timeout")
	if waitTimeout <= 0 {
		waitTimeout = defaultWaitTimeout(c.Command.Name)
	}

	runtimeOut := &runtime{profileName: profileName,
		backend: backend,
		format:  format,
		tasks: pve.TaskRunner{
			Wait:         boolFlag(c, "wait"),
			WaitTimeout:  waitTimeout,
			ErrWriter:    c.App.ErrWriter,
			ResultWriter: taskResultWriter(c),
			Format:       format,
			Resource:     c.Command.Name,
		},
		logger:  logger,
		verbose: verbose,
		stdout:  c.App.Writer,
		stderr:  c.App.ErrWriter,
	}
	if profileCfg.SSH != nil {
		runtimeOut.sshRunner = deps.SSHRunnerFactory(*profileCfg.SSH)
		runtimeOut.sshConfigured = true
		runtimeOut.sshNode = strings.TrimSpace(profileCfg.SSH.Node)
	}
	return runtimeOut, nil
}

func resolveAPIRequestTimeout(c *cli.Context, profile config.Profile) (time.Duration, error) {
	if flagIsSet(c, "api-timeout") && durationFlag(c, "api-timeout") <= 0 {
		return 0, fmt.Errorf("%w: api-timeout must be positive", pve.ErrInvalid)
	}
	if timeout := durationFlag(c, "api-timeout"); timeout > 0 {
		return timeout, nil
	}
	if profile.Timeout != "" {
		timeout, err := time.ParseDuration(profile.Timeout)
		if err != nil {
			return 0, fmt.Errorf("config error: invalid timeout %q: %w", profile.Timeout, err)
		}
		if timeout <= 0 {
			return 0, fmt.Errorf("%w: profile timeout must be positive", pve.ErrInvalid)
		}
		return timeout, nil
	}
	return 30 * time.Second, nil
}

func resolveOutputFormat(c *cli.Context, profile config.Profile) (string, error) {
	format := stringFlag(c, "output")
	if format == "" {
		format = profile.DefaultOutput
	}
	format = output.NormalizeFormat(format)
	if err := output.ValidateFormat(format); err != nil {
		return "", err
	}
	return format, nil
}

func stringFlag(c *cli.Context, name string) string {
	for _, ctx := range c.Lineage() {
		if ctx.IsSet(name) {
			return ctx.String(name)
		}
	}
	return c.String(name)
}

func boolFlag(c *cli.Context, name string) bool {
	for _, ctx := range c.Lineage() {
		if ctx.IsSet(name) {
			return ctx.Bool(name)
		}
	}
	return c.Bool(name)
}

func durationFlag(c *cli.Context, name string) time.Duration {
	for _, ctx := range c.Lineage() {
		if ctx.IsSet(name) {
			return ctx.Duration(name)
		}
	}
	return c.Duration(name)
}

func flagIsSet(c *cli.Context, name string) bool {
	for _, ctx := range c.Lineage() {
		if ctx.IsSet(name) {
			return true
		}
	}
	return false
}

func commonNodeFlag() []cli.Flag {
	return []cli.Flag{&cli.StringFlag{Name: "node", Usage: "PVE node name"}}
}

func commonOutputFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "output format: table,json,yaml"},
	}
}

func commonControlFlags() []cli.Flag {
	return append(commonOutputFlags(), []cli.Flag{
		&cli.StringFlag{Name: "node", Usage: "PVE node name"},
		&cli.BoolFlag{Name: "wait", Usage: "wait for async task completion"},
		&cli.DurationFlag{Name: "wait-timeout", Usage: "task wait timeout"},
	}...)
}

func taskResultWriter(c *cli.Context) io.Writer {
	switch c.Command.Name {
	case "clone", "backup", "restore", "exec", "regenerate", "set":
		return nil
	}
	return c.App.Writer
}

func defaultWaitTimeout(action string) time.Duration {
	switch action {
	case "backup", "restore", "clone", "migrate":
		return 30 * time.Minute
	case "download":
		return 15 * time.Minute
	case "create":
		return 10 * time.Minute
	default:
		return 5 * time.Minute
	}
}
