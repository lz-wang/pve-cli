# Backup and recovery

## Check coverage

```sh
pve --profile lab backup ls --node node-a --vmid 201 --latest -o json
pve --profile lab backup audit --node node-a --type lxc --vmid 201 --max-age 168h -o json
pve --profile lab backup verify-receipt RESULT.json -o json
```

Use an existing receipt file. Compare the profile, node, guest type, VMID, archive volume ID, timestamp, and destination inventory. Use `--sha256` to check content when available. A matching digest cannot prove physical independence or successful recovery.

- Treat `recent_candidate` as candidate evidence. Current exclusions do not describe historical archive contents. Preserve unknowns for incomplete inventory or unsupported PBS coverage. Never associate archives across profiles by VMID alone.
- For `vm backup` or `lxc backup`, check the storage, available space, mode, and possible downtime. Compare `requested_mode` with `effective_mode` after completion. Protect bind data and external devices separately.
- Preview deletion with `backup delete ARCHIVE --node NODE --dry-run`. Check the exact volume ID and protection status. Obtain explicit approval before deleting an archive. Wait for completion and check the inventory. Never infer ownership from age or VMID alone.

## Restore to a free VMID

Use the full volume ID from the source inventory. This example only prepares a plan.

```sh
pve backup restore-plan local:backup/vzdump-lxc-201-2026_01_02-03_04_05.tar.zst --from lab --to dr --node node-a --target-node node-b --target-vmid 301 --type lxc --storage local-lvm --bridge-map vmbr0=vmbr1 -o json
```

1. Verify cluster-wide VMID availability, archive access, destination storage, capacity, and bridge mappings. Compressed size gives only a lower bound. Check device dependencies, bind paths, autostart, and possible address conflicts.
2. Use `vm restore` or `lxc restore` only when the user wants execution. These commands submit the restore immediately after preflight. They leave the guest stopped.
3. Use `--wait` for bridge mappings. Read the network configuration again. If the restore succeeded but `post_config_status=failed`, inspect the restored guest. Do not repeat the restore.

Use `backup copy` to transfer an archive. Use `backup copy-restore` with `--wait` to combine backup or archive selection, transfer, restore, and checks. Verify SSH bindings at both ends. Choose `--target-storage` for the archive and `--restore-storage` for guest disks.

Report each stage separately. Keep UPIDs and identify resources that remain after a partial failure. Do not automatically delete resources, overwrite data, repeat the workflow, or start a duplicate guest.

## Choose the migration path

Use `vm migrate` or `lxc migrate VMID --target NODE` within a cluster. For LXC across profiles, run the plan before migration. Run the check only after migration.

```sh
pve lxc migrate plan 201 --from lab --to dr --target-node node-b --target-vmid 301 --storage-map local-lvm=local-lvm --bridge-map vmbr0=vmbr1 -o json
pve lxc migrate check 301 --from lab --to dr --target-node node-b --source-vmid 201 -o json
```

Stop on failed checks. Explain warnings and unknowns even when the plan exits with code 0. The experimental `lxc migrate remote` interface sends target API credentials to the source PVE host. Explain the trust boundary, downtime, storage, and bridge mappings. This command requires `--yes`. Use it only with explicit permission for that option and migration.

Remote migration defaults to offline mode. It retains the source container and leaves the target stopped. Verify both sides before switching service. Prevent simultaneous operation of duplicate guests. For VM copy and restore across hosts, verify that the source VM is stopped. Deletion of the source requires explicit approval.
