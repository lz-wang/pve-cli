# v3 JSON and YAML output schema

Use the per-command `-o json` or `-o yaml` option. Results go to stdout.
Task IDs, wait progress and diagnostics go to stderr. Each JSON result is one
value. Empty top-level lists return `[]`.

CLI messages are always English, regardless of the system locale. This rule
covers help, headings, prompts, progress, warnings and errors. The CLI also
uses English for its own field names, status values and structured messages.

The CLI preserves user input and external data without translation.
Examples include profile names, paths, PVE configuration keys and remote command output.
Format escaping, terminal control filtering, output limits and credential protection still apply.
The CLI does not print raw API error bodies.

`config ls` returns an array of `ConfigProfileSummary` entries in name order.
`config show` returns a `ConfigReport` with an absolute file path and a
`profiles` array, even for one profile. An empty selection with `--all` gives
`profiles: []`. The timeout is a duration string such as `30s`.
For SSH profiles, `ssh_port` defaults to 22. Credential references never include secret values.

Operations carry `resource`, optional `vmid/node/task`, `status`, and optional
`error`. Clone, backup and restore include the same operation semantics plus
resource-specific metadata. `submitted` means accepted without a completed
wait; `succeeded` and `failed` reflect confirmed outcomes. `unknown` includes
wait timeout/interruption and failed post-operation verification. A task ID is
preserved whenever PVE returned one. `cancel_requested` does not imply stopped.
Task inventory retains its own `running/ok/error/unknown` vocabulary.
A completed task with a positive warning count has `status=ok`.
Task rows preserve the PVE marker in `exit_status`, for example `WARNINGS: 1`.
After a successful wait, `OperationResult` reports `succeeded` and includes
the marker in the optional `warning` field. A successful `operation inspect`
reports the marker in `reason`. Conflicting evidence still gives an unknown outcome.

Configuration mutations additionally carry optional `verified` (post-write
state check, tri-state) and `api_error` (preserved sanitized API failure when
the write errored but the requested values were confirmed in effect); see
`OperationResult` below. Backup results separate the requested mode from the
mode the task actually used (`requested_mode`/`effective_mode`, sourced from
the task log when determinable, `unknown` otherwise); see `BackupResult`.
Cross-profile migration/restore plans (`MigrationPlan`) and the composed
backup pipeline (`WorkflowResult`) report per-check/per-stage statuses with
explicit `unknown` for facts the API cannot observe; `LXCMountResult.mounted`
reflects the re-verified observable mount state, where `unknown` after a
mount means the outcome could not be confirmed and manual cleanup may be
required.

`StatusReport.complete=false` means component queries failed. Component errors
are grouped by name and also appear as issue rows. Counts in such reports are
observed counts, not authoritative cluster totals. Unknown resource capacity
must not be interpreted as an actual zero-percent utilization.

For LXC lists and details, `cpu` is a fraction and `mem` is in bytes.
If PVE omits a metric, the numeric field keeps its zero default.
The corresponding optional flag is then `cpu_missing=true` or `mem_missing=true`.
A measured zero has no missing flag. For storage, `total=0` indicates unknown
capacity. Do not use `used_fraction` as a measurement in that case.

Guest configuration uses a dynamic `config` object containing native API keys.
Values retain original JSON types, including numeric strings. Credential-key
values are `[REDACTED]`. Other documented row types have stable field names and
Go scalar types listed below. `uint64`/`int64`/`int` serialize as JSON numbers;
`DoctorStatus` is a string; `map[string]interface {}` is a dynamic object.
Slices are arrays; omitted optional fields are absent in both JSON and YAML.

The following reference is generated from the actual output structs.

## Host and mount results

Disk and filesystem lists return arrays. Detail commands return one object.
Sizes and available space use bytes. A missing path has `exists=false`.
Its inode, owner, mode and filesystem describe `resolved_parent`.
An empty UUID means that findmnt did not supply one.
ID maps distinguish configured ranges from live ranges. A null host ID indicates
an unmapped request. A mismatch blocks automatic ownership changes.

Mountpoint lists return arrays. A single mountpoint includes its original options.
Backup coverage describes the configuration, not the contents of an archive.
Checks return a row per observation. FAIL causes exit 1. UNKNOWN causes exit 5
unless a check failed. WARN and SKIP do not fail the command.
Owner mode checks assess static owner bits. They do not test ACLs or write data.

ChangePlan shows the requested delta. On a preview, `changed` means that the
requested state differs from the current state. Check `status` before assuming
that a write succeeded. Values include preview, unchanged, succeeded, failed
and unknown. An unknown outcome requires a new state check.

<!-- GENERATED_REFERENCE -->

## ConfigProfileSummary

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `name` | `string` | no |
| `endpoint` | `string` | no |

## ConfigReport

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `path` | `string` | no |
| `profiles` | `[]output.ConfigProfileRow` | no |

## ConfigProfileRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `name` | `string` | no |
| `current` | `bool` | no |
| `endpoint` | `string` | no |
| `token_id` | `string` | no |
| `token_secret_file` | `string` | yes |
| `token_secret_env` | `string` | yes |
| `insecure_skip_verify` | `bool` | no |
| `timeout` | `string` | no |
| `default_output` | `string` | no |
| `ssh_host` | `string` | yes |
| `ssh_node` | `string` | yes |
| `ssh_port` | `int` | yes |
| `ssh_known_hosts` | `string` | yes |
| `ssh_user` | `string` | yes |
| `ssh_identity_file` | `string` | yes |

## MapRange

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `kind` | `string` | no |
| `container` | `int` | no |
| `host` | `int` | no |
| `count` | `int` | no |

## MappedID

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `container` | `int` | no |
| `host` | `*int` | no |
| `mapped` | `bool` | no |

## IDMapping

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `vmid` | `int` | no |
| `unprivileged` | `bool` | no |
| `source` | `string` | no |
| `ranges` | `[]output.MapRange` | no |
| `runtime` | `string` | no |
| `runtime_ranges` | `[]output.MapRange` | no |
| `uid` | `*output.MappedID` | no |
| `gid` | `*output.MappedID` | no |

## Mountpoint

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `vmid` | `int` | no |
| `slot` | `string` | no |
| `type` | `string` | no |
| `source` | `string` | no |
| `target` | `string` | no |
| `read_only` | `bool` | no |
| `backup` | `string` | no |
| `options` | `map[string]string` | no |

## MountCheck

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `vmid` | `int` | no |
| `slot` | `string` | no |
| `check` | `string` | no |
| `status` | `string` | no |
| `detail` | `string` | no |

## ChangePlan

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `operation` | `string` | no |
| `node` | `string` | no |
| `vmid` | `int` | yes |
| `path` | `string` | yes |
| `transport` | `string` | no |
| `activation` | `string` | no |
| `dry_run` | `bool` | no |
| `applicable` | `bool` | no |
| `changed` | `bool` | no |
| `changes` | `[]output.Change` | no |
| `warnings` | `[]string` | yes |
| `status` | `string` | no |

## Change

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `key` | `string` | no |
| `before` | `interface {}` | no |
| `after` | `interface {}` | no |

## HostDisk

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `node` | `string` | no |
| `devpath` | `string` | no |
| `parent` | `string` | no |
| `type` | `string` | no |
| `size` | `uint64` | no |
| `model` | `string` | no |
| `health` | `string` | no |
| `used` | `string` | no |

## HostSMART

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `node` | `string` | no |
| `device` | `string` | no |
| `health` | `string` | no |
| `type` | `string` | no |
| `attributes` | `[]map[string]interface {}` | no |
| `text` | `string` | no |

## Filesystem

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `inode` | `uint64` | no |
| `mount_id` | `int` | no |
| `node` | `string` | no |
| `path` | `string` | no |
| `exists` | `bool` | no |
| `resolved_parent` | `string` | no |
| `source` | `string` | no |
| `mountpoint` | `string` | no |
| `fstype` | `string` | no |
| `uuid` | `string` | no |
| `size` | `uint64` | no |
| `available` | `uint64` | no |
| `used` | `uint64` | no |
| `read_only` | `bool` | no |
| `is_root_filesystem` | `bool` | no |
| `uid` | `int` | no |
| `gid` | `int` | no |
| `mode` | `string` | no |
| `kind` | `string` | no |

## Inspection

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `profile` | `string` | no |
| `node` | `string` | no |
| `kind` | `string` | no |
| `vmid` | `int` | no |
| `upid` | `string` | no |
| `task_type` | `string` | no |
| `task_status` | `string` | no |
| `current_state` | `string` | no |
| `identity` | `string` | no |
| `status` | `string` | no |
| `reason` | `string` | no |

## BackupReceipt

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `source_profile` | `string` | no |
| `source_node` | `string` | no |
| `kind` | `string` | no |
| `vmid` | `uint64` | no |
| `source_volid` | `string` | no |
| `target_profile` | `string` | no |
| `target_node` | `string` | no |
| `target_volid` | `string` | no |
| `recorded_at` | `int64` | no |
| `bytes` | `uint64` | no |
| `sha256` | `string` | no |
| `backup_upid` | `string` | no |
| `restore_upid` | `string` | no |
| `restore_vmid` | `int` | no |
| `origin` | `string` | no |
| `verification` | `string` | no |
| `restore_status` | `string` | no |

## ReceiptCheck

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `profile` | `string` | no |
| `node` | `string` | no |
| `volid` | `string` | no |
| `inventory` | `string` | no |
| `content` | `string` | no |
| `independence` | `string` | no |
| `recorded_restore` | `string` | no |
| `status` | `string` | no |

## FileResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `operation` | `string` | no |
| `node` | `string` | no |
| `vmid` | `int` | no |
| `destination` | `string` | no |
| `bytes` | `int64` | no |
| `sha256` | `string` | no |
| `verified` | `bool` | no |
| `status` | `string` | no |

## BackupDeleteResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `resource` | `string` | no |
| `vmid` | `int` | yes |
| `node` | `string` | yes |
| `task` | `string` | yes |
| `status` | `string` | no |
| `error` | `string` | yes |
| `warning` | `string` | yes |
| `verified` | `*bool` | yes |
| `api_error` | `string` | yes |
| `archive` | `string` | no |

## BackupAuditReport

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `complete` | `bool` | no |
| `rows` | `[]output.BackupAuditRow` | no |
| `errors` | `[]string` | no |

## BackupAuditRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `node` | `string` | no |
| `kind` | `string` | no |
| `vmid` | `uint64` | no |
| `name` | `string` | no |
| `status` | `string` | no |
| `latest_ctime` | `uint64` | yes |
| `archives` | `[]output.BackupRow` | no |
| `association` | `string` | no |
| `off_host_copy` | `string` | no |
| `restore_verified` | `string` | no |
| `findings` | `[]string` | no |

## ProfileReport

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `complete` | `bool` | no |
| `results` | `[]output.ProfileResult` | no |

## ProfileResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `profile` | `string` | no |
| `complete` | `bool` | no |
| `data` | `interface {}` | no |
| `error` | `string` | yes |

## NodeRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `name` | `string` | no |
| `status` | `string` | no |
| `cpu` | `float64` | no |
| `mem` | `uint64` | no |
| `max_mem` | `uint64` | no |
| `disk` | `uint64` | no |
| `max_disk` | `uint64` | no |
| `uptime` | `uint64` | no |

## NodeDetail

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `name` | `string` | no |
| `status` | `string` | no |
| `cpu` | `float64` | no |
| `mem` | `uint64` | no |
| `max_mem` | `uint64` | no |
| `disk` | `uint64` | no |
| `max_disk` | `uint64` | no |
| `uptime` | `uint64` | no |
| `pve_version` | `string` | no |
| `kernel_version` | `string` | no |
| `load_average` | `string` | no |
| `cpu_model` | `string` | no |
| `cpu_cores` | `int` | no |
| `cpu_sockets` | `int` | no |

## GuestRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `kind` | `string` | no |
| `vmid` | `uint64` | no |
| `name` | `string` | no |
| `node` | `string` | no |
| `status` | `string` | no |
| `cpus` | `int` | no |
| `cpu_missing` | `bool` | yes |
| `mem_missing` | `bool` | yes |
| `cpu` | `float64` | no |
| `mem` | `uint64` | no |
| `max_mem` | `uint64` | no |
| `max_disk` | `uint64` | no |
| `uptime` | `uint64` | no |
| `tags` | `string` | yes |

## OperationResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `resource` | `string` | no |
| `vmid` | `int` | yes |
| `node` | `string` | yes |
| `task` | `string` | yes |
| `status` | `string` | no |
| `error` | `string` | yes |
| `warning` | `string` | yes |
| `verified` | `*bool` | yes |
| `api_error` | `string` | yes |

## CloneResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `resource` | `string` | no |
| `status` | `string` | no |
| `error` | `string` | yes |
| `vmid` | `int` | no |
| `node` | `string` | no |
| `kind` | `string` | no |
| `source_vmid` | `uint64` | no |
| `new_vmid` | `uint64` | no |
| `source_node` | `string` | no |
| `target_node` | `string` | no |
| `name` | `string` | no |
| `task` | `string` | yes |

## SnapshotRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `kind` | `string` | no |
| `vmid` | `uint64` | no |
| `node` | `string` | no |
| `name` | `string` | no |
| `description` | `string` | no |
| `parent` | `string` | no |
| `snaptime` | `int64` | no |
| `vmstate` | `int` | no |
| `state` | `string` | no |

## SnapshotPlan

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `resource` | `string` | no |
| `vmid` | `int` | no |
| `node` | `string` | no |
| `snapshot` | `string` | no |
| `action` | `string` | no |
| `impact` | `string` | no |

## BackupRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `node` | `string` | no |
| `storage` | `string` | no |
| `kind` | `string` | no |
| `vmid` | `uint64` | no |
| `volid` | `string` | no |
| `format` | `string` | no |
| `size` | `uint64` | no |
| `used` | `uint64` | yes |
| `ctime` | `uint64` | no |
| `protected` | `string` | yes |
| `encrypted` | `string` | yes |
| `verify_state` | `string` | yes |
| `notes` | `string` | yes |

## BackupResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `resource` | `string` | no |
| `status` | `string` | no |
| `error` | `string` | yes |
| `kind` | `string` | no |
| `vmid` | `uint64` | no |
| `node` | `string` | no |
| `storage` | `string` | no |
| `mode` | `string` | no |
| `requested_mode` | `string` | no |
| `effective_mode` | `string` | no |
| `effective_mode_source` | `string` | yes |
| `task` | `string` | yes |
| `receipt` | `*output.BackupReceipt` | yes |

## RestoreResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `resource` | `string` | no |
| `status` | `string` | no |
| `error` | `string` | yes |
| `restore_status` | `string` | no |
| `post_config_status` | `string` | no |
| `kind` | `string` | no |
| `vmid` | `uint64` | no |
| `node` | `string` | no |
| `archive` | `string` | no |
| `storage` | `string` | yes |
| `task` | `string` | yes |

## MigrationCheckRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `check` | `string` | no |
| `status` | `string` | no |
| `message` | `string` | no |

## MigrationPlan

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `resource` | `string` | no |
| `vmid` | `int` | no |
| `node` | `string` | no |
| `target_node` | `string` | yes |
| `target_vmid` | `int` | yes |
| `status` | `string` | no |
| `checks` | `[]output.MigrationCheckRow` | no |

## BackupCopyResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `resource` | `string` | no |
| `status` | `string` | no |
| `error` | `string` | yes |
| `source_volid` | `string` | no |
| `target_storage` | `string` | no |
| `target_path` | `string` | no |
| `bytes` | `uint64` | no |
| `sha256` | `string` | yes |
| `resumed` | `bool` | yes |
| `receipt` | `*output.BackupReceipt` | yes |

## WorkflowStageResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `stage` | `string` | no |
| `status` | `string` | no |
| `task` | `string` | yes |
| `detail` | `string` | yes |

## WorkflowResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `resource` | `string` | no |
| `vmid` | `int` | no |
| `target_vmid` | `int` | no |
| `target_node` | `string` | yes |
| `archive` | `string` | yes |
| `status` | `string` | no |
| `stages` | `[]output.WorkflowStageResult` | no |
| `receipt` | `*output.BackupReceipt` | yes |

## LXCMountResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `resource` | `string` | no |
| `vmid` | `int` | no |
| `node` | `string` | no |
| `status` | `string` | no |
| `mounted` | `bool` | no |
| `path` | `string` | yes |
| `message` | `string` | yes |

## StatusReport

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `complete` | `bool` | no |
| `component_errors` | `map[string][]string` | yes |
| `nodes` | `NodeSummary` | no |
| `guests` | `GuestSummary` | no |
| `storages` | `StorageSummary` | no |
| `backups` | `BackupSummary` | no |
| `issues` | `[]output.StatusIssue` | yes |

## NodeSummary

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `total` | `int` | no |
| `online` | `int` | no |
| `offline` | `int` | no |
| `rows` | `[]output.NodeRow` | yes |

## GuestSummary

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `total` | `int` | no |
| `running` | `int` | no |
| `stopped` | `int` | no |
| `vm` | `int` | no |
| `lxc` | `int` | no |

## StorageSummary

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `total` | `int` | no |
| `active` | `int` | no |
| `rows` | `[]output.StorageRow` | yes |

## BackupSummary

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `count` | `int` | no |
| `latest_ctime` | `uint64` | yes |

## StatusIssue

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `component` | `string` | no |
| `message` | `string` | no |

## BulkGuestResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `kind` | `string` | no |
| `vmid` | `uint64` | no |
| `node` | `string` | no |
| `name` | `string` | no |
| `action` | `string` | no |
| `status` | `string` | no |
| `task` | `string` | yes |
| `error` | `string` | yes |

## AgentNetworkRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `name` | `string` | no |
| `hardware_address` | `string` | yes |
| `addresses` | `[]string` | yes |

## AgentExecResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `error_type` | `string` | yes |
| `exit_code` | `int` | no |
| `signal` | `int` | yes |
| `stdout` | `string` | yes |
| `stderr` | `string` | yes |
| `truncated` | `bool` | yes |

## CloudInitIPConfig

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `device` | `string` | no |
| `config` | `string` | no |

## CloudInitCustom

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `device` | `string` | no |
| `volume` | `string` | no |

## CloudInitConfig

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `vmid` | `uint64` | no |
| `node` | `string` | no |
| `user` | `string` | yes |
| `password_configured` | `bool` | no |
| `ssh_keys` | `string` | yes |
| `ip_configs` | `[]output.CloudInitIPConfig` | yes |
| `nameserver` | `string` | yes |
| `searchdomain` | `string` | yes |
| `type` | `string` | yes |
| `custom` | `[]output.CloudInitCustom` | yes |

## NetworkRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `node` | `string` | no |
| `name` | `string` | no |
| `type` | `string` | yes |
| `active` | `bool` | no |
| `autostart` | `bool` | no |
| `address` | `string` | yes |
| `cidr` | `string` | yes |
| `gateway` | `string` | yes |
| `bridge_ports` | `string` | yes |
| `bond_slaves` | `string` | yes |
| `vlan_aware` | `bool` | no |
| `comments` | `string` | yes |

## FirewallStatusRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `scope` | `string` | no |
| `node` | `string` | no |
| `vmid` | `uint64` | yes |
| `enabled` | `bool` | no |

## FirewallRuleRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `scope` | `string` | no |
| `node` | `string` | no |
| `vmid` | `uint64` | yes |
| `position` | `int` | no |
| `enabled` | `bool` | no |
| `direction` | `string` | yes |
| `action` | `string` | yes |
| `interface` | `string` | yes |
| `source` | `string` | yes |
| `destination` | `string` | yes |
| `protocol` | `string` | yes |
| `source_port` | `string` | yes |
| `dest_port` | `string` | yes |
| `log` | `string` | yes |
| `comment` | `string` | yes |

## StorageRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `node` | `string` | no |
| `storage` | `string` | no |
| `type` | `string` | no |
| `active` | `bool` | no |
| `enabled` | `bool` | no |
| `shared` | `bool` | no |
| `content` | `string` | no |
| `used` | `uint64` | no |
| `avail` | `uint64` | no |
| `total` | `uint64` | no |
| `used_fraction` | `float64` | no |

## StorageContentRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `node` | `string` | no |
| `storage` | `string` | no |
| `content` | `string` | no |
| `vmid` | `uint64` | yes |
| `volid` | `string` | no |
| `format` | `string` | yes |
| `size` | `uint64` | no |
| `used` | `uint64` | yes |
| `ctime` | `uint64` | yes |
| `protected` | `string` | yes |
| `encrypted` | `string` | yes |
| `verify_state` | `string` | yes |
| `notes` | `string` | yes |

## DoctorRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `check` | `string` | no |
| `status` | `DoctorStatus` | no |
| `message` | `string` | no |

## CheckRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `latest_backup` | `uint64` | yes |
| `value` | `float64` | yes |
| `threshold` | `float64` | yes |
| `check` | `string` | no |
| `status` | `DoctorStatus` | no |
| `resource` | `string` | yes |
| `message` | `string` | no |

## TaskRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `upid` | `string` | no |
| `node` | `string` | no |
| `type` | `string` | no |
| `id` | `string` | yes |
| `user` | `string` | yes |
| `status` | `string` | no |
| `exit_status` | `string` | yes |
| `start_time` | `int64` | yes |
| `end_time` | `int64` | yes |

## TaskLogRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `line` | `int` | no |
| `text` | `string` | no |

## VersionInfo

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `version` | `string` | no |
| `commit` | `string` | no |
| `date` | `string` | no |
| `go_version` | `string` | no |
| `os` | `string` | no |
| `arch` | `string` | no |

## GuestConfig

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `resource` | `string` | no |
| `vmid` | `int` | no |
| `node` | `string` | no |
| `config` | `map[string]interface {}` | no |

## TemplateRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `name` | `string` | no |
| `section` | `string` | no |
| `size` | `uint64` | no |
| `node` | `string` | no |
| `storage` | `string` | yes |
| `volid` | `string` | yes |
| `available` | `bool` | no |

## DiskRow

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `vmid` | `int` | no |
| `node` | `string` | no |
| `slot` | `string` | no |
| `volume` | `string` | no |
| `device` | `string` | no |
| `size` | `string` | yes |
| `role` | `string` | no |

## DiskResult

| Field | Go / wire value type | May be omitted |
|---|---|---|
| `resource` | `string` | no |
| `vmid` | `int` | yes |
| `node` | `string` | yes |
| `task` | `string` | yes |
| `status` | `string` | no |
| `error` | `string` | yes |
| `warning` | `string` | yes |
| `verified` | `*bool` | yes |
| `api_error` | `string` | yes |
| `slot` | `string` | no |
| `volume` | `string` | yes |
