# pve v3 features

[中文](features-zh.md)

A resource-oriented, single-binary Proxmox VE CLI for a personal HomeLab.
See [usage](../usage.md) for every command, flag, default and argument, and
[output schema](../output-schema.md) for the JSON/YAML contract.

- The [pve-cli skill](../../skills/pve-cli/SKILL.md) covers installation, version checks, command selection and task verification.

- Completed tasks with a PVE warning count retain the warning and count as successful.

- Verified LXC push/pull with explicit replacement. SSH setup hints and distinct interruption errors.
- Uploads distinguish explicit destination or digest rejection from uncertain delivery.

- Offline VM copy-restore and read-only node maintenance with JSON baseline comparison.
- VM workflows check the task log and reserve space in the estimate for the archive. Maintenance checks validate baseline guest counts.

- Read-only `operation inspect` reports guest task history and current state separately. Unknown outcomes return exit code 5.
- Save receipts for completed backups, copies and copy-restore workflows. Use `--receipt-sha256` for a new backup.
- `backup verify-receipt` checks the selected target inventory. Use `--max-age` to limit receipt age and `--sha256` to check content.
  A matching digest cannot prove physical independence or application recovery.

## Host storage and LXC bindings

- Repeat `--set` for each key. VM and LXC configuration values retain commas. Use `--dry-run` to preview changes.
- Read physical disks, partitions and SMART data via API. Locate host filesystems and inspect free space over SSH.
- Create or update a single data directory with explicit mount and identity checks.
- Inspect LXC ID ranges. Map container IDs to host ownership. Check live bindings and backup exclusions. Backup audits also recognize explicit `volume=/path` sources.
- Use `lxc mountpoint` for stopped-container bind changes over explicit SSH. Preview, confirm and verify each change.
- Check host prerequisites with `doctor --ssh`. The probe does not test write access.

## Independent HomeLab hosts

- Read-only status, checks, guest lists, storage usage, tasks, and backup audits
  support multiple profiles with bounded concurrency and explicit partial results.
- `backup audit` reports missing or stale archive candidates and excluded disks,
  host paths, or devices. Identity, off-host copies, and restore evidence remain unknown.
  PBS snapshot coverage is unsupported and produces an incomplete result.
- `backup restore-plan` reads archive configuration before transfer. It checks
  declared disk capacity, storage placement, bridges, and external dependencies.
  Capacity uses exact arithmetic. Unreadable inventories cause a nonzero exit.
  Per-disk placement is planning only.
- `backup delete` removes one exact unprotected vzdump archive. It provides
  preview, confirmation, a metadata recheck, and absence verification.
- `config ssh set/clear` updates SSH settings independently. `doctor --ssh` checks
  node binding, connectivity, and required host tools without remote mutations.

## CLI and profiles

- `pve` executable; `github.com/lz-wang/pve-cli/v3` Go module; urfave/cli/v3.
- Dashboard, Guests, Infrastructure and Local help groups.
- CLI messages use English in all locales. User input and external data retain their original language.
- `config ls` and `config show` default to tables. Both support explicit JSON and YAML output without interactive setup.
- Per-command table/JSON/YAML results on stdout; progress and UPIDs on stderr.
- Bulk tables show the selection count or outcome counts before individual guests. Empty top-level JSON lists return `[]`.
- Tables adapt to terminal width. Long UPIDs, volume IDs, and paths stay intact.
  Set `NO_COLOR=1` to disable color. Pipes and files use plain text.
- Multi-profile tables combine rows by resource. Checks list problems first.
  Backup audits show common limitations once and identify excluded disks per guest.
  Task lists show UTC times and warning counts.
- LXC lists and details show live CPU and memory usage. Tables distinguish
  missing metrics and unknown storage capacity from measured zeros.
- Global config/profile, API timeout, TLS and verbose controls; local task waits.
- `config ls/show/add/set/use`, guided setup, hidden token input, current-profile
  selection, separate credential files and environment references. Config show
  prints references and an absolute path without resolving secret values.
- Strict YAML schema; exactly one token source; Unix private credential files
  owned by the user; atomic writes and private managed directories.
- Bash, Zsh and Fish static command/flag/enum completion and read-only dynamic
  node, storage and VMID candidates, with bounded timeout and silent fallback.

## Guest inspection and lifecycle

- `vm/lxc ls/get` and aggregate `guest ls/get` with exact ID/name resolution,
  explicit numeric names, ambiguity reporting and complete inventory checks.
- `lxc net set` attribute-wise network updates preserving unspecified
  attributes, with bridge existence checks and digest conflict detection.
- `lxc exec` container command execution through the optional host SSH
  transport (`pct exec`): stream passthrough in text mode, bounded JSON
  results with truncation markers, preserved remote exit codes and distinct
  SSH connection failures.
- Cross-profile LXC migration between independent PVE hosts: read-only
  preflight across eight dimensions with honest `unknown` for unobservable
  facts, native `remote_migrate` execution (offline default, source kept,
  target not started, target token redacted everywhere, `--yes` gated with
  credential-transfer notices), and post-migration validation of both
  sides without automatic rollback.
- Cross-profile backup logistics: streamed archive copies with SHA-256
  verification, refuse-to-overwrite targets and verify-to-resume part files
  (`backup copy`); restore preflight with archive readability, storage
  capacity and bridge-map verification plus post-restore bridge rewriting;
  and the composed `backup copy-restore` pipeline with independent
  per-stage results, no automatic rollback and documented resume rules.
- Offline emergency maintenance `lxc mount`/`lxc unmount` over the host SSH
  transport: stopped-container guard, double-mount refusal, real host path
  reporting and re-verified mount state per operation — unconfirmable
  outcomes report `unknown` with manual-cleanup hints instead of faked
  success; idempotent unmount; lifecycle acceptance (mount, read, lock,
  interrupted-run recovery) validated locally and documented for dedicated
  test containers only.
- Name/status/tag filters, all/any tag matching, and stable sorting by
  VMID/name/node/status/memory/CPU; missing metrics remain last.
- Single-guest start, shutdown, reboot and stop; tracked async operation results.
- Mixed VM/LXC bulk start/shutdown/reboot/stop with selection guards, dry-run,
  confirmation, 1–8 workers, default 20-target limit and per-guest outcomes.
- Context cancellation prevents pending submissions; partial failures remain
  independently visible and VMID ordering stays stable.

## Deployment and maintenance

- LXC downloadable system-template index and local `vztmpl` inventory, section
  and name filtering, duplicate-safe downloads with post-wait file verification.
- LXC creation checks ID availability, template, rootdir storage and networking;
  defaults to unprivileged, stopped containers; supports SSH public keys and
  environment-sourced passwords.
- VM creation configures CPU, memory, SCSI disk, bridge, optional ISO boot and
  onboot. It stays stopped and does not install an OS.
- VM/LXC native config get/set preserves native keys/types under `config`,
  redacts credential values and rejects duplicate update keys.
- VM disks list system/attached/installer/unused roles; add checks allocation
  slots and image storage; remove retains a volume in an unused slot; delete
  only destroys explicitly unused volumes with exact confirmation and storage
  verification. Existing resize remains available.
- VM/LXC clone, resize and migration; snapshots list/create/rollback/delete.
- Snapshot rollback/delete preflight existence and locks, support read-only
  dry-run, and require confirmation. VM rollback requires a stopped VM.
- VM cloud-init get/set/regenerate using native PVE configuration; clone a
  prepared template for cloud-init deployment.
- VM QEMU agent ping, network inventory and executable/argv-based exec.
- Backup inventory with filters/latest selection; one-off VM/LXC backups and
  restore into a new unoccupied VMID. No automatic destructive overwrite.

## Infrastructure and health

- Node list/details and guarded reboot/shutdown with running-guest counts,
  exact node confirmation and impact text; no automatic guest stop or wait.
- Storage inventory/details/content/usage with content/type/state filters,
  name/node/used-percent/total sorting and usage thresholds. Unknown capacity
  sorts last; shared rows remain per-node without duplicate capacity sums.
- Read-only node network inventory and node/VM/LXC firewall status/rule views.
- Task list/get/log/wait, status/type filters, bounded log tail and cancellation
  requests checked against running state. Cancellation returns cancel_requested.
- Uniform submitted/succeeded/failed/unknown operation states, recoverable UPIDs,
  Context-bound waits and no automatic resubmission of non-idempotent requests.
- Doctor validates local setup, credentials and API connectivity without secrets.
- Health checks cover node state, CPU/memory thresholds, storage warn/fail
  thresholds and tagged backup freshness with a structured latest timestamp.
  Inaccessible checks are unknown; strict mode fails on warning/unknown results.
- `status` reports observed counts, `complete`, and `component_errors`.
  For one or more profiles, the storage table shows used and total space in GiB, the usage percentage, and the storage status.
  With `--all-profiles` or `--profiles`, the tables compare nodes, guests, backups, and storage across profiles.
  The summary lists `PARTIAL` and `FAILED` profiles first. Dashes indicate unavailable values.
  Terminal colors highlight usage from 80% in yellow and from 90% in red.

## Contracts and delivery

- Exit codes 0 success, 1 operation/health failure, 2 input/configuration,
  3 API access, 4 resolution/conflict, 5 unknown outcome.
- `--yes` skips local confirmation only; nonterminal dangerous operations require
  it. Dry-run performs no mutation; waiting never cancels the remote task.
- Typed and secret-safe HTTP failures; no raw credential response bodies.
  Structured `APIError` preserves HTTP status, CLI category, sanitized server
  message, field-level validation errors and operation context (operation,
  resource, node, phase); classification never depends on status-line text.
- `config set` verifies write outcomes by re-reading state: additive
  `verified`/`api_error` fields distinguish confirmed, mismatched and unknown
  results; uncertain writes are never retried.
- Backup-copy-restore accepts separate archive and guest disk storages through
  `--target-storage` and `--restore-storage`.
- Restore bridge mapping requires a non-empty digest and digest-protected
  updates. Missing protection reports a partial restore without a configuration write.
- Submission errors retain the guest resource. Backup reports an unknown
  effective mode. Restore reports skipped post-configuration.
- Backup results report `requested_mode` plus `effective_mode` from task-log
  evidence only (`unknown` when not determinable).
- Mock service, command, HTTP contract, JSON/YAML golden and race tests.
- Generated command/schema references checked against source definitions.
- Local CI, platform packaging and Go coverage. Main pushes use OIDC for
  optional Codecov uploads. Pushover summaries include the current run attempt's duration.
- Linux/macOS/Windows amd64/arm64 release builds, checksums, GitHub Release notes
  from Changelog and Homebrew formula publication.

The scope stays small: no daemon, Web UI, multi-user control plane, arbitrary
REST passthrough, scheduled backup policy, or full HA/Ceph/SDN management.
