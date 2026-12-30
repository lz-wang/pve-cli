# Installation and updates

Use [lz-wang/pve-cli](https://github.com/lz-wang/pve-cli) as the source for both components.
The skill supplies instructions. Install the executable separately.

## Check compatibility

On first use, run `pve version -o json` and `pve guest ls --help`. Neither command needs a PVE account.
If the executable is missing, report that dependency and offer the installation options below.

This skill targets stable v3 releases from 3.6.0 up to, but excluding, 4.0.0.
Check local help before using a command on a different version.
For older versions, explain any unavailable feature and use the matching instructions where available.
For newer versions, check the [changelog](https://github.com/lz-wang/pve-cli/blob/main/CHANGELOG.md) if local help cannot resolve a difference.
Use remote checks only on request or when local evidence is insufficient.

## Install or update the skill

With Node.js and npm available, run `npx skills add lz-wang/pve-cli --skill pve-cli`.
Select the intended agent and installation scope.

Run `npx skills check pve-cli` to check for changes.
Before any update, confirm authorization, scope and source. Check symlink targets and preserve local edits and the previous version.
Keep the original installation channel.

- For Skills CLI installations, run `npx skills update pve-cli`. Use `--project` or `--global` to restrict the scope when needed.
- For manual installations, select the matching [Git tag](https://github.com/lz-wang/pve-cli/tags). Copy the entire `skills/pve-cli/` directory into the agent's skills directory. Repeat with the selected new tag for updates.
- For a symlink, update its source checkout after checking for local changes.

Verify the installed `SKILL.md` version and open its reference links. Restore the previous copy if verification fails.

## Install or update the CLI

- Homebrew is the preferred channel. Install with `brew install lz-wang/tap/pve`. Check with `brew outdated pve`. Update with `brew upgrade lz-wang/tap/pve`.
- For a manual installation, select the binary for the platform from [GitHub Releases](https://github.com/lz-wang/pve-cli/releases). Verify its SHA-256 against the matching checksum. Install it as `pve` on PATH. For updates, repeat these steps for the target release after saving the old binary.
- For source builds, use a clean checkout of the selected tag with Go 1.27 or later. Run `make build VERSION="$(git describe --tags --exact-match)"`. Use `bin/pve` from that checkout. Repeat for the new tag to update.

Repeat the local version and help checks after installation or an update. Restore the previous executable if they fail.
