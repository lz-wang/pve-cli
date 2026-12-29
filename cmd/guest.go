package cmd

import (
	"github.com/urfave/cli/v3"

	"github.com/lz-wang/pve-cli/v3/internal/pve"
)

func newVMCommand(deps Dependencies) *cli.Command {
	return newGuestCommand("vm", "Manage QEMU virtual machines", deps)
}

func newLXCCommand(deps Dependencies) *cli.Command {
	return newGuestCommand("lxc", "Manage LXC containers", deps)
}

func newGuestCommand(kind, usage string, deps Dependencies) *cli.Command {
	commands := []*cli.Command{
		guestListCommand(kind, deps),
		guestGetCommand(kind, deps),
		guestControlCommand(kind, "start", "Start a guest", deps),
		guestControlCommand(kind, "shutdown", "Shutdown a guest gracefully", deps),
		guestControlCommand(kind, "reboot", "Reboot a guest", deps),
		guestControlCommand(kind, "stop", "Stop a guest immediately", deps),
	}
	if kind == "vm" {
		commands = append(commands, newVMAgentCommand(deps), vmCreateCommand(deps), newVMDiskCommand(deps))
	}
	if kind == "lxc" {
		commands = append(commands, newLXCTemplateCommand(deps), lxcCreateCommand(deps), newLXCNetCommand(deps), newLXCExecCommand(deps), fileCommand(deps, "push", "VMID LOCAL REMOTE"), fileCommand(deps, "pull", "VMID REMOTE LOCAL"), mountpointCommand(deps), idmapCommand(deps), lxcMountCommand(deps), lxcUnmountCommand(deps))
	}
	commands = append(commands, guestConfigCommand(kind, deps))
	if kind == "vm" {
		commands = append(commands, newVMCloudInitCommand(deps))
	}
	commands = append(commands,
		guestResizeCommand(kind, deps),
		guestMigrateCommand(kind, deps),
		guestCloneCommand(kind, deps),
		guestSnapshotCommand(kind, deps),
		guestBackupCommand(kind, deps),
		guestRestoreCommand(kind, deps),
		guestDeleteCommand(kind, deps),
	)
	if kind == "lxc" {
		// Cross-profile migration commands attach to `lxc migrate` while the
		// direct VMID action keeps its intra-cluster behavior.
		for _, command := range commands {
			if command.Name == "migrate" {
				command.Commands = newLXCMigrateSubcommands(deps)
			}
		}
	}
	var addName func([]*cli.Command)
	addName = func(items []*cli.Command) {
		for _, item := range items {
			if len(item.Commands) > 0 {
				addName(item.Commands)
				continue
			}
			if item.Name != "create" && (item.ArgsUsage == "VMID" || item.ArgsUsage == "VMID SNAPSHOT") {
				item.Flags = append(item.Flags, &cli.StringFlag{Name: "name", Usage: "exact guest name (including numeric names)"})
			}
		}
	}
	addName(commands)
	return &cli.Command{
		Name:     kind,
		Usage:    usage,
		Commands: commands,
	}
}

func guestService(kind string, rt *runtime) *pve.GuestService {
	if kind == "vm" {
		return pve.NewVMService(rt.backend, rt.tasks, rt.logger, rt.verbose)
	}
	return pve.NewLXCService(rt.backend, rt.tasks, rt.logger, rt.verbose)
}
