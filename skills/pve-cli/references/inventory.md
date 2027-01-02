# Connections and inventory

## Select a profile

The default configuration is `~/.config/pve/config.yaml`. Use the global `--config PATH` option for a different file. Check the selected endpoint before an operation.

Check `pve config ls --help` and `pve config show --help` for `--output` first.
These options require v3.7.0 or later. Through v3.6.2, use the tables for manual inspection only.
With JSON, read the list from `ls` and the `profiles` array from `show`.
A missing configuration file causes exit 2 without setup in JSON or YAML mode.

```sh
pve config ls -o json
pve config show lab -o json
pve --profile lab doctor --offline -o json
pve --profile lab doctor -o json
pve --profile lab node ls -o json
```

Use `config add` for interactive setup or `config set NAME` for specific settings. Use `pve config use lab` to select the default profile. These commands change local configuration and need no extra PVE approval.

- Select exactly one credential source, either `token_secret_file` or `token_secret_env`. The CLI rejects unknown YAML keys.
- Supply secrets through hidden input, stdin, or a private file. Reference environment variables by name. Never place secret values in arguments, chat, logs, or commits.
- On Unix, use mode 0700 for managed directories and 0600 for files.

## Check SSH access

API tokens and SSH credentials serve different purposes. Host operations use local OpenSSH with a key or an agent. Use `config ssh set NAME` to bind an SSH host to its PVE node. Use `config ssh clear NAME` to remove that local binding.

```sh
pve --profile lab doctor --ssh
```

Compare the API node, `ssh.node`, and remote hostname. The doctor checks known host keys strictly and adds no new keys. Its probes check prerequisites without testing write access.

Regular SSH connections can record a new host key locally. Verify its fingerprint through a trusted source. Stop on a key mismatch. Do not disable host verification or weaken TLS checks to resolve a connection failure.

## Inspect resources and health

```sh
pve status --all-profiles
pve status --profiles lab,dr
pve status --all-profiles -o json
pve guest ls --profiles lab,dr --type lxc -o json
pve storage usage --profiles lab,dr -o json
pve --profile lab check --node node-a --strict -o json
pve --profile lab node get node-a -o json
pve --profile lab storage ls --node node-a -o json
pve --profile lab storage content ls --node node-a --storage local -o json
pve --profile lab network ls --node node-a -o json
pve --profile lab firewall status --node node-a --scope node -o json
```

Use multiple profiles only for supported queries within the requested scope. Identify guests by profile, node, type, and VMID. Count shared storage only once. Check `complete`, component errors, and each profile's result. Missing observations do not imply zero usage.

Use `status` to compare nodes, guests, backups, and storage. Check the summary for `PARTIAL` or `FAILED` profiles first. Treat partial counts as observations only. A storage query failure can also limit backup coverage. A dash indicates an unavailable value. Use JSON or YAML for scripts and full error details.

The tables for `status`, `check`, `guest ls`, `storage usage`, `task ls`, and `backup audit` combine results across profiles. Check notices above the rows. Read extra fields below each row or in a second guest table on narrow screens. The task list uses UTC and shows the full UPID. A successful task can have warnings. Backup audits show shared limitations once. Review each guest's exclusions separately.

In the `status` storage table, read `CAPACITY (GiB)` as used space followed by total space. `USED` shows the percentage. On narrow screens, check below each storage row for capacity. If your CLI lacks this column, use `storage usage` with the same profile selection.

For LXC lists and details, check `cpu_missing` and `mem_missing` before using numeric values. A true flag means the API omitted that metric. Read CPU as a fraction and memory in bytes. Treat storage `total=0` as unknown capacity. Tables show a dash for missing metrics. Set `NO_COLOR=1` for plain terminal output.

Use `doctor` for connectivity, `status` for an overview, and `check` for health thresholds. Strict checks can fail on warnings or unknown results. Use `storage` for registered PVE pools. Use `node filesystem` for host mounts.

## Maintain a node

Use `pve --profile lab node maintenance node-a -o json` to inspect running guests, active tasks, autostart, and external dependencies. Save the output locally if a baseline will help. Compare it later with `--baseline`.

Before `node reboot` or `node shutdown`, identify affected guests and expected downtime. Check for unsaved work and active writes. Apply the irreversible change rule if data could be lost. Keep the CLI's node confirmation.

These commands do not stop guests automatically or accept `--wait`. A lost connection cannot confirm success. Check the node and guests after connectivity returns.
