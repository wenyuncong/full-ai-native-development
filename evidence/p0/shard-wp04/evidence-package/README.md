# WP0-4 实弹闭环证据包（脱敏）

本包是 AI Development Kernel P0 工作包 WP0-4「实弹闭环」的可公开核验证据，不依赖运行中的网关即可独立复核。

## 证据构成

| 路径 | 内容 |
|---|---|
| `audit/audit.jsonl` | 22 条审计记录（20 条 AI-OS 真实读/写/删 + 2 条 GERP 真实读），每条含请求/结果哈希、链序号与链哈希 |
| `review/review-records.json` | 8 个强制人审挑战与 8 个持久化决策（写删命令默认拒绝，外部签名批准后才执行） |
| `events/live-fire-events.json` | 44 个原始事件留痕（执行/拦截/挑战签发/外部批准） |
| `screenshots/external-confirmation-cards.png` | 外部对话端渲染的强制人审卡片，由 Kernel 确定性模板生成，含动作/参数/风险/角色/证据/幂等/过期 |
| `verification/verifier-output.log` | 独立验证器输出：链有效，22 条记录 |
| `MANIFEST.json` | 汇总计数、脱敏说明与全部文件 SHA256 |

## 关键事实

- 20 条 AI-OS 命令全部 HTTP 200：12 条读（L0 无确认）、8 条写/删（默认拒绝 8 次，经外部人审批准后执行）。
- 写/删覆盖真实资源：项目创建/删除、项目会话创建/删除。项目真实创建后已删除，AI-OS 侧仅余既存 `default-workspace`。
- 2 条 GERP 命令为真实远端调用（非占位 `demo.echo`）：`gerp.access-profile.read`、`gerp.document-capabilities.read`，返回真实租户、用户与版本号。
- 哈希链序号 1–22 连续，独立验证器逐链重算通过。

## 如何独立复核

在仓库根目录（需 Go 1.26）：

```
go run ./evidence/p0/shard-wp04/verifier -audit ./evidence/p0/shard-wp04/evidence-package/audit/audit.jsonl
```

预期输出：`chain valid: 22 records, sequences 1-22, latestHash=...`，退出码 0。

验证器使用仓库导出的审计类型与标准库 `encoding/json` 重算每条链哈希，不读取运行态数据；任何对审计记录的篡改都会导致重算不一致。

## 脱敏说明

- 真实 Bearer JWT 仅存在于网关进程环境，从未写入磁盘，本包不含任何真实凭证。
- `audit.jsonl` 中的 `Bearer <ARK_API_KEY>` 是文档化的鉴权头占位符，不是真实密钥。
- 已排除可执行二进制、运行日志与临时工作目录；保留的路径与标识均为非敏感的治理证据。
