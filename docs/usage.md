# pve v3 usage

`pve RESOURCE ACTION` manages a personal Proxmox VE HomeLab. The reference
below is generated from the command tree and includes all supported flags.
Use an API token with permissions for each selected operation.

## Profiles and credentials

```bash
pve config add
pve config ls
pve config show --all
pve config ls -o json
pve config show home -o json
pve config use home
```

Noninteractive configuration uses one credential source:

```bash
pve config set home --endpoint https://pve.example:8006/api2/json \
  --token-id 'automation@pve!cli' --token-secret-env PVE_HOME_TOKEN
pve config use home
pve --profile home doctor
```

Alternatively use `--token-secret-file PATH`, or pipe a secret from your secret
manager into `pve config set ... --token-secret-stdin`. Never put token values
in command arguments. Interactive input is hidden. Managed credentials use
0600 files in a 0700 directory and atomic publication; Unix readers require a
private regular file owned by the current user. Windows relies on file ACLs.

```yaml
current_profile: home
profiles:
  home:
    endpoint: https://pve.example:8006/api2/json
    token_id: automation@pve!cli
    token_secret_env: PVE_HOME_TOKEN
    timeout: 30s
    default_output: table
```

A file-based profile uses `token_secret_file: /private/path/token` instead of
the environment reference. Exactly one source is allowed. Unknown YAML fields
are rejected. `config show` displays credential references and the absolute
config path without reading secret values. Config writes use 0600 permissions on
Unix. `config set` does not switch an existing current profile.

`config ls` and `config show` default to tables regardless of `default_output`.
If the file is missing, table mode can offer interactive setup.
With redirected stdin, it prints setup instructions on stderr and exits 0 without a result.
Interrupted prompts preserve existing files. With `-o json` or `-o yaml`,
a missing file causes exit 2 without a prompt or a result. See the
[output schema](output-schema.md) for the list and report fields.

### Optional host SSH transport

Profiles may declare an SSH section for host operations the REST API cannot
express (`lxc exec`, offline maintenance, file transfer, host paths and bind mounts):

```yaml
profiles:
  home:
    endpoint: https://pve.example:8006/api2/json
    token_id: automation@pve!cli
    token_secret_env: PVE_HOME_TOKEN
    ssh:
      host: pve.example
      node: pve8845
      user: root
      identity_file: ~/.ssh/id_ed25519
```

`node` declares which PVE node the SSH host runs. It is required for every
pct-bearing command (`lxc exec`, `lxc mount`, `lxc unmount`): those commands
refuse to run unless the API-resolved guest node equals it — two hosts can
host the same VMID, and one SSH profile maps to exactly one PVE node in this
version. The transport reuses the system OpenSSH client with `BatchMode`
(key files and the system agent only — no passwords are stored or prompted),
always verifies host identity against `known_hosts` (`accept-new`; there is
no option to disable verification), and optionally accepts `port` and a
custom `known_hosts` path. Note that `accept-new` is trust-on-first-use:
for high-risk changes, pre-seed `known_hosts` with the host key so the first
connection is verified too. SSH credentials are independent from the API
token: the token keeps managing PVE resources; SSH only carries host-level
commands. Remote command arguments are strictly quoted, remote exit codes
are reported as data, and SSH connection failures are reported as a distinct
error class rather than a command exit code. Command output is not logged by
default.

### LXC command execution

```bash
pve --profile pve8845 lxc exec 101 --node pve8845 -- /usr/bin/systemctl status nginx
pve lxc exec 101 --stdin --timeout 30s -o json -- /usr/local/bin/backup.sh
```

`lxc exec` runs a command inside an LXC container through the host SSH
transport (`pct exec`); the REST API has no equivalent endpoint, so the
command requires a profile with an `ssh` section (declaring `node`) and
fails with exit code 2 otherwise. The command is refused — before any pct
invocation — when the ssh section's `node` disagrees with the node the API
resolved the guest on. Text mode passes stdout/stderr (and stdin with
`--stdin`) through live. JSON mode returns the bounded result with
`exit_code`, `stdout`, `stderr` and a `truncated` marker. A failing
container command preserves its actual exit code as the process exit status;
SSH connection or protocol failures exit with 3 instead. The guest is
resolved through the API before the host command is issued.

### Restore preflight

`vm/lxc restore` runs a read-only preflight before submitting anything:
target VMID availability across the cluster, archive readability (the
volume must be listed on its storage), target storage existence, activation
and capacity against the archive size, and — when `--bridge-map
source=target` is given — that every mapped target bridge exists on the
target node (only actual bridges qualify; an ordinary interface with the
same name is refused). Capacity is judged against the compressed archive
size, which is only a lower bound for the restored footprint — the plan
says so explicitly. Facts that live inside the archive (onboot, MAC/IP,
bind mounts, device passthrough) are reported as unknowns by design, and
the restored guest is never started automatically. A failing preflight
aborts with the reasons in the error message and exit code 4; a passing
preflight is silent. With `--wait` and a completed restore, bridge mappings
are applied to the restored guest's network devices automatically: every
explicit mapping must match at least one restored net device (a mapping
matching nothing fails the command instead of being silently ignored), the
write submits under the configuration digest so a concurrent change is
rejected instead of overwritten, and the applied state is verified by
reading the configuration back — only every mapped device reporting its
target bridge counts as applied. `--bridge-map` without `--wait` is
refused before the restore is submitted: the command fails with exit
code 2, no restore task is created, and the target resource is
untouched. The
structured result separates the two outcomes: `restore_status` reports the
archive restore task itself, `post_config_status` reports the bridge
rewrite (`succeeded`/`failed`/`skipped`), and the overall `status` reads
`partial` — with a non-zero exit — when the archive restored but the
post-restore configuration failed.

Bridge mapping requires a non-empty configuration digest and a guest that supports
digest-protected updates. If either is unavailable, no configuration write occurs.
The completed restore remains `restore_status=succeeded`, with overall
`status=partial` and `post_config_status=failed`. Inspect the restored guest
before configuring its network. Do not repeat the restore.

### Offline emergency maintenance

```bash
pve lxc mount 101 --node pve8845
pve lxc unmount 101 --node pve8845
```

`lxc mount`/`lxc unmount` wrap `pct mount`/`pct unmount` over the host SSH
transport for emergency maintenance. `--node` is required; the container
must exist and be stopped (running guests are refused), double mounts are
refused, and there is deliberately no `--force`. The command is refused —
before any pct invocation — when the profile's `ssh.node` disagrees with
the container's node. The result reports the real host path
(`/var/lib/lxc/VMID/rootfs` by default, or whatever `pct` reports) and
re-verifies the observable mount state after every operation: an
unconfirmable outcome reports `unknown` with a manual-cleanup hint (check
locks, run `pct unmount`) and fails the command with exit code 5 — exit 0
never stands for an unverified state. The same distinction applies to the
mount-state probes themselves: a probe that cannot determine the state is
an error, not a "not mounted". `unmount` is idempotent — an
already-released container is reported without invoking pct. While
mounted, PVE holds the container's locks: expect other operations on the
guest to fail until it is unmounted.

### Cross-profile backup copy

```bash
pve backup copy local:backup/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst \
  --from n150 --to pve8845 --target-storage local
```

`backup copy` streams a backup archive between two independent PVE hosts
over their SSH transports: source `cat` → local SHA-256 and progress
fan-out → target `dd`. It requires an `ssh` section with an explicit
`ssh.node` binding on BOTH profiles — the source binding must match the
node the archive resolves to, and the target profile must declare the node
its SSH host serves (the archive lands on that node's local storage
directory); unbound or disagreeing profiles refuse before any host command.
It only supports dir-type storages with backup content (verified through
the API before any host command); PBS storages must use their native
mechanisms.
Both archive paths are resolved on the hosts with `pvesm path`, so the
default `dump/` directory and custom `content-dirs` mappings are honored —
the logical volume namespace (`storage:backup/file`) is never treated as a
filesystem directory. The source PVE node is resolved from the API by
finding the node whose storage lists the archive — the SSH host name is
never assumed to be the node name; pass `--node` to pin it. The target
never overwrites an existing archive: publication is an atomic hard link
(fails if the file appeared concurrently), and an existing file is accepted
only when its checksum matches the source — an idempotent continuation of a
previous interrupted run. A different existing file conflicts (exit 4).
The hard-link publish is an environment constraint: the target dir storage
must live on a filesystem that supports hard links (the default for local
ext4/xfs mounts); pve-cli never falls back to a rename or move, because a
fallback could silently overwrite a concurrently created archive.
Transfers write a uniquely named `.pve-cli-part-<token>` file per run, so
concurrent copies never share (or delete) each other's temporary state.
A part file whose size already matches the archive can still be growing
when another copy starts, so unfinished part files are never adopted
automatically — no checksum, publish or cleanup touches a part file a run
did not create. Leftover parts of interrupted runs stay on disk for manual
inspection; delete them by hand after checking no copy is still writing.
A transfer that read fewer bytes than the backup inventory reports for the
archive is refused outright (a truncated source can checksum-match an
incomplete file), a checksum mismatch fails and cleans the run's own part
file up. A completed copy is confirmed against the target storage
inventory (`pvesm list --content backup`): a file PVE does not recognize is
not a completed copy — the result is then `partial` (published, verification
unfinished), never a bare failure that hides the existing file. Transfer
progress (`transferred N`) goes to stderr; the result reports bytes, the
verified `sha256` and the `resumed` flag (set when an identical published
archive was reused).

### Composed backup-copy-restore workflow

```bash
pve backup copy-restore 101 --from n150 --to pve8845 \
  --backup-storage local --target-storage backup-dst --restore-storage local-lvm \
  --target-node pve8845 --target-vmid 201 --wait
```

`--target-storage` selects the target directory storage for the archive.
`--restore-storage` selects the target storage for guest disks, such as
`local-lvm`. When omitted, PVE selects its default storage.
That default must support container directories for LXC restores.

`backup copy-restore` chains the stages built in this section — backup,
transfer (with checksum verify), restore (preflighted), post-check — and
reports every stage with its own status (`succeeded`/`skipped`/`failed`/
`partial`/`warning`/`unknown`) and task ID. A failing stage stops the
pipeline; nothing rolls back automatically, both sides stay as they are.
The overall status carries the stopping stage's own state instead of
collapsing everything into `failed`: an unconfirmed task wait (backup or
restore) reports `unknown` — the operation may still be running, so rerun
only after checking the submitted task — an archive that was published but
not inventory-verified, a restore that completed while its
post-configuration failed, or a post-check that ran and failed against a
fully restored guest, reports `partial`; a preflight rejection or a
definite mutating-stage failure reports `failed`; a post-check that could
not run at all, and succeeded stages with unconfirmed
post-check risks, report `warning`. The source
node for the transfer is the source guest's API-resolved node (`--node`
overrides; the SSH host name is never assumed). Host transfers require an
explicit `ssh.node` binding on both profiles: a binding that disagrees
with the resolved source or target node, and an unbound profile alike,
refuse before any host command runs. An existing target guest
refuses the workflow outright (conflict, exit 4): the same VMID is not
proof that this workflow created it, and there is no persisted run
identity to prove a resume — remove the guest or choose another
`--target-vmid`. Continuation is operator-verified: `--archive VOLID`
skips the backup and continues from a named archive; an already-published
target file is accepted only after a checksum match. A restore task that
succeeded while its post-restore configuration (bridge mapping) failed
reports the stage as `partial` and fails the workflow. The workflow's
target-VMID check is the restore service's global cluster check: a guest on
any target node — VM or container — refuses the run before any backup or
transfer is wasted. The backup stage identifies its archive from the vzdump
task log when the log names one, so a concurrently started backup of the
same guest can never be misattributed; the task-start time window stays as
the fallback for logs that are unreadable or name no archive — a log-named
archive that the storage inventory fails to list fails the stage outright
instead of guessing another file. The post-check
always carries unconfirmed risks (MAC/IP, DHCP, autostart are not
observable via the API): when those remain, the overall result is
`warning` — not an unconditional `succeeded` — listing the unconfirmed
checks. `--wait` is required because the pipeline is meaningless without
confirming each task; bridge mappings apply after the restore like in
plain `restore`.

### Cross-profile migration

```bash
pve lxc migrate plan 101 --from n150 --to pve8845 \
  --target-node pve8845 --target-vmid 201 \
  --storage-map local-lvm=local-lvm --bridge-map vmbr2=vmbr0
```

`lxc migrate plan` performs a read-only preflight between two independent
PVE profiles (`--from` defaults to the current profile, `--to` selects the
target) and mutates nothing. It checks both connections and the target node,
target-VMID availability across the whole target cluster, storage mapping
(existence, activation and capacity from declared volume sizes), bridge
mapping, autostart risk, bind mounts and device passthrough, and the source
running state (offline migration implies a stop and downtime window).
MAC/IP conflict visibility is reported as `unknown` by design: DHCP leases
and guest-internal addresses cannot be observed through the API, so verify
after the first boot instead of trusting a green check. The per-check table
or JSON plan lists every dimension with `ok`/`warning`/`unknown`/`fail`; a
failed plan exits 1, warnings and unknowns exit 0. The plain
`lxc migrate VMID --target NODE` command keeps migrating within one cluster.

`lxc migrate remote` executes the migration through PVE's native
`remote_migrate` API on top of the same preflight: a failing plan aborts
before any mutation. It defaults to offline migration, never deletes the
source container and never starts the target. When `--storage-map` or
`--bridge-map` is not given, explicit same-name mappings are derived from
the guest configuration (every referenced storage and bridge maps to
itself), so the API always receives the mapping parameters it expects
instead of risking a server-side 400 on omitted ones. The command builds
the target endpoint bundle from the `--to` profile (host, API token) plus
an optional `--target-fingerprint` for TLS verification of self-signed
certificates; the target token is passed into the API request only — it
never appears in logs, structured output or error messages (the error
sanitizer also redacts it). Submission outcomes are honest about what the
HTTP layer can prove: only a 4xx rejection (validation, permission,
conflict, digest mismatch) reports `failed`; every 5xx — including bodies
that name a missing resource — and every transport interruption report
`unknown`, because the server may have started the migration before
failing. A UPID returned alongside an error is preserved for
`task get/log/wait`, and an unconfirmed outcome exits 5 (unknown final
outcome — do not rerun blindly) while a proven rejection keeps its
classified exit code; the JSON status and the process exit code never
disagree. `--yes` is required and the command prints two
notices first: the source PVE receives target API credentials for the
transfer, and upstream remote migration is experimental with no automatic
resume after interruption — use `task get/log/wait` to recover.

`lxc migrate check TARGET-VMID` validates both sides after a migration
(read-only): whether the source guest is still present or running, whether
the target guest exists with working storage and bridge wiring, whether it
may be started now (not locked), whether an observable duplicate MAC exists
(a running source sharing the target's hardware address is the classic
split-brain failure and fails the check), and which bind mounts or device
passthroughs still need manual attention. Everything the API cannot see —
DHCP leases, guest-internal IPs — stays `unknown`. Failures never roll back
automatically: both sides are preserved so you can repair and re-run.

## Queries and resource resolution

```bash
pve guest ls --status running --tag infra --sort vmid
pve vm ls --name debian --sort memory --desc
pve vm get debian-test
pve vm get --name 123
pve vm start debian-test --wait
pve storage usage --sort used-percent --desc --min-used-percent 80
```

List names use case-insensitive substring matching; positional names use exact
matching. Numeric positionals mean VMIDs. `--name` on single-target commands
selects exact numeric names; clone's `--name` names its destination. Name
conflicts list candidate node/VMIDs and fail. Unspecified nodes use cluster
inventory. Resolution refuses incomplete inventory instead of selecting a
possibly ambiguous target. Explicit nodes are checked directly.

Guest sorting accepts `vmid/name/node/status/memory/cpu`; memory sorts allocated
memory. Missing metrics stay last in both directions. Storage sorting accepts
`name/node/used-percent/total`, with unknown capacity last. Unknown capacity
never matches a positive usage threshold. Shared storage rows remain per node;
there is no summed cluster-capacity view that double-counts shared disks.

## LXC deployment

```bash
pve lxc template ls --available --node pve1 --section system --name debian
pve lxc template ls --node pve1 --storage local
pve lxc template download EXACT_FILENAME --node pve1 --storage local --wait
pve lxc create 201 --node pve1 --hostname debian-test \
  --template local:vztmpl/EXACT_FILENAME --rootfs local-lvm:8 \
  --memory 2048 --cores 2 --net0 'name=eth0,bridge=vmbr0,ip=dhcp' --wait
pve lxc start 201 --wait
```

Use the exact filename returned by the available index. Only traditional
`system` templates are supported. Download rejects duplicates and verifies the
storage file after waiting. LXC creation checks cluster ID uniqueness, template
readability, active rootdir storage and network bridge before submitting once.
Defaults are 1024 MiB memory, one core, 512 MiB swap, unprivileged and stopped.
`--ssh-key-file` reads public keys; `--password-env` reads a password without
putting it on the command line. Explicit `--unprivileged=false` requests a
privileged container. No automatic retry occurs after task submission.

## VM creation and configuration

```bash
pve vm create 101 --node pve1 --name debian-vm --storage local-lvm \
  --disk-size 32G --memory 4096 --cores 4 --bridge vmbr0 \
  --iso local:iso/debian.iso --wait
pve vm config get 101 -o json
pve vm config set 101 --set memory=8192 --set cores=4 --wait -o json
pve lxc config get 201 -o yaml
pve lxc config set 201 --set memory=2048 -o json
```

VM creation checks ID, node, image storage, bridge and optional ISO. Disk sizes
use positive GiB values such as `32G`. The VM stays stopped; an ISO changes boot
order, but no OS is installed automatically. Without ISO, the empty VM boots
from its disk/network. Cloud-init deployments use a prepared template with
`vm clone` followed by `vm cloud-init set`; an empty disk is not an OS image.

Native configuration appears under a dynamic `config` object. Keys and values
retain the API's original types, including numeric strings returned by PVE.
Credential fields are redacted. Repeated `--set key=value` rejects empty or
duplicate keys. Successful synchronous changes return `succeeded` without a
UPID; asynchronous changes return a task result.

`config set` assigns whole native fields. For LXC network devices use
`lxc net set` instead: it reads the complete device configuration, changes
only the requested attributes (`--bridge`, `--iface`, `--ip`, `--gw`,
`--tag`, `--rate`) and submits the merged value, so unspecified attributes
such as `name`, `ip`, `gw` or `hwaddr` are preserved. The target bridge is
verified to exist on the node before writing, and the write carries the
configuration `digest` so concurrent modifications fail as a conflict
instead of silently overwriting each other.

`config set` verifies mutation outcomes once the write settles (synchronous
return or completed `--wait`): the CLI re-reads the configuration and compares
requested values after normalization (`"0"` equals `0`; PVE option strings
such as `net0` compare attribute-wise, so generated `hwaddr`/`digest`
appends are tolerated). The structured result carries `verified: true/false`
plus `api_error` when the request failed but the values are confirmed in
effect — the result never masks such anomalies. Values that cannot be
compared reliably (for example hashed credentials) stay unverified, and
uncertain writes are never automatically retried. `lxc net set` shares the
same verification semantics.

## Disk maintenance and destructive operations

```bash
pve vm disk ls 101
pve vm disk add 101 --slot scsi1 --storage local-lvm --size 20G --wait
pve vm disk remove 101 scsi1
pve vm disk delete 101 unused0 --yes
pve vm resize 101 --disk scsi0 --size +20G --wait
```

`disk ls` distinguishes system, attached, installer and unused devices.
`remove` detaches an attached disk and verifies that its volume is retained in
an unused slot. It refuses `unusedN`. `delete` only accepts an explicit unused
slot, destroys that volume, and verifies absence from storage. Interactive
confirmation includes VMID, slot, node and volume; a changed volume target is
refused before submission. Type `VMID SLOT` exactly.
`--yes` skips only local confirmation. API safety checks still apply. API disk
unlink uses `force=false`; an unused-slot unlink itself performs deletion.

```bash
pve vm snapshot create 101 before-upgrade --wait
pve vm snapshot rollback 101 before-upgrade --dry-run -o json
pve vm snapshot rollback 101 before-upgrade --yes --wait
pve lxc snapshot delete 201 old-snapshot --dry-run
pve vm delete 101 --yes --wait
```

Snapshot rollback/delete preview the exact target, snapshot and impact using
read APIs only. Both verify existence and locks. VM rollback requires a stopped
VM. Confirmation is required outside dry-run; nonterminal dangerous operations
must specify `--yes`. Deletion and rollback are separate from daily lifecycle
commands and can lose data.

## Tasks, bulk operations and automation

PVE can finish a task with warnings. For example, `WARNINGS: 1` means the task
completed with one warning. Use `task log` to read the details. Do not repeat
the operation just because it produced a warning. The `--status ok` filter
includes completed tasks with warnings.

```bash
pve guest shutdown --tag infra --dry-run -o json
pve guest shutdown --tag infra --yes --jobs 2 --max-targets 20 --wait -o json
pve task ls --status running
pve task get 'UPID:...'
pve task log 'UPID:...' --tail 100
pve task wait 'UPID:...' --wait-timeout 10m -o json
pve task cancel 'UPID:...' --yes -o json
```

Bulk operations require at least one constraining node/status/tag selector,
a complete selection, 1–8 workers and at most 20 targets by default. Increase
`--max-targets` explicitly for larger selections. Every mutation requires
confirmation or `--yes`, including one target. Results are ordered by VMID;
one failure does not prevent other guests from completing. Context cancellation
prevents pending operations from being submitted.
Bulk tables start with the selected guest count for previews or counts by
status for operations. JSON and YAML retain the per-guest arrays.

Operation statuses are `submitted`, `succeeded`, `failed`, `unknown`, and
`cancel_requested`. UPIDs survive failed waits. `--wait-timeout` defaults to
30 minutes for backup/restore/clone/migrate, 15 minutes for template download,
10 minutes for creation, and five minutes otherwise; override it as needed. Ctrl+C or a
wait timeout cancels only local waiting. Use `task get/log/wait` to recover
tracking. Cancellation checks that the task is running and requests termination;
it does not claim the task already stopped. Non-idempotent requests are never
automatically resubmitted.

Backup results distinguish the requested mode from the mode the task actually
used: `requested_mode` always echoes the request, while `effective_mode` is
only reported from task-log evidence after a completed `--wait` (PVE may fall
back from `snapshot` to `suspend` depending on storage capabilities) and is
`unknown` otherwise — success alone never implies the requested mode ran.

Results use stdout, progress and diagnostics use stderr. Use JSON/YAML for
scripts; table layout can change. Exit codes: 0 success, 1 confirmed operation
or strict-health failure, 2 argument/configuration error, 3 API access failure,
4 missing/ambiguous/conflicting target, 5 unknown final outcome.

## Reading terminal tables

Tables use the terminal width. Pipes and files use a layout for 80 columns.
On narrow screens, look below each row for extra fields. Long identifiers and
paths stay intact and can wrap in the terminal. An empty list shows a message.
Use JSON or YAML for scripts.

Guest lists show memory as used/maximum in GiB. The CPU column shows usage.
The vCPU column shows the allocated count. On narrow screens, a second table
shows CPU usage, uptime, and tags. Match rows by profile, node, kind, and VMID.
An unavailable LXC metric appears as `-`. When storage capacity is unknown,
the capacity and usage fields also show `-`. A measured zero remains visible.

`task ls` shows UTC times and the full UPID below each task. For a single day,
the heading gives the date. A successful task can include a warning count.
`storage content ls` and `backup ls` show the full volume ID below each row.
`backup audit` lists excluded disks per guest and shows common limitations once.
`check` shows the counts by status and lists problems first.

In a terminal, usage appears yellow from 80% and red from 90%.
These colors do not affect health checks or exit codes.
Set `NO_COLOR=1` to disable color. Pipes and files receive plain text.

## Health and node maintenance

```bash
pve check --node pve1 --cpu-warn 85 --memory-warn 90 --strict
pve check --backup-tag backup --backup-max-age 48h
pve status -o json
pve node reboot pve1
pve node shutdown pve1 --yes
```

`doctor` checks CLI setup; `check` checks HomeLab health; `status` aggregates
observed data. Storage retains warn/fail thresholds. Backup checks include a
structured latest timestamp. Inaccessible checks become `unknown`; strict mode
fails on warnings and unknowns. Partial status reports expose `complete=false`
and `component_errors`; their counts describe observed resources only. Tables
mark them `PARTIAL`, so missing queries must not be read as zero resources.

Node reboot/shutdown preflight node state and running VM/LXC counts, show API
and guest impact, and require the exact node name or `--yes`. They never stop
guests automatically and intentionally do not offer `--wait`: API loss cannot
prove a node reboot succeeded. Routine validation uses mock APIs.

## Shell completion

```bash
source <(pve completion bash)
# Zsh: save `pve completion zsh` as _pve in a directory on fpath, then compinit.
# Fish: save `pve completion fish` under ~/.config/fish/completions/pve.fish.
```

Completion covers commands, flags, common enumerations and read-only dynamic
node/storage/VMID candidates. A short Context timeout and silent static fallback
keep unavailable clusters from blocking the shell. Completion never modifies
PVE resources or prints tokens.

## Multiple profiles

`status`, `check`, `guest ls`, `storage usage`, `task ls`, and `backup audit`
accept `--all-profiles` or repeatable/comma-separated `--profiles`.
These options cannot combine with `--profile`.
Use `--workers 1..8` to limit concurrent profile queries (default 4).

Multi-profile JSON/YAML uses a `complete` flag and sorted `results`.
Each result contains `profile`, `complete`, `data` and an optional error.
Guest identity is the enclosing profile plus node, kind and VMID.
A failed query retains other results and returns nonzero.
Failed health checks also mark the profile result incomplete.
Without an explicit output format, multi-profile output uses tables.
Each table combines results across profiles. The profile column identifies
the source. Query errors and incomplete results appear above the tables.
A single profile still uses its configured output format by default.

`status` groups both single-profile and multi-profile results by resource.
The first table shows nodes, CPU usage, memory in GiB, memory usage, and uptime.
The second table shows guest and backup counts for each profile.
For one or more profiles, the storage table shows used and total space in
`CAPACITY (GiB)` as `used / total`. `USED` shows the percentage.
If the capacity is unknown, both fields show `-`.
On narrow screens, the capacity appears below the storage row.
The table omits repeated profile and node names within each group.

The summary above the tables lists incomplete profiles.
`PARTIAL` means that some queries failed. Counts include only observed resources.
A storage query failure can also affect backup counts.
`FAILED` means that the profile query failed or the node inventory was unavailable.
Use `-o json` or `-o yaml` for full error details when the table shows `…`.
A dash means no value is available. A zero indicates a measured value or a known empty count.

```bash
pve status --all-profiles
pve status --profiles primary,secondary
pve guest ls --profiles primary,secondary --type lxc -o json
pve check --all-profiles --strict
```

## Backup coverage audit

`pve backup audit --all-profiles --max-age 168h -o json` inspects
all guests except templates. Select guests with `--vmid`, `--type`,
`--node` or `--tag`. Use `--include-templates` to include templates.
The audit only reads PVE data. It does not create backups or change tags.

Archive status is `missing`, `stale`, `recent_candidate` or `unknown`.
Unavailable inventory cannot prove a missing backup.
Association uses guest kind and VMID within the selected profile and node.
This is candidate evidence, not proof of archive identity or application consistency.
Current configuration findings identify excluded disks, bind mounts and external devices.
They do not describe the historical configuration inside an archive.
Off-host copies and restore-test evidence remain `unknown`.
The command never associates archives across profiles by VMID alone.

Incomplete queries return nonzero and preserve observed rows.
`--strict` also fails for empty selections, missing/stale archives,
unknown timestamps and configuration exclusions.
A strict success only confirms these checks, not complete recovery.
Multi-profile output uses the same envelope as other read-only queries.

PBS snapshot coverage is not supported by `backup audit`. When a node has PBS backup storage,
the audit reports unknown coverage and an incomplete result instead of missing backups.

### Plan a cross-host restore before transfer

```bash
pve backup restore-plan local:backup/vzdump-lxc-100-example.tar.zst \
  --from source --to target --node source-node --target-node target-node \
  --target-vmid 900 --type lxc --storage local-lvm --bridge-map vmbr0=vmbr1
```

`backup restore-plan` reads the source archive configuration through the PVE API.
It checks the destination VMID, disk storage content types, declared disk sizes,
and bridges. It sums disk sizes for each destination storage. Compressed archive
size does not determine the restored disk capacity. This command does not copy,
restore, start, or reserve resources. Both profiles must be different.

Use repeated `--disk-storage rootfs=local-lvm` options to compare per-disk placements.
These overrides are planning only. Existing restore commands accept one destination
storage. Duplicate mappings and mappings for absent disks or bridges fail.
Excluded mounts and external devices require separate recovery. CPU, firmware,
EFI, TPM, and onboot settings require target compatibility checks. MAC addresses,
IP addresses, and application identity can conflict after a restore.

Failed checks return a nonzero exit status after the report. An unreadable archive
configuration or unavailable target storage/network inventory also returns nonzero.
Unknown disk sizes remain visible as unknown checks. A warning report does not prove that
the guest will boot or that its applications and external data can recover.

### Delete an exact backup archive

```bash
pve --profile source backup delete local:backup/vzdump-lxc-900-example.tar.zst --node source-node --dry-run
pve --profile source --wait backup delete local:backup/vzdump-lxc-900-example.tar.zst --node source-node
```

Deletion is permanent. The command requires confirmation with the complete volume
ID, or explicit `--yes`. It refuses protected archives, filesystem paths, patterns,
sidecar files, and PBS snapshots. It checks archive size, creation time, kind, and
VMID again after confirmation. PVE still enforces protection at deletion time.

The command sends one API deletion request. With an asynchronous response, use
`--wait` to check completion and archive absence. A synchronous response also
requires an absence check. Failed or unavailable verification reports `unknown`
and returns nonzero. Submitted tasks retain their UPID. No mutation is retried.
`--dry-run` reads metadata without confirmation or deletion.

For disposable tests, record the exact guest IDs and archive volume IDs. Delete
guests with the existing explicit guest commands. Delete recorded archives with
this command. It does not infer test ownership, prune by age, or remove arbitrary
SSH files, transfer remnants, or shared storage volumes. PVE handles archive
removal; the CLI verifies archive inventory, not independent sidecar paths.

### Configure SSH and check host capabilities

```bash
pve config ssh set lab --host pve.example --node pve-node --user root --port 22
pve config ssh set lab --identity-file ~/.ssh/id_ed25519 --known-hosts ~/.ssh/known_hosts
pve config show lab
pve --profile lab doctor --ssh
pve config ssh clear lab
```

`config ssh set NAME` changes only specified SSH fields on an existing profile.
It preserves API credentials, other profiles, and the selected profile. The first
update requires an explicit host and node binding. Empty identity-file or
known-hosts values remove that override. `config ssh clear NAME` removes only the
local SSH section. Neither command creates keys, connects to PVE, or modifies
remote authorization. Configuration files retain private permissions.

`doctor --ssh` adds SSH diagnostics to the API checks. It checks configured file
paths, API node membership, remote hostname, remote user ID, and required commands.
The probes check tools for backup transfer and container host operations. Tool
presence does not prove storage write permissions or operation success.

Doctor uses strict host-key checking and does not add hosts to known_hosts.
Establish trusted host keys separately before this check. Remote stdout, stderr,
and private key contents are not included in the diagnostic report. A wrong node
binding prevents capability probes. Missing tools or failed SSH checks return
nonzero after the structured report. `--offline --ssh` skips SSH connections.
Without `--ssh`, doctor retains its existing API and local configuration checks.

## Single files and interrupted commands

```sh
pve lxc push 203 ./release.tar.gz /tmp/release.tar.gz --verify
pve lxc pull 203 /var/log/app.log ./app.log --timeout 2m
```

Requires a running container, a bound SSH profile and container tools sh, cat,
sha256sum, mktemp, rm, ln and mv with -T support for publication. Data streams
through pct exec. Use a trusted destination directory. A private temporary file
is verified before publication. Replacement creates a new file with new metadata.
Verification is mandatory. Use --sha256 HEX to pin the expected digest. Existing
destinations require --overwrite and confirmation of the destination or --yes.
An explicit digest or destination rejection returns failed. An unconfirmed upload returns unknown.
After interruption check the destination and possible temporary files before retrying.

For long commands use text mode and explicit progress or unbuffered output
(e.g. python3 -u). JSON/YAML returns bounded output on completion. LXC exec
error_type can be timeout, canceled, connection_failed, remote_exit or unknown.
A local deadline cannot establish remote termination. Check state before retrying.

## Offline VM restore and node maintenance

```sh
pve backup copy-restore 101 --type vm --from primary --to secondary --backup-storage local --target-storage local --restore-storage local-lvm --target-node node2 --target-vmid 901 --wait
pve node maintenance node1 -o json > before.json
pve node maintenance node1 --baseline before.json
```

The VM source must be stopped, including for --archive. The CLI never powers
it off. Use a separate empty target ID and explicit guest disk storage.
Review boot firmware, network isolation and autostart manually. A stopped,
readable restored VM still reports warning. LXC remains the default.

VM workflows require the task log to identify each new archive. If the log is unavailable, verify the archive before using --archive.
Keep the complete baseline, including the final inventory count. The report covers only guests visible to the API account.

Check the first report before maintenance. Wait for active tasks, arrange a
console independent of guest networking and record startup order. After the node
returns compare the same profile/node against the saved JSON. Missing guests,
changed running states and incomplete checks return nonzero. Verify services
separately. Neither command starts guests or reboots nodes.

## Inspect an interrupted guest task

Select the original profile. Supply the expected node, guest type and ID.

```sh
pve --profile secondary operation inspect "$UPID" --node node2 --type vm --vmid 901 -o json
```

The command reads task status, task logs and current inventory. It never retries or cancels a task.
Use it for single-guest qm or vz tasks with a numeric ID.
A vzdump task also needs a matching archive log entry.
A successful task can precede a later state change. The current guest may reuse the same ID.
An absent UPID, missing guest, contradictory evidence or detected ID reuse gives `unknown`.
The CLI returns 0 for success, 1 for task failure and 5 for running or unknown results.

## Save and check a backup receipt

Save the complete JSON result. Keep the file in a trusted directory. Receipts have no signature.

```sh
pve --profile primary vm backup 101 --storage local --wait --receipt-sha256 -o json > created.json
pve --profile primary backup verify-receipt created.json --sha256
pve backup copy "$VOLID" --from primary --to secondary --target-storage local -o json > copy.json
pve --profile secondary backup verify-receipt copy.json --max-age 168h --sha256 -o json
```

Set VOLID to the exact source volume ID. You can also save the JSON result of `backup copy-restore`.
For VM and LXC backups, use `--wait` to obtain a receipt after success.
The task log must identify the archive. Without that evidence, the archive fields remain empty.
Use `--receipt-sha256` with JSON or YAML to read the full archive over SSH.
A missing digest after a successful backup returns 5 when you request this flag. Check the task before another backup.

Select the target profile explicitly for verification. The default check compares inventory metadata only.
The age limit applies to the receipt. The recorded_at field stores Unix seconds. Archive age can differ.
Use `--sha256` to detect a replacement of the same size. Both hash options require SSH bound to the archive node.
Verification supports file archives on directory storage. PBS snapshots are outside this workflow.
A historical copy identifies the source archive. Its VMID cannot establish the identity of a current guest.
A recorded restore result describes the earlier restore stage. Verify boot and applications separately.
Shared storage or profile aliases can expose the same file on multiple hosts.

## Host storage and container data

Use `node disk ls --partitions` and `node disk smart /dev/sdb` for API queries.
These commands do not modify disks. Use `storage ls` for PVE storage pools.
Select a node with `--node` if the API lists multiple nodes.

The following example assumes a stopped, unprivileged container. Replace the
paths and IDs with your values. Check the disk identity before you write.

```bash
pve doctor --ssh
pve node filesystem ls
pve node filesystem get /mnt/data/app
pve lxc idmap 201 --uid 1500 --gid 1500
pve node dir create /mnt/data/app --expect-mount /mnt/data \
  --lxc 201 --container-uid 1500 --container-gid 1500 --mode 0700 --dry-run
```

Review the preview. Repeat the last command without `--dry-run`. Then check
the directory and preview the binding.

```bash
pve node dir stat /mnt/data/app
pve lxc mountpoint add 201 --source /mnt/data/app --target /data \
  --expect-mount /mnt/data --transport ssh --dry-run
```

Review the selected slot. Repeat the add command without `--dry-run`.
Use the actual slot in these examples.

```bash
pve lxc mountpoint ls 201
pve lxc mountpoint get 201 mp0
pve lxc mountpoint check 201 mp0 --expect-mount /mnt/data \
  --container-uid 1500 --container-gid 1500
pve lxc mountpoint set 201 mp0 --read-only --expect-mount /mnt/data --transport ssh --dry-run
pve lxc mountpoint remove 201 mp0 --transport ssh --dry-run
```

- Mount lists and individual entries use the API. Host paths, ID maps and bind checks use SSH.
  The CLI sends a fixed Python 3 program over standard input. It installs no files.
  The host needs Linux procfs and findmnt. Container probes also use pct and lxc-info.
  Host writes require root over SSH. API errors never trigger an SSH fallback.
- Filesystem queries report the nearest existing parent for a missing path.
  In that case, the attributes describe the parent. The CLI rejects symlink components.
- Create only the final directory. Its parents must belong to root.
  Group and other users must have no write access to these parents.
  Use a dedicated data mount below `/mnt`, `/media` or `/srv`.
  Specify `--expect-mount` for create, set and bind add.
  Add `--expect-uuid` to check the filesystem UUID.
  Use simple paths with letters, digits, underscores, dots, plus signs or hyphens.
- Specify host `--uid` and `--gid`, or use the container IDs with `--lxc`.
  Specify all three attributes for `node dir set`. Changes apply only to the named directory.
  Create leaves a matching directory unchanged. Use set to change existing attributes.
- The binding must refer to a directory. The CLI does not change volume or device mounts.
  Add selects the lowest free slot by default. Set preserves other options.
  Use `--read-only=false` to restore write access. Remove preserves host data.
  Stop the container first. The CLI never stops or restarts it for these changes.
  The CLI checks the configuration digest before PVE applies the change.
- Confirm each write locally. Only explicit `--yes` skips confirmation.
  Check the result after a connection loss. The CLI does not repeat writes.
- **Back up bind data separately.** vzdump excludes this data even if a mount option suggests otherwise.
  Verify disk availability before automatic startup. A successful check applies only at the time of the check.
- Use `vm config set` or `lxc config set` with one `--set` per key.
  A comma stays in the value. Native `--dry-run` compares requested values with current API fields.
  It cannot guarantee server acceptance or determine when every field takes effect.

<!-- GENERATED_REFERENCE -->

## Global flags

Place global flags before the resource command. `--help` is available on every command.

| Flag | Description and default |
|---|---|
| `--config` | --config string config file path (default: "~/.config/pve/config.yaml") |
| `--profile` | --profile string profile name |
| `--api-timeout` | --api-timeout duration PVE API request timeout (default: 0s) |
| `--insecure` | --insecure skip TLS certificate verification |
| `--verbose` | --verbose enable verbose logging |

## Command reference

Generated from the registered command tree; flags may follow positional IDs.

### `pve status`

Show HomeLab status overview across nodes, guests, storage, and backups

```text
pve status
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--all-profiles` | --all-profiles query all configured profiles (read-only) |
| `--profiles` | --profiles string [ --profiles string ] profile names, comma-separated or repeatable |
| `--workers` | --workers int parallel profile queries (1-8) (default: 4) |

### `pve check`

Check HomeLab health (nodes, storage usage, optional backup coverage)

```text
pve check
```

| Flag | Description and default |
|---|---|
| `--cpu-warn` | --cpu-warn int CPU warn percent (default: 85) |
| `--memory-warn` | --memory-warn int memory warn percent (default: 90) |
| `--node` | --node string limit checks to one PVE node |
| `--storage-warn` | --storage-warn int storage usage warn threshold in percent (default: 85) |
| `--storage-fail` | --storage-fail int storage usage fail threshold in percent (default: 95) |
| `--backup-tag` | --backup-tag string check backup coverage for guests with this tag |
| `--backup-max-age` | --backup-max-age duration maximum accepted backup age for tagged guests, for example 36h (default: 0s) |
| `--strict` | --strict treat warnings as failures for the exit code |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--all-profiles` | --all-profiles query all configured profiles (read-only) |
| `--profiles` | --profiles string [ --profiles string ] profile names, comma-separated or repeatable |
| `--workers` | --workers int parallel profile queries (1-8) (default: 4) |

### `pve guest ls`

List VM/QEMU and LXC guests

```text
pve guest ls
```

| Flag | Description and default |
|---|---|
| `--name` | --name string name substring |
| `--sort` | --sort string vmid,name,node,status,memory,cpu (default: "vmid") |
| `--desc` | --desc |
| `--node` | --node string PVE node name |
| `--type` | --type string guest type: all,vm,lxc (default: "all") |
| `--status` | --status string guest status filter, for example running or stopped |
| `--tag` | --tag string [ --tag string ] filter guests by tag, repeatable |
| `--tag-match` | --tag-match string tag match mode: all,any (default: "all") |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--all-profiles` | --all-profiles query all configured profiles (read-only) |
| `--profiles` | --profiles string [ --profiles string ] profile names, comma-separated or repeatable |
| `--workers` | --workers int parallel profile queries (1-8) (default: 4) |

### `pve guest get`

Show VM/QEMU or LXC guest details

```text
pve guest get VMID
```

| Flag | Description and default |
|---|---|
| `--name` | --name string exact name, including numeric names |
| `--node` | --node string PVE node name |
| `--type` | --type string guest type: auto,vm,lxc (default: "auto") |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve guest start`

Start matching guests in bulk

```text
pve guest start
```

| Flag | Description and default |
|---|---|
| `--node` | --node string limit to one PVE node |
| `--type` | --type string guest type: all,vm,lxc (default: "all") |
| `--status` | --status string guest status filter, for example running or stopped |
| `--tag` | --tag string [ --tag string ] filter guests by tag, repeatable |
| `--tag-match` | --tag-match string tag match mode: all,any (default: "all") |
| `--max-targets` | --max-targets int maximum selected guests (default: 20) |
| `--jobs` | --jobs int number of guests to operate on concurrently (default: 2) |
| `--dry-run` | --dry-run show the guests that would be affected and exit |
| `--yes` | --yes skip local bulk confirmation |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve guest shutdown`

Shutdown matching guests in bulk

```text
pve guest shutdown
```

| Flag | Description and default |
|---|---|
| `--node` | --node string limit to one PVE node |
| `--type` | --type string guest type: all,vm,lxc (default: "all") |
| `--status` | --status string guest status filter, for example running or stopped |
| `--tag` | --tag string [ --tag string ] filter guests by tag, repeatable |
| `--tag-match` | --tag-match string tag match mode: all,any (default: "all") |
| `--max-targets` | --max-targets int maximum selected guests (default: 20) |
| `--jobs` | --jobs int number of guests to operate on concurrently (default: 2) |
| `--dry-run` | --dry-run show the guests that would be affected and exit |
| `--yes` | --yes skip local bulk confirmation |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve guest reboot`

Reboot matching guests in bulk

```text
pve guest reboot
```

| Flag | Description and default |
|---|---|
| `--node` | --node string limit to one PVE node |
| `--type` | --type string guest type: all,vm,lxc (default: "all") |
| `--status` | --status string guest status filter, for example running or stopped |
| `--tag` | --tag string [ --tag string ] filter guests by tag, repeatable |
| `--tag-match` | --tag-match string tag match mode: all,any (default: "all") |
| `--max-targets` | --max-targets int maximum selected guests (default: 20) |
| `--jobs` | --jobs int number of guests to operate on concurrently (default: 2) |
| `--dry-run` | --dry-run show the guests that would be affected and exit |
| `--yes` | --yes skip local bulk confirmation |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve guest stop`

Stop matching guests in bulk

```text
pve guest stop
```

| Flag | Description and default |
|---|---|
| `--node` | --node string limit to one PVE node |
| `--type` | --type string guest type: all,vm,lxc (default: "all") |
| `--status` | --status string guest status filter, for example running or stopped |
| `--tag` | --tag string [ --tag string ] filter guests by tag, repeatable |
| `--tag-match` | --tag-match string tag match mode: all,any (default: "all") |
| `--max-targets` | --max-targets int maximum selected guests (default: 20) |
| `--jobs` | --jobs int number of guests to operate on concurrently (default: 2) |
| `--dry-run` | --dry-run show the guests that would be affected and exit |
| `--yes` | --yes skip local bulk confirmation |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve vm ls`

List virtual machines

```text
pve vm ls
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--name` | --name string case-insensitive name substring |
| `--status` | --status string guest status |
| `--sort` | --sort string vmid,name,node,status,memory,cpu (default: "vmid") |
| `--desc` | --desc sort descending; missing metrics remain last |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve vm get`

Show guest details

```text
pve vm get VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm start`

Start a guest

```text
pve vm start VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm shutdown`

Shutdown a guest gracefully

```text
pve vm shutdown VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm reboot`

Reboot a guest

```text
pve vm reboot VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm stop`

Stop a guest immediately

```text
pve vm stop VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm agent ping`

Check that the guest agent answers

```text
pve vm agent ping VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm agent network`

Show network interfaces reported by the guest agent

```text
pve vm agent network VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm agent exec`

Run executable+argv inside the guest via the agent

```text
pve vm agent exec VMID -- COMMAND [ARG...]
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--input` | --input string stdin data passed to the command |
| `--timeout` | --timeout duration how long to wait for the command to exit (default: 0s) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve vm create`

Create a stopped VM with optional installer ISO

```text
pve vm create VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string |
| `--storage` | --storage string **Required.** |
| `--disk-size` | --disk-size string (default: "32G") |
| `--memory` | --memory int (default: 1024) |
| `--cores` | --cores int (default: 1) |
| `--bridge` | --bridge string (default: "vmbr0") |
| `--iso` | --iso string |
| `--onboot` | --onboot |

### `pve vm disk ls`

List attached and unused disks

```text
pve vm disk ls VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm disk add`

Allocate and attach a new disk

```text
pve vm disk add VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--slot` | --slot string **Required.** |
| `--storage` | --storage string **Required.** |
| `--size` | --size string **Required.** |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm disk remove`

Detach a disk while retaining its volume

```text
pve vm disk remove VMID SLOT
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--yes` | --yes skip local confirmation |

### `pve vm disk delete`

Destroy an explicitly unused disk volume

```text
pve vm disk delete VMID SLOT
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--yes` | --yes skip local confirmation |

### `pve vm config get`

Read native PVE configuration (credentials redacted)

```text
pve vm config get VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm config set`

Set native PVE configuration

```text
pve vm config set VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--dry-run` | --dry-run preview changes without writing |
| `--set` | --set string [ --set string ] repeatable key=value |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm cloud-init get`

Show cloud-init settings

```text
pve vm cloud-init get VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm cloud-init set`

Update cloud-init settings

```text
pve vm cloud-init set VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--user` | --user string cloud-init user (ciuser) |
| `--password-env` | --password-env string environment variable holding the cloud-init password; never pass passwords as flags |
| `--ssh-key-file` | --ssh-key-file string file with public SSH keys (sshkeys) |
| `--nameserver` | --nameserver string DNS server (nameserver) |
| `--searchdomain` | --searchdomain string DNS search domain (searchdomain) |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--ipconfig0` | --ipconfig0 string ipconfig0 value, for example ip=dhcp |
| `--ipconfig1` | --ipconfig1 string ipconfig1 value |
| `--ipconfig2` | --ipconfig2 string ipconfig2 value |
| `--ipconfig3` | --ipconfig3 string ipconfig3 value |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm cloud-init regenerate`

Regenerate the cloud-init image so the next boot picks up pending changes

```text
pve vm cloud-init regenerate VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm resize`

Resize a guest disk

```text
pve vm resize VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--disk` | --disk string disk identifier **Required.** |
| `--size` | --size string new size or increment, for example +20G **Required.** |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm migrate`

Migrate a guest to another node (cross-profile: see the plan/remote/check subcommands)

```text
pve vm migrate VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string source PVE node name |
| `--target` | --target string target PVE node name |
| `--online` | --online request online migration |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm clone`

Clone a guest

```text
pve vm clone SOURCE_VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string source PVE node name |
| `--newid` | --newid int new VMID/CTID; omitted means automatic NextID (default: 0) |
| `--target` | --target string target PVE node name **Required.** |
| `--storage` | --storage string target storage |
| `--full` | --full perform a full clone |
| `--pool` | --pool string target resource pool |
| `--snapname` | --snapname string snapshot name to clone from |
| `--description` | --description string description for the cloned guest |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string name for the cloned VM **Required.** |
| `--format` | --format string target disk format |

### `pve vm snapshot ls`

List snapshots

```text
pve vm snapshot ls VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm snapshot create`

Create a snapshot

```text
pve vm snapshot create VMID SNAPNAME
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |

### `pve vm snapshot delete`

Delete a snapshot

```text
pve vm snapshot delete VMID SNAPNAME
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string table,json,yaml |
| `--node` | --node string PVE node name |
| `--dry-run` | --dry-run preview with zero mutation requests |
| `--yes` | --yes skip local snapshot delete confirmation |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |

### `pve vm snapshot rollback`

Rollback to a snapshot

```text
pve vm snapshot rollback VMID SNAPNAME
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string table,json,yaml |
| `--node` | --node string PVE node name |
| `--dry-run` | --dry-run preview with zero mutation requests |
| `--yes` | --yes skip local rollback confirmation |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |

### `pve vm backup`

Create a backup for a guest

```text
pve vm backup VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--storage` | --storage string backup storage name **Required.** |
| `--mode` | --mode string backup mode: snapshot,suspend,stop (default: "snapshot") |
| `--compress` | --compress string compression: zstd,lzo,gzip,none (default: "zstd") |
| `--notes-template` | --notes-template string backup notes template |
| `--bwlimit` | --bwlimit uint bandwidth limit in KiB/s (default: 0) |
| `--protected` | --protected protect the backup from pruning |
| `--receipt-sha256` | --receipt-sha256 record the archive SHA-256 over SSH after --wait |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve vm restore`

Restore a backup archive into a new, non-existing guest (preflighted)

```text
pve vm restore ARCHIVE
```

| Flag | Description and default |
|---|---|
| `--node` | --node string target PVE node name **Required.** |
| `--vmid` | --vmid int new VMID/CTID; it must not exist yet **Required.** |
| `--storage` | --storage string target storage for guest disks |
| `--bridge-map` | --bridge-map string [ --bridge-map string ] repeatable source=target bridge rewrite applied after the restore (--wait) |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve vm delete`

Delete a guest

```text
pve vm delete VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--yes` | --yes skip local delete confirmation |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc ls`

List containers

```text
pve lxc ls
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--name` | --name string case-insensitive name substring |
| `--status` | --status string guest status |
| `--sort` | --sort string vmid,name,node,status,memory,cpu (default: "vmid") |
| `--desc` | --desc sort descending; missing metrics remain last |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve lxc get`

Show guest details

```text
pve lxc get VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc start`

Start a guest

```text
pve lxc start VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc shutdown`

Shutdown a guest gracefully

```text
pve lxc shutdown VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc reboot`

Reboot a guest

```text
pve lxc reboot VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc stop`

Stop a guest immediately

```text
pve lxc stop VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc template download`

Download a system template

```text
pve lxc template download NAME
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--storage` | --storage string **Required.** |

### `pve lxc template ls`

List available or downloaded system templates

```text
pve lxc template ls
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node **Required.** |
| `--storage` | --storage string storage for downloaded templates |
| `--available` | --available query downloadable index |
| `--section` | --section string (default: "system") |
| `--name` | --name string name substring |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve lxc create`

Create a stopped system container

```text
pve lxc create CTID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--template` | --template string **Required.** |
| `--rootfs` | --rootfs string **Required.** |
| `--hostname` | --hostname string |
| `--memory` | --memory int (default: 1024) |
| `--cores` | --cores int (default: 1) |
| `--swap` | --swap int (default: 512) |
| `--net0` | --net0 string |
| `--unprivileged` | --unprivileged |
| `--ssh-key-file` | --ssh-key-file string |
| `--password-env` | --password-env string |

### `pve lxc net set`

Safely update one LXC network device attribute-wise

```text
pve lxc net set VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--device` | --device string network device slot (net0, net1, ...) **Required.** |
| `--bridge` | --bridge string set bridge= attribute after verifying it exists on the node |
| `--iface` | --iface string set name= attribute (interface name inside the container) |
| `--ip` | --ip string set ip= attribute (dhcp or CIDR) |
| `--gw` | --gw string set gw= attribute (gateway address) |
| `--tag` | --tag string set tag= attribute (VLAN tag) |
| `--rate` | --rate string set rate= attribute (MB/s limit) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc exec`

Run a command inside an LXC container via the host SSH transport

```text
pve lxc exec VMID -- COMMAND [ARGS...]
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--stdin` | --stdin forward standard input to the container command |
| `--timeout` | --timeout duration terminate the command after this duration (default: 0s) |

### `pve lxc push`

Transfer one file with SHA-256 verification

```text
pve lxc push VMID LOCAL REMOTE
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--verify` | --verify verify file integrity |
| `--sha256` | --sha256 string expected SHA-256 |
| `--overwrite` | --overwrite allow replacement |
| `--yes` | --yes skip replacement confirmation |
| `--timeout` | --timeout duration transfer deadline (default: 0s) |

### `pve lxc pull`

Transfer one file with SHA-256 verification

```text
pve lxc pull VMID REMOTE LOCAL
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--verify` | --verify verify file integrity |
| `--sha256` | --sha256 string expected SHA-256 |
| `--overwrite` | --overwrite allow replacement |
| `--yes` | --yes skip replacement confirmation |
| `--timeout` | --timeout duration transfer deadline (default: 0s) |

### `pve lxc mountpoint ls`

Inspect LXC mounts via API

```text
pve lxc mountpoint ls VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc mountpoint get`

Inspect LXC mounts via API

```text
pve lxc mountpoint get VMID SLOT
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve lxc mountpoint check`

Check backup coverage and verify host paths and active bindings over SSH

```text
pve lxc mountpoint check VMID [SLOT]
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--expect-mount` | --expect-mount string required filesystem mount point for writes |
| `--expect-uuid` | --expect-uuid string expected filesystem UUID |
| `--container-uid` | --container-uid int UID inside the container (default: -1) |
| `--container-gid` | --container-gid int GID inside the container (default: -1) |

### `pve lxc mountpoint add`

add a directory binding on a stopped container via SSH

```text
pve lxc mountpoint add VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--dry-run` | --dry-run preview only |
| `--yes` | --yes skip local confirmation |
| `--transport` | --transport string specify ssh for bind changes **Required.** |
| `--slot` | --slot string mpN (default: first free slot) |
| `--expect-mount` | --expect-mount string required filesystem mount point for writes |
| `--expect-uuid` | --expect-uuid string expected filesystem UUID |
| `--source` | --source string host directory **Required.** |
| `--target` | --target string absolute container path **Required.** |
| `--read-only` | --read-only mount read-only |
| `--backup` | --backup only false is valid for a bind mount |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc mountpoint set`

set a directory binding on a stopped container via SSH

```text
pve lxc mountpoint set VMID SLOT
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--dry-run` | --dry-run preview only |
| `--yes` | --yes skip local confirmation |
| `--transport` | --transport string specify ssh for bind changes **Required.** |
| `--expect-mount` | --expect-mount string required filesystem mount point for writes |
| `--expect-uuid` | --expect-uuid string expected filesystem UUID |
| `--source` | --source string host directory |
| `--target` | --target string absolute container path |
| `--read-only` | --read-only mount read-only |
| `--backup` | --backup only false is valid for a bind mount |

### `pve lxc mountpoint remove`

remove a directory binding on a stopped container via SSH

```text
pve lxc mountpoint remove VMID SLOT
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--dry-run` | --dry-run preview only |
| `--yes` | --yes skip local confirmation |
| `--transport` | --transport string specify ssh for bind changes **Required.** |

### `pve lxc idmap`

Inspect configured and live container ID mappings over SSH

```text
pve lxc idmap VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--uid` | --uid int (default: -1) |
| `--gid` | --gid int (default: -1) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc mount`

Mount a stopped container's rootfs on the host (emergency maintenance)

```text
pve lxc mount VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc unmount`

Release a mounted container rootfs on the host

```text
pve lxc unmount VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc config get`

Read native PVE configuration (credentials redacted)

```text
pve lxc config get VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc config set`

Set native PVE configuration

```text
pve lxc config set VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--dry-run` | --dry-run preview changes without writing |
| `--set` | --set string [ --set string ] repeatable key=value |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc resize`

Resize a guest disk

```text
pve lxc resize VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--disk` | --disk string disk identifier **Required.** |
| `--size` | --size string new size or increment, for example +20G **Required.** |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc migrate plan`

Read-only cross-profile migration preflight (no mutations)

```text
pve lxc migrate plan VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--from` | --from string source profile name (defaults to the current profile) |
| `--to` | --to string target profile name **Required.** |
| `--target-node` | --target-node string target PVE node name **Required.** |
| `--target-vmid` | --target-vmid int target VMID (defaults to the source VMID) (default: 0) |
| `--storage-map` | --storage-map string [ --storage-map string ] repeatable source=target storage mapping |
| `--bridge-map` | --bridge-map string [ --bridge-map string ] repeatable source=target bridge mapping |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc migrate remote`

Migrate a container to an independent PVE host (experimental upstream feature)

```text
pve lxc migrate remote VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--from` | --from string source profile name (defaults to the current profile) |
| `--to` | --to string target profile name **Required.** |
| `--target-node` | --target-node string target PVE node name **Required.** |
| `--target-vmid` | --target-vmid int target VMID (defaults to the source VMID) (default: 0) |
| `--storage-map` | --storage-map string [ --storage-map string ] repeatable source=target storage mapping |
| `--bridge-map` | --bridge-map string [ --bridge-map string ] repeatable source=target bridge mapping |
| `--target-fingerprint` | --target-fingerprint string SHA256 fingerprint of the target API certificate for TLS verification |
| `--bwlimit` | --bwlimit uint migration bandwidth limit in KiB/s (default: 0) |
| `--online` | --online request online migration (default is offline) |
| `--yes` | --yes confirm the migration and the credential transfer to the source PVE |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc migrate check`

Validate both sides after a cross-profile migration (read-only)

```text
pve lxc migrate check TARGET-VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--from` | --from string source profile name (defaults to the current profile) |
| `--to` | --to string target profile name **Required.** |
| `--target-node` | --target-node string target PVE node name |
| `--source-vmid` | --source-vmid int source VMID (defaults to the target VMID) (default: 0) |

### `pve lxc clone`

Clone a guest

```text
pve lxc clone SOURCE_VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string source PVE node name |
| `--newid` | --newid int new VMID/CTID; omitted means automatic NextID (default: 0) |
| `--target` | --target string target PVE node name **Required.** |
| `--storage` | --storage string target storage |
| `--full` | --full perform a full clone |
| `--pool` | --pool string target resource pool |
| `--snapname` | --snapname string snapshot name to clone from |
| `--description` | --description string description for the cloned guest |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--hostname` | --hostname string hostname for the cloned container **Required.** |

### `pve lxc snapshot ls`

List snapshots

```text
pve lxc snapshot ls VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc snapshot create`

Create a snapshot

```text
pve lxc snapshot create VMID SNAPNAME
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string table,json,yaml |
| `--node` | --node string PVE node name |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |

### `pve lxc snapshot delete`

Delete a snapshot

```text
pve lxc snapshot delete VMID SNAPNAME
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string table,json,yaml |
| `--node` | --node string PVE node name |
| `--dry-run` | --dry-run preview with zero mutation requests |
| `--yes` | --yes skip local snapshot delete confirmation |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |

### `pve lxc snapshot rollback`

Rollback to a snapshot

```text
pve lxc snapshot rollback VMID SNAPNAME
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string table,json,yaml |
| `--node` | --node string PVE node name |
| `--dry-run` | --dry-run preview with zero mutation requests |
| `--yes` | --yes skip local rollback confirmation |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |

### `pve lxc backup`

Create a backup for a guest

```text
pve lxc backup VMID
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--storage` | --storage string backup storage name **Required.** |
| `--mode` | --mode string backup mode: snapshot,suspend,stop (default: "snapshot") |
| `--compress` | --compress string compression: zstd,lzo,gzip,none (default: "zstd") |
| `--notes-template` | --notes-template string backup notes template |
| `--bwlimit` | --bwlimit uint bandwidth limit in KiB/s (default: 0) |
| `--protected` | --protected protect the backup from pruning |
| `--receipt-sha256` | --receipt-sha256 record the archive SHA-256 over SSH after --wait |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--name` | --name string exact guest name (including numeric names) |

### `pve lxc restore`

Restore a backup archive into a new, non-existing guest (preflighted)

```text
pve lxc restore ARCHIVE
```

| Flag | Description and default |
|---|---|
| `--node` | --node string target PVE node name **Required.** |
| `--vmid` | --vmid int new VMID/CTID; it must not exist yet **Required.** |
| `--storage` | --storage string target storage for guest disks |
| `--bridge-map` | --bridge-map string [ --bridge-map string ] repeatable source=target bridge rewrite applied after the restore (--wait) |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve lxc delete`

Delete a guest

```text
pve lxc delete VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string PVE node name |
| `--yes` | --yes skip local delete confirmation |
| `--wait` | --wait wait for async task completion |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--name` | --name string exact guest name (including numeric names) |

### `pve node dir stat`

Inspect a path over SSH

```text
pve node dir stat PATH
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve node dir create`

create directory attributes over SSH without recursion

```text
pve node dir create PATH
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--expect-mount` | --expect-mount string required filesystem mount point for writes |
| `--expect-uuid` | --expect-uuid string expected filesystem UUID |
| `--dry-run` | --dry-run preview only |
| `--yes` | --yes skip local confirmation |
| `--container-uid` | --container-uid int UID inside the container (default: -1) |
| `--container-gid` | --container-gid int GID inside the container (default: -1) |
| `--mode` | --mode string octal permissions **Required.** |
| `--uid` | --uid int host UID (default: -1) |
| `--gid` | --gid int host GID (default: -1) |
| `--lxc` | --lxc string map IDs for this container |

### `pve node dir set`

set directory attributes over SSH without recursion

```text
pve node dir set PATH
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--expect-mount` | --expect-mount string required filesystem mount point for writes |
| `--expect-uuid` | --expect-uuid string expected filesystem UUID |
| `--dry-run` | --dry-run preview only |
| `--yes` | --yes skip local confirmation |
| `--container-uid` | --container-uid int UID inside the container (default: -1) |
| `--container-gid` | --container-gid int GID inside the container (default: -1) |
| `--mode` | --mode string octal permissions **Required.** |
| `--uid` | --uid int host UID (default: -1) |
| `--gid` | --gid int host GID (default: -1) |
| `--lxc` | --lxc string map IDs for this container |

### `pve node disk ls`

List physical disks via API

```text
pve node disk ls
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--partitions` | --partitions include partitions |

### `pve node disk smart`

Read disk SMART data via API

```text
pve node disk smart DEVICE
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve node filesystem ls`

List mounted filesystems over SSH

```text
pve node filesystem ls
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve node filesystem get`

Locate a path or its nearest existing parent over SSH

```text
pve node filesystem get PATH
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve node maintenance`

Check maintenance risks and compare recovery with a baseline

```text
pve node maintenance NODE
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--baseline` | --baseline string previous maintenance JSON report |

### `pve node reboot`

reboot a node after explicit confirmation

```text
pve node reboot NODE
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--yes` | --yes skip local node-name confirmation |

### `pve node shutdown`

shutdown a node after explicit confirmation

```text
pve node shutdown NODE
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--yes` | --yes skip local node-name confirmation |

### `pve node ls`

List nodes

```text
pve node ls
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve node get`

Show node details

```text
pve node get NODE
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve operation inspect`

Compare a guest task with current inventory without retrying it

```text
pve operation inspect [UPID]
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--node` | --node string expected task node **Required.** |
| `--type` | --type string vm or lxc **Required.** |
| `--vmid` | --vmid int expected guest ID **Required.** |

### `pve task ls`

List recent tasks across nodes

```text
pve task ls
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--type` | --type string filter by task type, for example vzdump |
| `--status` | --status string filter by task status: running,ok,error |
| `--limit` | --limit int show only the N most recent tasks (default: 0) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--all-profiles` | --all-profiles query all configured profiles (read-only) |
| `--profiles` | --profiles string [ --profiles string ] profile names, comma-separated or repeatable |
| `--workers` | --workers int parallel profile queries (1-8) (default: 4) |

### `pve task get`

Show task status

```text
pve task get UPID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve task log`

Show task log output

```text
pve task log UPID
```

| Flag | Description and default |
|---|---|
| `--tail` | --tail int show only the last N log lines (default: 0) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve task wait`

Wait for a task to complete

```text
pve task wait UPID
```

| Flag | Description and default |
|---|---|
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve task cancel`

Request cancellation of a running task

```text
pve task cancel UPID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--yes` | --yes skip local confirmation |

### `pve storage ls`

List storage status

```text
pve storage ls
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--content` | --content string filter by content type, for example backup or iso |
| `--type` | --type string filter by storage type, for example dir or lvmthin |
| `--active` | --active show only active storages |
| `--enabled` | --enabled show only enabled storages |
| `--sort` | --sort string name,node,used-percent,total |
| `--desc` | --desc |
| `--min-used-percent` | --min-used-percent float minimum known usage percent (default: 0) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve storage usage`

Show storage usage across nodes

```text
pve storage usage
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--content` | --content string filter by content type, for example backup or iso |
| `--type` | --type string filter by storage type, for example dir or lvmthin |
| `--active` | --active show only active storages |
| `--enabled` | --enabled show only enabled storages |
| `--sort` | --sort string name,node,used-percent,total |
| `--desc` | --desc |
| `--min-used-percent` | --min-used-percent float minimum known usage percent (default: 0) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--all-profiles` | --all-profiles query all configured profiles (read-only) |
| `--profiles` | --profiles string [ --profiles string ] profile names, comma-separated or repeatable |
| `--workers` | --workers int parallel profile queries (1-8) (default: 4) |

### `pve storage get`

Show storage status on a node

```text
pve storage get STORAGE
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name **Required.** |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve storage content ls`

List content on a storage

```text
pve storage content ls
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name **Required.** |
| `--storage` | --storage string storage name **Required.** |
| `--content` | --content string filter by content type, for example backup or iso |
| `--vmid` | --vmid int filter by VMID/CTID (default: 0) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve backup ls`

List backup files on a storage

```text
pve backup ls
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name **Required.** |
| `--storage` | --storage string backup storage name **Required.** |
| `--vmid` | --vmid int filter by VMID/CTID (default: 0) |
| `--type` | --type string backup type: all,vm,lxc (default: "all") |
| `--latest` | --latest show only latest backup per guest |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve backup audit`

Audit guest backup freshness and current configuration exclusions (read-only)

```text
pve backup audit
```

| Flag | Description and default |
|---|---|
| `--node` | --node string |
| `--type` | --type string all,vm,lxc (default: "all") |
| `--vmid` | --vmid int [ --vmid int ] selected guest IDs, repeatable |
| `--tag` | --tag string [ --tag string ] require all selected tags |
| `--include-templates` | --include-templates include guest templates |
| `--max-age` | --max-age duration maximum archive age (default: 168h0m0s) |
| `--strict` | --strict exit nonzero unless selected guests have recent archives without configuration exclusions |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--all-profiles` | --all-profiles query all configured profiles (read-only) |
| `--profiles` | --profiles string [ --profiles string ] profile names, comma-separated or repeatable |
| `--workers` | --workers int parallel profile queries (1-8) (default: 4) |

### `pve backup verify-receipt`

Check a saved backup result against the selected profile

```text
pve backup verify-receipt RESULT.json
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--sha256` | --sha256 compare the recorded hash with the archive over SSH |
| `--max-age` | --max-age duration reject older receipts (default: 0s) |

### `pve backup delete`

Delete one exact unprotected vzdump archive

```text
pve backup delete ARCHIVE
```

| Flag | Description and default |
|---|---|
| `--node` | --node string **Required.** |
| `--yes` | --yes skip archive confirmation |
| `--wait` | --wait wait for asynchronous deletion and verify absence |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |
| `--dry-run` | --dry-run inspect without deleting or prompting |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve backup restore-plan`

Inspect an archive and a separate destination before transfer (read-only)

```text
pve backup restore-plan ARCHIVE
```

| Flag | Description and default |
|---|---|
| `--from` | --from string source profile (default: selected profile) |
| `--to` | --to string destination profile **Required.** |
| `--node` | --node string source node **Required.** |
| `--target-node` | --target-node string **Required.** |
| `--target-vmid` | --target-vmid int **Required.** |
| `--type` | --type string vm or lxc **Required.** |
| `--storage` | --storage string destination disk storage |
| `--disk-storage` | --disk-storage string [ --disk-storage string ] planning-only disk=storage override |
| `--bridge-map` | --bridge-map string [ --bridge-map string ] source=target bridge mapping |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve backup copy`

Copy a backup archive to another PVE host (dir storages, SSH transport)

```text
pve backup copy VOLID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--from` | --from string source profile name **Required.** |
| `--to` | --to string target profile name **Required.** |
| `--target-storage` | --target-storage string target dir storage name **Required.** |
| `--node` | --node string source PVE node name (defaults to API resolution from the archive's storage listing) |

### `pve backup copy-restore`

Backup, copy, verify, restore and post-check a guest on another PVE host

```text
pve backup copy-restore VMID
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--type` | --type string lxc or offline vm (default: "lxc") |
| `--from` | --from string source profile name **Required.** |
| `--to` | --to string target profile name **Required.** |
| `--backup-storage` | --backup-storage string source dir storage for the backup stage |
| `--archive` | --archive string existing source archive volid; skips the backup stage (resume) |
| `--target-storage` | --target-storage string target dir storage name **Required.** |
| `--restore-storage` | --restore-storage string target guest disk storage (default: PVE default storage) |
| `--target-node` | --target-node string target PVE node name **Required.** |
| `--target-vmid` | --target-vmid int target VMID (defaults to the source VMID) (default: 0) |
| `--node` | --node string source PVE node name (defaults to the source guest's API-resolved node) |
| `--bridge-map` | --bridge-map string [ --bridge-map string ] repeatable source=target bridge rewrite applied after the restore |
| `--wait` | --wait wait for async task completion (required for the pipeline) **Required.** |
| `--wait-timeout` | --wait-timeout duration task wait timeout (default: 0s) |

### `pve network ls`

List network interfaces

```text
pve network ls
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name |
| `--type` | --type string filter by interface type, for example bridge, bond, or vlan |
| `--active` | --active show only active interfaces |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve network get`

Show network interface details

```text
pve network get IFACE
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name **Required.** |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve firewall status`

Show whether the firewall is enabled for a scope

```text
pve firewall status
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name; required for --scope node, located automatically for vm and lxc |
| `--scope` | --scope string firewall scope: node,vm,lxc (default: "node") |
| `--vmid` | --vmid int VMID/CTID; required when --scope is vm or lxc (default: 0) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve firewall ls`

List firewall rules for a scope

```text
pve firewall ls
```

| Flag | Description and default |
|---|---|
| `--node` | --node string PVE node name; required for --scope node, located automatically for vm and lxc |
| `--scope` | --scope string firewall scope: node,vm,lxc (default: "node") |
| `--vmid` | --vmid int VMID/CTID; required when --scope is vm or lxc (default: 0) |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve config ls`

List profile names and endpoints

```text
pve config ls
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve config show`

Show the current or named profile, or all profiles

```text
pve config show [NAME]
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |
| `--all` | --all show all profiles |

### `pve config add`

Interactively add a profile

```text
pve config add
```

### `pve config set`

Create or replace a profile

```text
pve config set NAME
```

| Flag | Description and default |
|---|---|
| `--endpoint` | --endpoint string PVE API endpoint, for example https://pve.lan:8006/api2/json |
| `--token-id` | --token-id string PVE API token id, for example automation@pve!pve |
| `--token-secret-file` | --token-secret-file string private credential file |
| `--token-secret-stdin` | --token-secret-stdin read token from stdin and store in a private file |
| `--token-secret-env` | --token-secret-env string environment variable containing the PVE API token secret |
| `--insecure` | --insecure skip TLS certificate verification for this profile |
| `--timeout` | --timeout string PVE API request timeout for this profile (default: "30s") |
| `--default-output` | --default-output string default output format: table,json,yaml (default: "table") |

### `pve config use`

Select the current profile

```text
pve config use NAME
```

### `pve config ssh set`

Set or update SSH fields on an existing profile

```text
pve config ssh set NAME
```

| Flag | Description and default |
|---|---|
| `--host` | --host string SSH hostname or address |
| `--node` | --node string PVE node served by this SSH host |
| `--user` | --user string SSH user (default: root) |
| `--port` | --port int SSH port (default: 22) (default: 0) |
| `--identity-file` | --identity-file string existing private key path; empty clears the override |
| `--known-hosts` | --known-hosts string known_hosts path; empty uses OpenSSH defaults |

### `pve config ssh clear`

Remove the local SSH section from an existing profile

```text
pve config ssh clear NAME
```

### `pve doctor`

Diagnose pve config and Proxmox API connectivity

```text
pve doctor
```

| Flag | Description and default |
|---|---|
| `--ssh` | --ssh run read-only SSH node and tool probes with strict host-key checking |
| `--offline` | --offline check local config only without connecting to Proxmox VE |
| `--node` | --node string verify that a node exists during online checks |
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve version`

Show pve build and runtime version information

```text
pve version
```

| Flag | Description and default |
|---|---|
| `--output`, `-o` | --output string, -o string output format: table,json,yaml |

### `pve completion bash`

Print bash completions

```text
pve completion bash
```

### `pve completion zsh`

Print zsh completions

```text
pve completion zsh
```

### `pve completion fish`

Print fish completions

```text
pve completion fish
```
