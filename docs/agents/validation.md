# 开发与验收

修改命令输出或发布前对照 [v3 兼容契约](../guides/compatibility.md)。通用要求见[安全与兼容](../../AGENTS.md#安全与兼容)和[验证与交付](../../AGENTS.md#验证与交付)。

## 修改位置

- 命令定义、解析、确认与命令级测试放在 `cmd/`。
- 客户机服务、任务处理和 SDK 封装放在 `internal/pve/`。
- YAML 读写、配置选择和文件或环境凭据解析放在 `internal/config/`。
- 表格、JSON 和 YAML 渲染放在 `internal/output/`。
- 不要引入控制器、仓储层、用例层、策略引擎、服务器或数据库等平台组件。
- Doctor 禁止打印令牌秘密。
- Doctor 优先返回多行结构化诊断，避免因首个错误掩盖其余故障。

## 操作约束

- 磁盘 `remove` 只分离已挂载磁盘。`delete` 只接受未使用的槽位。
- 测试逐项断言 unlink HTTP 参数，核对卷是否按预期保留或删除。
- 快照 dry-run 只允许读取。
- 回滚前确认 VM 已停止、快照已知且未锁定。
- 节点电源命令不提供 `--wait`，不得主动停止客户机。

## 本地检查

测试复用 `Backend`、`Guest` 和 `Task`。使用模拟后端或本地 HTTP 服务。

用 `make help` 查目标。首次开发可用 `make setup` 下载 Go 依赖。完整验收按以下顺序执行。

1. 运行 `make ci`。它依次执行 `ci-install`、`check`、`test` 和 `build`，生成 `bin/pve`。
2. 运行 `make test-race docs-check coverage`，检查竞态、文档及 `coverage.out`。
3. 安装 Bash、Zsh 和 Fish 后运行 `make completions-check`。

`make go-check` 检查 gofmt、模块一致性、模块校验和及 go vet。只有 `make fmt` 和包含该目标的 `all`、`validate` 会修复格式。
`make go-test` 与 `make go-build` 分别沿用 `make test` 和 `make build` 的参数。

### Skill 发布检查

先同步 `skills/pve-cli/SKILL.md` 的版本和 CHANGELOG。按 CLI 变化更新近期说明、示例与最低兼容版本。
在候选提交运行以下命令。将示例标签换成目标标签。

```sh
make build VERSION=v3.6.1
python3 scripts/check-skill.py v3.6.1
```

检查需要 Python 3.9+、Node.js 和 npm。脚本在临时目录用 `skills@1.13.1` 发现并安装本地 Skill，关闭遥测，核对版本、文件和引用。CLI 只执行版本和帮助命令，不连接 PVE。另用最低支持版本核对示例。发布后按 [README](../../README.md#agent-skill) 单独验证公开来源。

### 平台构建和报告

- 用 `make version` 查看默认版本。用 `make build-os GOOS=linux GOARCH=amd64 VERSION=v3.4.0` 生成指定版本的二进制文件及 SHA-256。可用 `COMMIT`、`DATE` 指定构建信息。
- 用相同参数运行 `make package-os`，将二进制文件和 LICENSE 打成 WebDAV 归档。Windows 需要 zip，其他系统使用 tar。进入 `dist/` 后核对校验文件。
- `make dist` 构建 Linux、macOS 和 Windows 的 amd64、arm64 二进制文件及校验文件。以上命令只生成本地产物。
- [Build](../../.github/workflows/build.yml) 验证分支推送、发往 main 的 PR、v3 标签和手动构建。分支提交即使已有标签也执行测试。PR 和普通开发分支不访问 WebDAV、通知凭据或发布渠道。发布使用指定的 v3 标签，核对 CHANGELOG、提交和六份二进制校验文件。按提交时间注入构建日期。发布前后核对六个二进制文件、校验文件及 LICENSE。同名文件的摘要不一致时停止，缺失时仅补传。只有最新正式版才更新 Homebrew，更新前重新下载并核对四个平台文件，拒绝版本回退。预发布和历史版本跳过更新。手动构建缺少新打包目标的历史标签时，使用工作流提交中的打包规则。
- 仅主仓 main 推送通过独立任务用 OIDC 上传 Codecov 的 backend 报告。测试或报告生成失败会阻断构建。上传失败不阻断构建。只有上传成功后，构建通知才附 Codecov 链接。
- [Pushover](../../.github/workflows/notify.yml) 汇总本轮耗时和必要阶段结果。普通构建只汇总测试与构建。发布还汇总 GitHub Release 和 Homebrew。缺少 `PUSHOVER_TOKEN` 或 `PUSHOVER_USER` 时跳过通知。

## 编写和发布文档

- [README](../../README.md) 只保留简短的日常示例，包括节点列表、客户机列表与详情、启动、关机、重启和停止。
- 克隆、配置、扩容、迁移、快照、删除、输出格式和脚本用法归入[命令参考](../usage.md)。更新命令定义或生成器输入，检查[输出契约](../output-schema.md)。
- 将删除、快照回滚等危险操作与日常示例分开。
- 示例优先使用占位端点、令牌 ID 和环境变量名。

区分跨平台编译和目标系统实测。[v3 验收记录](../reports/2026-10-29-v3/README.md)包含后续可靠性及恢复验证入口。补全枚举、健康诊断及异常 API 状态仍需单独评估，不能据此认定已有测试覆盖。
