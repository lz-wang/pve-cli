# Cross-host backup and restore validation

## Backup/restore review follow-up (2026-11-06)

Local verification passed: `make check test test-race build docs-check`
and `git diff --check`.

- Submission results retain the resource type on rejected and uncertain
  outcomes. Backup reports `effective_mode=unknown`. Restore reports
  `post_config_status=skipped`. Service tests also verify retained UPIDs.
- Sixteen CLI/HTTP cases cover VM and LXC backup and restore submissions.
  HTTP 400 returns `failed` and exit 2. HTTP 500, HTTP 408 and client
  timeouts return `unknown` and exit 5. Each case verifies one submission,
  structured error fields and no invented task ID.
- Restore bridge mapping requires a non-empty string digest and support
  for digest-protected updates. Missing, empty, whitespace and non-string
  digests, and unavailable update support, cause no configuration writes.
  The result retains the restore UPID and reports a partial restore.
  Existing tests verify successful digest submission and configuration read-back.

These checks use local HTTP servers and fake backends. No real PVE resources
were created, copied, restored or deleted during this follow-up.
The subsequent real-PVE acceptance is recorded below.


## Real cross-host LXC backup/restore acceptance (2026-11-06)

Acceptance ran at 00:41–00:48 UTC+8 between profiles `8845h` and `8600k`.
Live API discovery confirmed nodes `pve-8845h` and `pve-8600k`.
The tested code was `08d305d` plus the storage-selection fix committed as
`97437bc`. Local checks passed: `make check test test-race docs-check`,
`make build` and `git diff --check`.

### Test resources and scope

The source used the existing Debian 13 standard template, one CPU,
256 MiB memory, no swap and a 2 GiB unprivileged root filesystem.
All three test containers used hostname `pve-cli-accept-20261106`.
No SSH public key was injected. No container was started.

| Profile / node | CTID | Role | Root filesystem |
| --- | --- | --- | --- |
| `8845h / pve-8845h` | 298 | Original source | `local-lvm:vm-298-disk-0` |
| `8600k / pve-8600k` | 299 | Forward restore and reverse source | `local-lvm:vm-299-disk-0` |
| `8845h / pve-8845h` | 297 | Reverse restore | `local-lvm:vm-297-disk-0` |

The IDs were free before creation or restore. Both nodes had sufficient
space on `local` for archives and `local-lvm` for guest disks.
Each node had one bridge, `vmbr0`. The test explicitly supplied
`--bridge-map vmbr0=vmbr0`, exercising digest-protected submission and
configuration read-back. Different-name bridge rewriting was not tested
on these hosts.

The restored network retained `ip=manual,ip6=manual` and the source MAC.
All guests remained stopped, with no configuration lock and autostart disabled.
No DHCP lease or network service was requested.

### Discovered defect and successful continuation

The first forward run completed backup and checksum-verified transfer.
Restore then returned HTTP 400 because PVE selected `local`, which did not
support container directories. No restore task or target guest was created.
The CLI reported a failed restore stage and exit 2.

Commit `97437bc` adds `--restore-storage` for guest disks, independently of
`--target-storage` for the archive. Command and service regressions cover
explicit disk storage and the unchanged omitted-option behavior.

The forward continuation used the exact existing archive with `--archive`
and `--restore-storage local-lvm`. It verified the existing target archive
checksum and restored CTID 299. The reverse run created a new backup of
CTID 299, copied it to 8845h and restored CTID 297 with the same disk option.

| Direction | Backup | Transfer | Restore | Post-check / overall |
| --- | --- | --- | --- | --- |
| 8845h:298 → 8600k:299 | Succeeded initially, skipped on continuation | Succeeded | Succeeded | Warning |
| 8600k:299 → 8845h:297 | Succeeded | Succeeded | Succeeded | Warning |

Both workflows returned exit 0. Their warnings explicitly named unconfirmed
`mac_ip` and `source` checks. The source containers remained present until
cleanup. API reads confirmed the restored resources, storage and network
configuration. The warnings were not reported as unconditional safety.

### Archive and task evidence

Both archives were stored under `/var/lib/vz/dump/` on each host.
A subsequent `backup copy` in each direction returned `succeeded` and
`resumed=true`, confirming checksum-identical reuse without another transfer.

| Archive filename | Bytes | SHA-256 |
| --- | ---: | --- |
| `vzdump-lxc-298-2026_11_06-00_42_26.tar.zst` | 167048169 | `ee70bef51fc325ee2a7a4ef4a859e17bf7666c497675677ae39dbab5ac5c17e6` |
| `vzdump-lxc-299-2026_11_06-00_45_05.tar.zst` | 167127244 | `b65f8859d287fd868980e5b930afb5b8bcf469895ca36a0570b524dcf74e00b0` |

Independent `task get` and `task log` queries confirmed these tasks.
Each task returned `exit_status=OK`.

| Operation | UPID |
| --- | --- |
| Create 298 | `UPID:pve-8845h:001718DB:6424F859:6AECB1D4:vzcreate:298:root@pam!pvectl:` |
| Backup 298 | `UPID:pve-8845h:001719AC:64250418:6AECB1F2:vzdump:298:root@pam!pvectl:` |
| Restore 299 | `UPID:pve-8600k:00002344:000377B5:6AECB26A:vzrestore:299:root@pam!pve-cli:` |
| Backup 299 | `UPID:pve-8600k:000023F4:000386D4:6AECB291:vzdump:299:root@pam!pve-cli:` |
| Restore 297 | `UPID:pve-8845h:00171DD3:64254793:6AECB29F:vzrestore:297:root@pam!pvectl:` |

### Cleanup and remaining limits

The CLI deleted CTIDs 297 and 298 on 8845h and CTID 299 on 8600k.
Each delete used the verified node, ID and test hostname.
All three deletion tasks completed with `exit_status=OK`.
Fresh API inventories confirmed that the guests and their root volumes
were absent.

The CLI has no archive deletion command. With explicit user authorization,
SSH removed only the four verified archive copies and two matching backup logs.
The cleanup checked exact filenames, file sizes, file types and archive
checksums before deletion. No transfer part files remained.

The final guest identity/status lists and `local` storage content lists
matched their pre-test baselines. Existing guests retained their initial
running or stopped states. HomeLab `hosts.yml` and `domains.yml` required
no changes: no persistent guest, IP assignment, service or domain remained.
No DHCP configuration was deployed.

This acceptance covers stopped LXC backup, bidirectional archive transfer,
restore, same-name bridge mapping, task inspection and complete cleanup.
It does not cover guest startup, application health, different-name bridges,
remote migration, or real network fault injection. Timeout and HTTP error
classification remain covered by local contract tests.
