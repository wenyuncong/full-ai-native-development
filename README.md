# AI Development Kernel

> 中文优先；English follows each section.

AI Development Kernel 是面向 AI 发起操作与跨系统命令的语言无关治理内核。

它提供统一命令契约、策略决策、确认控制、幂等、审计链路和可验证执行证据。它不持有 ERP 业务状态、不复制领域规则，也不替代智能体运行时。

AI Development Kernel is a language-neutral governance kernel for AI-initiated and cross-system commands.

It provides a common command contract, policy decision, confirmation control, idempotency handling, audit trail, and verifiable execution evidence. It does not own ERP business state, duplicate domain rules, or replace an agent runtime.

## 边界 / Boundary

| 组件 / Component | 职责 / Responsibility |
| --- | --- |
| Kernel | 命令信封、身份上下文、策略、确认、幂等、路由、审计、证据、验证 / Command envelope, identity context, policy, confirmation, idempotency, routing, audit, evidence, verification |
| GERP Bridge | 调用既有 Java 命令入口；GERP 继续拥有单据、库存、资金、会计与审批真相 / Calls existing Java command endpoints; GERP remains the authority for documents, inventory, capital, accounting, and approval |
| AI-OS Bridge | 调用既有 Python 运行时动作；AI-OS 继续拥有智能体、认知、模型与学习真相 / Calls existing Python runtime actions; AI-OS remains the authority for agents, cognition, models, and learning |
| 可选本地执行器 / Optional native executor | 通过同一命令契约处理性能敏感或本地硬件能力 / Handles performance-sensitive or local hardware capabilities through the same command contract |

## 当前最小闭环 / Current MVP

当前 MVP 提供 HTTP 命令网关：

The current MVP exposes an HTTP command gateway:

```text
POST /v1/commands/execute
GET  /v1/audit/{executionId}
GET  /v1/governance/status
GET  /healthz
```

网关有意保持最小化：

The gateway is intentionally small:

1. validates the neutral command envelope;
2. evaluates a configured policy;
3. enforces confirmation and idempotency;
4. invokes a registered adapter;
5. persists an in-memory audit record and evidence package;
6. verifies evidence integrity before returning.

示例可执行程序默认只注册 `demo.echo`。真实 GERP 和 AI-OS 适配器必须置于各自 Bridge 之后，并调用各自项目已拥有的领域命令。

The included executable registers a `demo.echo` command only. Real GERP and AI-OS adapters belong behind their bridges and must call their existing domain-owned commands.

已实现的 GERP 只读 Bridge 为 `gerp.access-profile.read` 与 `gerp.document-capabilities.read`。示例程序默认不启用它们，因为生产使用必须由宿主提供 GERP 委托授权。

The implemented GERP read-only bridges are `gerp.access-profile.read` and `gerp.document-capabilities.read`. They are intentionally not enabled by the sample executable because production use requires a host-provided delegated GERP authorization provider.

显式启用方式：

To enable it explicitly:

```powershell
$env:AI_KERNEL_GERP_BASE_URL = "http://127.0.0.1:8081"
$env:AI_KERNEL_GERP_DELEGATED_BEARER_TOKEN = "Bearer <delegated-gerp-token>"
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel-gateway
```

两个变量必须同时提供。Token 仅从进程环境读取，绝不接受通过命令 payload 传入，也绝不写入审计证据。生产环境应使用短期、与用户绑定的委托凭据。

Both variables are required. The token is read from the process environment only; it is never accepted in command payloads or written to audit evidence. Use a short-lived, user-delegated credential in production.

AI-OS 在本地 `:8000` 就绪时会自动启用 `aios.runtime.ready.read` 与 `aios.chat-capabilities.read`。后者仅返回 AI-OS 后端聚合的治理摘要和计数，不复制其能力、模型或训练逻辑。

When local AI-OS on `:8000` is ready, `aios.runtime.ready.read` and `aios.chat-capabilities.read` are enabled automatically. The latter returns only backend-aggregated governance summaries and counts; it does not copy AI-OS capability, model, or learning logic.

## 运行 / Run

一键启动：

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1
```

也可以双击 `scripts\bat\start-kernel-gateway.bat`。脚本会构建网关、检查 8088 端口、自动探测 AI-OS `:8000` 就绪状态、写入本地审计路径，并在成功后打开控制台。停止服务：

```powershell
pwsh .\scripts\ps1\stop-kernel-gateway.ps1
```

只检查启动条件而不启动：

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1 -Check
```

命令执行默认最多等待 15 秒。可通过 `AI_KERNEL_COMMAND_TIMEOUT_SECONDS` 设置为 1-60 秒；超时和目标不可达会返回可重试的 `TARGET_UNAVAILABLE`。

前台运行用于排查日志：

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1 -Foreground
```

One-click startup:

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1
```

Commands wait up to 15 seconds by default. Set `AI_KERNEL_COMMAND_TIMEOUT_SECONDS` to 1-60 seconds; timeouts and unreachable targets return retryable `TARGET_UNAVAILABLE`.

You can also double-click `scripts\bat\start-kernel-gateway.bat`. The script builds the gateway, checks port 8088, detects local AI-OS readiness on `:8000`, configures the local audit path, and opens the console after startup. To stop the service:

```powershell
pwsh .\scripts\ps1\stop-kernel-gateway.ps1
```

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel-gateway
```

```powershell
$body = @{
  command = "demo.echo"
  idempotencyKey = "sample-001"
  actor = @{ subject = "developer@example.com"; tenantId = "demo"; roles = @("developer") }
  payload = @{ message = "hello kernel" }
} | ConvertTo-Json -Depth 6

Invoke-RestMethod http://127.0.0.1:8088/v1/commands/execute `
  -Method Post `
  -ContentType "application/json" `
  -Body $body
```

## 目录 / Layout

```text
contracts/      语言无关 JSON Schema 契约 / Language-neutral JSON Schema contracts
kernel/         Go 网关与命令注册 / Go gateway and command registry
policy/         放行、确认与角色决策 / Allow, confirmation, and role decisions
audit/          审计存储与不可变执行引用 / Audit storage and immutable execution references
verifier/       证据完整性验证 / Evidence integrity verification
bridges/        领域系统集成边界 / Integration boundaries for domain systems
console/        内嵌执行治理控制台 / Embedded execution governance console
cmd/            可运行网关程序 / Runnable gateway executable
```

网关启动后访问 `http://127.0.0.1:8088/console/`。控制台直接调用 Kernel 的健康、能力、审计和命令接口，不保存业务配置，也不替代领域系统页面。

After starting the gateway, open `http://127.0.0.1:8088/console/`. The console calls the Kernel health, capability, audit, and command APIs directly. It does not store business configuration or replace domain-system pages.

## 项目联邦 / Federation

本仓库可以只读检查四个独立项目的状态，不复制源码，也不创建跨项目源码链接：

This repository can read the status of its four independent source projects
without copying code or creating cross-project source links:

```powershell
pwsh .\scripts\ps1\sync-federation.ps1 -Verify
```

注册表位于 `config/federation-projects.json`，生成报告写入 `evidence/federation/`。该脚本对方法论、AI-OS 与 GERP 均为只读；每个项目继续拥有自己的源码、运行时、业务真相与发布流程。

每个注册项显式区分 `sourceGitRoot`（提交与版本真相）和 `runtimeRoot`（运行时/标记检查位置），避免嵌套目录被误判为 Git 边界错误。

The registry is `config/federation-projects.json`. Generated reports are
written to `evidence/federation/`. The script is read-only for the methodology,
AI-OS, and GERP projects; each project remains the owner of its own code,
runtime, business truth, and release process.

Each registry entry separates `sourceGitRoot` (source and version truth) from
`runtimeRoot` (runtime and marker checks), preventing nested directories from
being misclassified as Git-boundary failures.

## 契约与发布 / Contracts and Release

提交前执行：

```powershell
pwsh .\scripts\ps1\verify-contracts.ps1
```

发布、分支和 CNB 远端接入规则见 `docs/发布与版本治理.md`。

Run before committing:

```powershell
pwsh .\scripts\ps1\verify-contracts.ps1
```

Release, branch, and CNB remote rules are documented in `docs/发布与版本治理.md`.

## 下一步 / Next Step

在目标系统提供稳定、领域归属明确的命令入口后再接入真实适配器。初始接入应保持低风险：两个只读操作，以及一个必须明确确认的非破坏性动作。

Add the first real adapter only after the target system exposes a stable, domain-owned command endpoint. The initial integration should remain low-risk: two read-only operations and one explicitly confirmed non-destructive action.
