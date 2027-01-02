package cmd

import (
	"strings"
	"testing"

	"github.com/urfave/cli/v3"
)

// structuredOutputCommands is the allowlist of leaf commands that write
// structured stdout and therefore accept -o/--output. Every other leaf
// command must not expose the flag: a flag that is accepted but never used
// (like the removed -o on `vm cloud-init set`/`regenerate`) is exactly the
// contract violation this test guards against. Keep the list in sync when a
// command gains or loses structured output.
var structuredOutputCommands = map[string]bool{
	"config ls":             true,
	"config show":           true,
	"lxc idmap":             true,
	"lxc mountpoint ls":     true,
	"lxc mountpoint get":    true,
	"lxc mountpoint add":    true,
	"lxc mountpoint set":    true,
	"lxc mountpoint remove": true,
	"lxc mountpoint check":  true,
	"node dir stat":         true,
	"node dir create":       true,
	"node dir set":          true,
	"node disk ls":          true,
	"node disk smart":       true,
	"node filesystem ls":    true,
	"node filesystem get":   true,

	"backup restore-plan":   true,
	"backup delete":         true,
	"backup audit":          true,
	"backup verify-receipt": true, "operation inspect": true,
	"vm cloud-init set":        true,
	"vm cloud-init regenerate": true,
	"vm delete":                true,
	"lxc delete":               true,
	"vm resize":                true,
	"lxc resize":               true,
	"vm migrate":               true,
	"lxc migrate":              true,

	"vm start":     true,
	"vm shutdown":  true,
	"vm reboot":    true,
	"vm stop":      true,
	"lxc start":    true,
	"lxc shutdown": true,
	"lxc reboot":   true,
	"lxc stop":     true,

	"status":                true,
	"check":                 true,
	"doctor":                true,
	"version":               true,
	"guest ls":              true,
	"guest get":             true,
	"guest start":           true,
	"guest shutdown":        true,
	"guest reboot":          true,
	"guest stop":            true,
	"vm config get":         true,
	"vm config set":         true,
	"lxc config get":        true,
	"lxc config set":        true,
	"vm create":             true,
	"vm disk ls":            true,
	"vm disk add":           true,
	"vm disk remove":        true,
	"vm disk delete":        true,
	"vm ls":                 true,
	"vm get":                true,
	"vm agent network":      true,
	"vm agent exec":         true,
	"vm cloud-init get":     true,
	"vm clone":              true,
	"vm snapshot create":    true,
	"vm snapshot delete":    true,
	"vm snapshot rollback":  true,
	"lxc snapshot create":   true,
	"lxc snapshot delete":   true,
	"lxc snapshot rollback": true,
	"vm snapshot ls":        true,
	"vm backup":             true,
	"vm restore":            true,
	"lxc template download": true,
	"lxc template ls":       true,
	"lxc create":            true,
	"lxc ls":                true,
	"lxc get":               true,
	"lxc clone":             true,
	"lxc net set":           true,
	"lxc migrate plan":      true,
	"lxc migrate remote":    true,
	"lxc migrate check":     true,
	"lxc mount":             true,
	"lxc unmount":           true,
	"lxc push":              true, "lxc pull": true, "lxc exec": true,
	"lxc snapshot ls":  true,
	"lxc backup":       true,
	"lxc restore":      true,
	"node reboot":      true,
	"node shutdown":    true,
	"node maintenance": true, "node ls": true,
	"node get":            true,
	"task cancel":         true,
	"task ls":             true,
	"task get":            true,
	"task log":            true,
	"task wait":           true,
	"storage ls":          true,
	"storage usage":       true,
	"storage get":         true,
	"storage content ls":  true,
	"backup ls":           true,
	"backup copy":         true,
	"backup copy-restore": true,
	"network ls":          true,
	"network get":         true,
	"firewall status":     true,
	"firewall ls":         true,
}

// TestOutputFlagOnlyOnStructuredCommands walks the whole command tree and
// asserts that exactly the allowlisted commands expose -o/--output.
func TestOutputFlagOnlyOnStructuredCommands(t *testing.T) {
	app := NewAppWithDependencies("test", Dependencies{})
	seen := make(map[string]bool)
	var walk func(path []string, commands []*cli.Command)
	walk = func(path []string, commands []*cli.Command) {
		for _, command := range commands {
			leaf := append(append([]string{}, path...), command.Name)
			if len(command.Commands) > 0 {
				walk(leaf, command.Commands)
				// Hybrid commands (direct action plus subcommands, such as
				// `lxc migrate VMID` with cross-profile subcommands) accept
				// args themselves and count as executable leaves.
				if command.ArgsUsage == "" {
					continue
				}
			}
			name := strings.Join(leaf, " ")
			seen[name] = true
			hasOutput := false
			for _, flag := range command.Flags {
				for _, flagName := range flag.Names() {
					if flagName == "output" || flagName == "o" {
						hasOutput = true
					}
				}
			}
			if hasOutput != structuredOutputCommands[name] {
				t.Errorf("%s: exposes -o/--output = %v, want %v", name, hasOutput, structuredOutputCommands[name])
			}
		}
	}
	walk(nil, app.Commands)

	for name := range structuredOutputCommands {
		if !seen[name] {
			t.Errorf("allowlisted command %q no longer exists; update the allowlist after renames", name)
		}
	}
}
