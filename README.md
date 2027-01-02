<p align="center">English · <a href="README.zh-CN.md">简体中文</a></p>

<p align="center">
  <img src="docs/icon.svg" width="88" height="88" alt="pve">
</p>

<h1 align="center">pve</h1>

<p align="center">Inspect Proxmox VE nodes and manage virtual machines and LXC containers from your terminal.</p>

<p align="center">
  <a href="https://github.com/lz-wang/pve-cli/releases"><img src="https://img.shields.io/github/v/release/lz-wang/pve-cli" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MITNC--1.0-blue" alt="License: MITNC-1.0"></a>
  <a href="https://codecov.io/gh/lz-wang/pve-cli"><img src="https://codecov.io/gh/lz-wang/pve-cli/graph/badge.svg" alt="Codecov"></a>
  <a href="https://skills.sh/lz-wang/pve-cli"><img src="https://skills.sh/b/lz-wang/pve-cli" alt="skills.sh installs"></a>
</p>

## Features

- List nodes, VMs, and containers. Check CPU and memory thresholds.
- Manage disks, snapshots, and backups. Preview bulk guest operations before confirming them.
- Send JSON or YAML to stdout and task progress to stderr. Storage, network, and firewall inventories are read-only.

## Installation

### Homebrew (macOS / Linux)

```sh
brew install lz-wang/tap/pve
```

To build from source, use Go 1.27 or later. Run `make build` in the repository and use `bin/pve` in place of `pve` below.

## Quick start

Use a Proxmox VE API token with read access to your test node. The wizard saves a profile in `~/.config/pve/config.yaml`. Choose a private credential file or an environment variable for the token secret.

```sh
pve config add
pve doctor
pve node ls
pve guest ls
```

Check the connection report and the nodes and guests visible to this token. These queries leave workloads running.

## Agent skill

The [pve-cli Skill](skills/pve-cli/SKILL.md) helps agents select commands, confirm irreversible actions, and verify results. Install `pve` separately. Use Node.js and npm for the following commands.

```sh
npx skills add lz-wang/pve-cli --skill pve-cli
npx skills check pve-cli
npx skills update pve-cli
```

For a fixed version, copy the entire `skills/pve-cli/` directory from a [release tag](https://github.com/lz-wang/pve-cli/tags). See [installation](skills/pve-cli/references/installation.md) and [changes](skills/pve-cli/references/changes.md).

## Documentation

- [Features](docs/guides/features.md) · [中文功能清单](docs/guides/features-zh.md)
- [Commands and workflows](docs/usage.md) · [JSON/YAML schema](docs/output-schema.md) · [v3 compatibility](docs/guides/compatibility.md)
- [Build and validation](docs/agents/validation.md) · [PVE acceptance report](docs/reports/2026-10-29-v3/README.md)
- [Changelog](CHANGELOG.md) · [License (MITNC-1.0)](LICENSE)
