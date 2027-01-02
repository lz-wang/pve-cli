# Recent changes

See the [full changelog](https://github.com/lz-wang/pve-cli/blob/main/CHANGELOG.md) for all releases.

## Unreleased

`config ls` and `config show` accept `-o json` and `-o yaml`. Tables remain the default.
Bulk tables include counts. Structured bulk results remain per-guest arrays.
Empty top-level JSON lists return `[]`. Older builds can return `null`.

## v3.6.2

`status` shows used and total storage space in GiB for one or more profiles.
On v3.6.0 and v3.6.1, use `storage usage` for these values.

## v3.6.1

v3.6.1 adds installation and update guidance. It retains the v3.6.0 CLI behavior.

## v3.6.0

Use JSON or YAML for scripts. Terminal tables now adapt to the available width.
Check `cpu_missing` and `mem_missing` before interpreting LXC usage. A missing measurement differs from a measured zero.
Review incomplete profiles before comparing totals.

## v3.5.1

Completed tasks with warning counts can succeed. Report the warnings.
Use `operation inspect` to investigate conflicting results before taking further action.

## v3.5.0

Repeat `--set` for separate keys. Commas now remain part of a value.
Use `doctor --ssh` before host operations. Directory bindings require explicit SSH transport.
Back up bind sources separately from guest archives.
