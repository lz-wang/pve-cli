---
name: pve-cli
description: Use the pve CLI to inspect and manage Proxmox VE nodes, VMs, LXC containers, storage, backups, migrations, and tasks. Use this skill for HomeLab operations, command selection, and troubleshooting PVE task results.
metadata:
  repository: "https://github.com/lz-wang/pve-cli"
  skill-path: "skills/pve-cli"
  version: "3.7.0"
  cli: "pve"
  min-cli-version: "3.6.0"
---

# PVE CLI

Use this project's `pve` executable. Stay within the user's request. For advice or a review, explain the steps without changing the environment.

For installation, updates or incompatible commands, read [installation and updates](references/installation.md).
For version differences, read [recent changes](references/changes.md).

## Decide when to ask

**Request and obtain explicit user approval before an irreversible change to the PVE environment.** This includes hosts, guests, storage, and backups. Judge the actual effect, including commands inside scripts, SSH sessions, and guest agents.

| Effect | What to do |
|---|---|
| Read-only query, local work, or routine reversible change | Proceed within the requested scope without an extra approval request. |
| Permanent loss of data, recovery points, or state | Identify the exact targets and consequences. Ask for approval and wait for an explicit answer. |
| Unclear effect | Inspect the target and command first. If permanent loss remains possible, explain the uncertainty and ask before execution. |

- Switching profiles, editing local configuration, saving reports, and pulling files locally need no extra PVE approval.
- Starting a guest, updating a reversible setting, or detaching a disk while retaining its volume normally needs no extra approval.
- Deleting guests, volumes, snapshots, or archives requires approval. So does a rollback that discards newer data.
- Check the destination before an upload. Creating a new file and overwriting the only remote copy have different consequences.

For an irreversible operation, state the profile, node, resource ID, proposed command, and what the user will lose. Use a read-only preview when available. One approval can cover a specific list of operations and targets. Do not ask again within that scope. Recheck the targets before execution. Request approval for any additional irreversible action.

For example, ask “May I run `pve --profile lab vm disk delete 101 unused0 --node node-a`? This permanently deletes the detached volume on VM 101.”

**Keep CLI safeguards intact.** A built-in confirmation still applies to a reversible action. Use `--yes` only if the user explicitly authorizes that option for the operation. Never supply confirmation text on the user's behalf. If the CLI needs interactive confirmation, let the user complete it.

## Choose the command

Check `pve version -o json` and the relevant subcommand's `--help`. Use `bin/pve` when testing a local build. Put global flags before the resource. Replace sample profiles, nodes, IDs, and paths with verified values.

Prefer `--profile NAME` for one operation. Use `config use` to change the default when requested. Numeric targets select VMIDs. Resolve names uniquely and verify the node.

Read only the pages that apply.

| Task | Reference |
|---|---|
| Profiles, credentials, SSH, health, inventory, networking, or node power | [Connections and inventory](references/inventory.md) |
| Deployment, lifecycle, bulk operations, configuration, disks, snapshots, or guest commands | [VM and LXC operations](references/guests.md) |
| Host disks, directories, ID maps, bind mounts, or offline maintenance | [Host storage and mounts](references/mounts.md) |
| Backup coverage, archive transfer, restore, or migration | [Backup and recovery](references/recovery.md) |
| Progress, UPIDs, warnings, cancellation, errors, or uncertain outcomes | [Tasks and results](references/tasks.md) |

## Verify the outcome

Submit each change once. Never retry a write automatically. If the connection fails, check the original UPID and current state before deciding what remains.

Use `-o json` or `-o yaml` where supported. Parse stdout. Keep progress and diagnostics on stderr separate. Check the exit code, result status and completeness. Never parse terminal tables.

CLI messages use English. Preserve user input and external data in the original language. Omit secrets and raw API error bodies. Report the target, action, result, warnings, UPID, and verification evidence. Distinguish a preview, task completion, effective configuration, and application readiness.
