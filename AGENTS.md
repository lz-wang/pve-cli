# pve-cli 协作约定

`pve` 通过 `go-proxmox` 管理个人 HomeLab 的 Proxmox VE 虚拟机和 LXC 容器。
修改命令输出或准备发布前，先读 [v3 兼容契约](docs/guides/compatibility.md) 和[开发与验收](docs/agents/validation.md)。
命令和参数见[用法](docs/usage.md)，脚本字段见[输出契约](docs/output-schema.md)。

## 代码探索

- 优先用 CodeGraph 理解代码结构、定位符号和追踪调用关系。`rg` 和直接阅读源码仅用于补充或核实。
- 缺少索引时可直接建索引。索引过期或结果不完整时可强制同步。
- 若 CodeGraph 的 MCP 工具和 CLI 均不可用，先询问用户是否安装并使用，获同意后再安装。
- MCP 用 `codegraph_explore` 或 `codegraph_node`。CLI 用 `codegraph explore "<问题或符号>"` 或 `codegraph node <符号或文件>`。

## 实现边界

- 项目只提供 CLI。不要增加 Web UI、服务模式、HTTP API 或多用户控制面。
- 不扩展为 RBAC、审计、计费或策略平台。不要透传完整 Proxmox REST API。
- 优先沿用 `cmd → internal/pve → go-proxmox`。
- 复用 SDK 配置的 HTTP 客户端和能力接口。不要另建认证或客户端栈。写操作禁止自动重试。
- `guest` 提供只读聚合及受限的批量生命周期操作。批量选择必须完整。并发数为 1–8，目标上限默认 20 个。
- 除非任务明确改变范围，`storage` 命令保持只读。

## 安全与兼容

- 仅在任务明确要求时设计破坏性变更，并按新主版本处理。
- v3.x 不得删除或重命名已文档化的命令或选项。
- 不改变位置参数的顺序或含义。
- 已公开的 JSON/YAML 字段不得删除、改名或改变类型。客户机原生配置保留 PVE API 返回的类型。
- 可以增加输出字段，也可以为提高可读性调整表格布局。
- 命令结果写入 stdout，任务 ID 和等待进度写入 stderr。
- 危险操作必须显式请求并在本地确认。只有用户显式提供 `--yes` 时才能跳过本地确认。
- 写操作返回结构化结果。等待失败或结果未知时仍保留 UPID。
- 等待遵守 Context 取消信号。取消等待不得取消远端任务。
- 修改磁盘、快照或节点电源命令前，先读[操作约束](docs/agents/validation.md#操作约束)。
- 不提交真实凭据或令牌秘密。不记录原始 API 错误响应体，其中可能回显凭据。
- `token_secret_file` 与 `token_secret_env` 必选其一。拒绝未知 YAML 字段，不自动迁移配置。
- 凭据只用隐藏输入、stdin 或当前用户私有文件。禁止把秘密值写入命令行。Unix 受管目录权限为 0700，文件为 0600。

## 验证与交付

- 新行为按影响范围补充命令、服务、HTTP 或输出测试。常规测试不得依赖真实凭据或在线 PVE 集群。
- 检查用 `make check`，测试用 `make test` 和 `make test-race`，构建用 `make build`。仅需格式化时用 `make fmt`。
- 仅修改文档时执行 `git diff --check`。任务另有验证要求时一并执行。
- 修改生成源后执行 `make docs`，核对输出，再执行 `make docs-check`。
- 命令、选项、输出契约、安全行为或支持的流程变化时，同次更新[英文功能清单](docs/guides/features.md)和[中文功能清单](docs/guides/features-zh.md)。
- 项目特性新增、修改或移除时，必须在同一变更中同步更新 [pve-cli 使用技能](skills/pve-cli/SKILL.md)，按影响范围修改入口或参考页。覆盖命令、参数、默认值、输出、权限、执行通道和操作流程的变化。
- Skill 按渐进式披露组织。入口保留任务路由、执行前约束和结果要求，详细步骤放入 `skills/pve-cli/references/`。Skill 入口必须明确要求对 PVE 环境执行不可逆操作前先请求并获得用户允许。普通配置切换、本地文件写入和可逆的日常操作无需额外授权。保留 CLI 原有确认机制及 `--yes` 使用约束。更新后对照当前 CLI 核对示例、链接和授权边界。
- 创建或推送发布标签前，先更新 [CHANGELOG.md](CHANGELOG.md) 的对应版本条目。
- GitHub Release 说明以该版本的更新日志为准。
