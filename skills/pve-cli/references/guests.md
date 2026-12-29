# VM and LXC operations

## Identify the guest

```sh
pve --profile lab guest ls --node node-a --tag test -o json
pve --profile lab vm get 101 --node node-a -o json
pve --profile lab lxc config get 201 --node node-a -o json
pve --profile lab vm disk ls 101 -o json
pve --profile lab vm snapshot ls 101 -o json
```

Check the name, VMID, type, state, locks, and storage. Preserve native API value types. For a numeric name, use an exact `--name` selector where supported.

## Manage power and bulk selection

Use `vm` or `lxc` for one guest. Use `start`, `shutdown`, or `reboot` as requested. Prefer `shutdown` for a graceful stop. A forced `stop` can discard unsaved data. Never escalate automatically after a timeout.

Use `guest` for bulk operations. Constrain the selection by node, status, or tag. Preview the exact selection first.

```sh
pve --profile lab guest shutdown --node node-a --tag test --status running --dry-run -o json
```

Check every selected guest. Stop if the inventory is incomplete or the selection changes. The CLI requires confirmation even for a single bulk target. Use 1–8 workers with `--jobs`. The default limit is 20 targets. Do not silently increase it. Inspect each result after a partial failure.

## Deploy and configure

- For `vm create`, check that the VMID is free. Verify image storage, the bridge, and any ISO. The VM stays stopped. An ISO does not install the operating system automatically.
- For cloud-init, clone a prepared template. Check the new VMID, storage, and network identity before configuration or regeneration.
- For LXC, inspect local templates with `lxc template ls --node node-a --storage local`. Use `--available --node node-a --section system` for the download index. Download the exact filename. Create the container with the template volume and `--rootfs STORAGE:GiB`. It defaults to unprivileged and stopped.
- Use `--password-env` to reference a password. Supply only public keys to `--ssh-key-file`.

Preview native settings with one `--set` per key. Quote the complete property value to preserve commas and embedded equals signs.

```sh
pve --profile lab vm config set 101 --set memory=4096 --set cores=2 --dry-run -o json
pve --profile lab lxc config set 201 --set 'net0=name=eth0,bridge=vmbr0,ip=dhcp' --dry-run -o json
```

Compare the full network property with the existing value. Check for omitted addresses, firewall settings, or other options. For a targeted network edit, consult `lxc net set --help`. After a change, read the configuration again. Check `verified` and `api_error` where available.

## Protect disks and snapshots

- Check the slot and pool before `vm disk add`. Check units before expansion. A larger virtual disk does not guarantee a larger guest filesystem.
- `vm disk remove` detaches an attached disk. Verify that its volume appears in an unused slot. Preserve the CLI confirmation.
- `vm disk delete` destroys an unused volume. Identify the exact volume and request explicit approval. Permission to detach does not cover deletion. Check storage after deletion.
- Preview snapshot deletion or rollback with `--dry-run`. Check the snapshot name, locks, and data at risk. Stop the VM before rollback. Obtain approval for each irreversible effect, including loss of changes since the snapshot.
- Before deleting a guest, distinguish the original from any clone. Identify the guest and disks that will be lost.

## Run commands and transfer files

Check QEMU Guest Agent availability with `vm agent ping` and `vm agent network`. The form `vm agent exec VMID -- COMMAND ARG...` does not invoke a shell implicitly.

Use `lxc exec VMID --node NODE -- COMMAND ARG...` for a running container with a matching SSH binding. Inspect the actual payload. A diagnostic command needs no extra approval. A command that destroys guest data does. Never interpolate untrusted output into shell code.

Use `lxc push VMID LOCAL REMOTE` or `lxc pull VMID REMOTE LOCAL` for one file. A local download needs no extra PVE approval. Verify the destination and checksum. Replacement requires `--overwrite` and CLI confirmation. If a transfer stops, inspect the destination and temporary files before another attempt.
