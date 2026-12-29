# Host storage and mounts

## Locate the data

Use `storage ls` for PVE pools, `node disk` for physical devices, and `node filesystem` for mounted filesystems. These views can describe the same capacity. Do not add their totals.

```sh
pve --profile lab node disk ls --node node-a --partitions -o json
pve --profile lab node disk smart /dev/sdb --node node-a -o json
pve --profile lab doctor --ssh --node node-a
pve --profile lab node filesystem ls --node node-a -o json
pve --profile lab node filesystem get /mnt/data/app --node node-a -o json
pve --profile lab node dir stat /mnt/data/app --node node-a -o json
```

Disk and SMART queries use the API. Host path operations use SSH, Python 3, Linux procfs, and findmnt. Container checks also use pct and lxc-info. Check the SSH node binding. Host changes require root access.

If `exists=false`, the attributes describe the nearest existing parent. Verify the source, mount point, UUID, free space, and read-only state. Stop if the expected data disk is absent or the path resolves to the root filesystem.

## Inspect a binding

```sh
pve --profile lab lxc idmap 201 --uid 1500 --gid 1500 -o json
pve --profile lab lxc mountpoint ls 201 -o json
pve --profile lab lxc mountpoint get 201 mp0 -o json
pve --profile lab lxc mountpoint check 201 mp0 --expect-mount /mnt/data --container-uid 1500 --container-gid 1500 -o json
```

Use the API for lists and details. Omit the slot to check all mounts. Check mounts on different filesystems separately when specifying expected paths.

Resolve UID and GID independently. Never assume a fixed offset. Check custom ranges and compare configured and live mappings. Do not infer ownership for unmapped IDs, conflicting maps, or unsupported mount-specific mappings.

Static permission bits cannot prove application access. Check the live mount after startup. For a requested write test, use a new, unique file. Never overwrite application data. Include irreversible cleanup in the approved scope.

## Prepare the directory

```sh
pve --profile lab node dir create /mnt/data/app --lxc 201 --container-uid 1500 --container-gid 1500 --mode 0700 --expect-mount /mnt/data --dry-run -o json
```

1. Use a dedicated data mount below `/mnt`, `/media`, or `/srv`. Only root may own the parent directories. Reject group or other write access to those parents. Avoid symlinks and path traversal.
2. Create only the final directory. Matching attributes need no change. For existing directories, preview `node dir set` with owner, group, and mode. It changes only that directory.
3. Use either container IDs with `--lxc` or host `--uid` and `--gid`. Record the previous attributes before a change.
4. Supply `--expect-mount` for directory changes and bind additions or edits. Add `--expect-uuid` when the expected UUID is known.
5. For a requested reversible change, remove `--dry-run` after checking the preview. Respect the CLI prompt. Verify the result with `node dir stat`.

## Manage a binding

The source must exist before this preview.

```sh
pve --profile lab lxc mountpoint add 201 --source /mnt/data/app --target /data --expect-mount /mnt/data --transport ssh --dry-run -o json
```

PVE restricts host directory bindings to `root@pam`. Use the dedicated command with explicit `--transport ssh`. Do not increase token privileges or silently switch transports.

- Check that the container is stopped and unlocked. Check for conflicting targets. Review the lowest free `mpN` slot or specify `--slot`.
- A preview with `changed=true` shows a proposed difference. Do not apply a plan with `applicable=false`. If the digest changes, read the configuration again.
- Use `mountpoint set VMID SLOT` for the source, target, or read-only flag. Use `mountpoint remove VMID SLOT` to detach a binding. Preview both operations.
- Removing a binding preserves the host directory. Deleting its contents is a separate irreversible action that requires approval. These commands do not manage volumes or devices.
- Read the configuration again. Check the runtime mount after the next start. Verify boot ordering for containers with `onboot`. Back up bind data separately. The `backup` option cannot include it in vzdump.

Use `lxc mount` and `lxc unmount` only for offline root filesystem maintenance. They affect locks on a stopped container. Verify the final mount state. They do not manage `mpN` entries.
