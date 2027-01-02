<p align="center"><a href="README.md">English</a> · 简体中文</p>

<p align="center">
  <img src="docs/icon.svg" width="88" height="88" alt="pve">
</p>

<h1 align="center">pve</h1>

<p align="center">在终端查看 Proxmox VE 节点，管理虚拟机和 LXC 容器。</p>

<p align="center">
  <a href="https://github.com/lz-wang/pve-cli/releases"><img src="https://img.shields.io/github/v/release/lz-wang/pve-cli" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MITNC--1.0-blue" alt="License: MITNC-1.0"></a>
  <a href="https://codecov.io/gh/lz-wang/pve-cli"><img src="https://codecov.io/gh/lz-wang/pve-cli/graph/badge.svg" alt="Codecov"></a>
  <a href="https://skills.sh/lz-wang/pve-cli"><img src="https://skills.sh/b/lz-wang/pve-cli" alt="skills.sh installs"></a>
</p>

## 主要特性

- 列出节点、虚拟机和容器，检查 CPU 和内存使用量是否超出阈值。
- 管理磁盘、快照和备份，确认批量操作前先预览影响范围。
- 将 JSON 或 YAML 输出到 stdout，将任务进度写入 stderr。存储、网络和防火墙清单仅支持读取。

## 安装

### Homebrew (macOS / Linux)

```sh
brew install lz-wang/tap/pve
```

从源码构建需要 Go 1.27 或更高版本。在仓库根目录运行 `make build`，将下文的 `pve` 换成 `bin/pve`。

## 快速开始

准备一枚对测试节点有读取权限的 Proxmox VE API 令牌。向导将配置保存到 `~/.config/pve/config.yaml`。令牌密钥可单独保存在私有凭据文件中，也可引用环境变量。

```sh
pve config add
pve doctor
pve node ls
pve guest ls
```

核对连接诊断结果，以及令牌有权查看的节点、虚拟机和容器。这些查询不会改变运行状态。

## Agent 集成

[pve-cli Skill](skills/pve-cli/SKILL.md) 帮助 Agent 选择命令、确认不可逆操作并核对结果。请单独安装 `pve`。以下命令需要 Node.js 和 npm。

```sh
npx skills add lz-wang/pve-cli --skill pve-cli
npx skills check pve-cli
npx skills update pve-cli
```

如需固定版本，从[发行标签](https://github.com/lz-wang/pve-cli/tags)复制完整的 `skills/pve-cli/` 目录。详见[安装与更新](skills/pve-cli/references/installation.md)和[近期变化](skills/pve-cli/references/changes.md)。

## 文档

- [Features](docs/guides/features.md) · [中文功能清单](docs/guides/features-zh.md)
- [命令与操作流程](docs/usage.md) · [JSON/YAML 输出结构](docs/output-schema.md) · [v3 兼容性](docs/guides/compatibility.md)
- [构建与验证](docs/agents/validation.md) · [PVE 验收报告](docs/reports/2026-10-29-v3/README.md)
- [更新日志](CHANGELOG.md) · [许可证（MITNC-1.0）](LICENSE)
