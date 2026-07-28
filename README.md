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
POST /v1/workflows/execute
GET  /v1/audit/{executionId}
GET  /v1/hosts
GET  /v1/governance/status
GET  /healthz
```

网关有意保持最小化：

The gateway is intentionally small:

1. validates the neutral command envelope;
2. evaluates a configured policy;
3. enforces confirmation and idempotency;
4. invokes a registered adapter;
5. persists a local JSONL audit record and evidence package;
6. appends each new record to a local SHA-256 integrity chain;
7. verifies evidence integrity before returning.

示例可执行程序默认只注册 `demo.echo`。Kernel 可以独立开发、测试、启动和发布，不要求本机存在任何外部项目。

The included executable registers a `demo.echo` command only. Kernel can be developed, tested, started, and released independently; no external project is required.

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

GERP、AI-OS 或任何客户系统都只是可选接入方。只有宿主显式提供连接配置时，相关 Bridge 才会启用；Kernel 不自动发现、扫描或依赖固定外部路径。

GERP, AI-OS, and customer systems are optional adopters. A Bridge is enabled only when its host explicitly supplies connection settings; Kernel never discovers, scans, or depends on fixed external paths.

## 运行 / Run

一键启动：

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1
```

也可以双击 `scripts\bat\start-kernel-gateway.bat`。脚本只构建并启动 Kernel、检查 8088 端口、写入本地审计路径，并在成功后打开控制台。停止服务：

```powershell
pwsh .\scripts\ps1\stop-kernel-gateway.ps1
```

只检查启动条件而不启动：

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1 -Check
```

命令执行默认最多等待 15 秒。可通过 `AI_KERNEL_COMMAND_TIMEOUT_SECONDS` 设置为 1-60 秒；超时和目标不可达会返回可重试的 `TARGET_UNAVAILABLE`。

显式启用 AI-OS 只读示例 Bridge：

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1 -AIOSBaseUrl "http://127.0.0.1:8000"
```

显式加载独立接入方的 Host 清单：

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1 `
  -HostManifest .\examples\standalone-saas\host-manifest.json
```

Host 清单只声明能力归属、风险级别和所需角色。它不会自动创建适配器、连接外部系统或放宽策略。可通过 `GET /v1/hosts` 查看清单与当前适配器激活状态。

当清单声明的能力已被本进程 Adapter 激活时，声明的角色与确认要求必须和运行时策略一致；不一致会拒绝网关启动。可执行：

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel check-host `
  http://127.0.0.1:8088 example.saas
```

前台运行用于排查日志：

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1 -Foreground
```

One-click startup:

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1
```

Commands wait up to 15 seconds by default. Set `AI_KERNEL_COMMAND_TIMEOUT_SECONDS` to 1-60 seconds; timeouts and unreachable targets return retryable `TARGET_UNAVAILABLE`.

Explicitly enable the AI-OS read-only example Bridge:

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1 -AIOSBaseUrl "http://127.0.0.1:8000"
```

Explicitly load an independent adopter Host manifest:

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1 `
  -HostManifest .\examples\standalone-saas\host-manifest.json
```

A Host manifest declares capability ownership, risk level, and required roles.
It does not create adapters, connect external systems, or relax policy. Use
`GET /v1/hosts` to inspect declarations and current adapter activation state.

When a declared capability is active in the process, its roles and confirmation
requirement must match runtime policy or startup is rejected. Run:

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel check-host `
  http://127.0.0.1:8088 example.saas
```

## 审计链 / Audit Chain

新写入的审计记录会形成 SHA-256 追加完整性链，并在网关启动时重新校验。可通过 `GET /v1/audit/chain` 或以下 CLI 检查本地链状态：

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel check-audit `
  http://127.0.0.1:8088
```

链用于发现本地 JSONL 记录的改写、顺序断裂和中段删除。它不是外部签名、远端不可变存储或时间戳服务；这些会作为后续可选部署能力。

New audit records form a local SHA-256 append-integrity chain and are checked
again when the gateway starts. Use `GET /v1/audit/chain` or:

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel check-audit `
  http://127.0.0.1:8088
```

The chain detects local JSONL rewrites, ordering breaks, and middle-entry
deletions. It is not an external signature, remote immutable storage, or a
timestamp authority; those remain optional deployment capabilities.

You can also double-click `scripts\bat\start-kernel-gateway.bat`. The script builds and starts Kernel only, checks port 8088, configures the local audit path, and opens the console after startup. To stop the service:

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
examples/       独立接入示例 / Independent adopter examples
sdk/go/         Go HTTP SDK / Go HTTP SDK
```

网关启动后访问 `http://127.0.0.1:8088/console/`。控制台直接调用 Kernel 的健康、能力、审计和命令接口，不保存业务配置，也不替代领域系统页面。

After starting the gateway, open `http://127.0.0.1:8088/console/`. The console calls the Kernel health, capability, audit, and command APIs directly. It does not store business configuration or replace domain-system pages.

## 可选接入 / Optional Adopters

GERP、AI-OS、未来 SaaS 与客户项目可以选择实现 Bridge 或 SDK，但它们不是 Kernel 的子项目、依赖或发布前提。

接入方继续拥有自己的源码、运行时、业务真相和发布流程。Kernel 仅提供语言无关的命令、策略、审计和证据契约。

GERP, AI-OS, future SaaS, and customer projects may choose to implement a Bridge or SDK, but they are not Kernel subprojects, dependencies, or release prerequisites.

Each adopter retains ownership of its source, runtime, domain truth, and release process. Kernel provides only language-neutral command, policy, audit, and evidence contracts.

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

## P1 Host 与工作流 / P1 Host and Workflow

P1 提供独立 Host 能力注册、线性工作流执行器、L0-L3 / 5S 证据评估，以及 `kernel` CLI。

线性工作流也可通过 `POST /v1/workflows/execute` 执行。每个步骤仍经过与单命令相同的策略、确认、幂等、审计与证据校验；P1 不包含 DAG、补偿、回滚或断点恢复。

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel init .\my-independent-host
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel validate .\my-independent-host
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel validate-host .\my-independent-host\kernel-host.json
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel doctor
```

`examples/standalone-saas/` 是无外部系统依赖的 Host 与 Workflow 示例。

## Go SDK

`sdk/go/` 提供面向公开 HTTP API 的轻量 Go SDK，覆盖健康检查、能力/Host/治理读取、命令、工作流与审计读取。SDK 不内嵌 Adapter、领域规则、凭据或外部项目路径。

```go
client, err := sdk.New("http://127.0.0.1:8088")
result, err := client.ExecuteCommand(ctx, sdk.CommandRequest{
    Command:        "demo.echo",
    IdempotencyKey: "client-example-0001",
    Actor: sdk.Actor{
        Subject: "developer@example.com",
        TenantID: "demo",
        Roles: []string{"developer"},
    },
    Payload: map[string]any{"message": "hello kernel"},
})
```

P1 provides independent Host capability registration, a linear workflow executor,
L0-L3 / 5S evidence assessment, and the `kernel` CLI.

Linear workflows can also run through `POST /v1/workflows/execute`. Each step
uses the same policy, confirmation, idempotency, audit, and evidence controls
as direct command execution; DAGs, compensation, rollback, and resume are not
part of P1.

`examples/standalone-saas/` is a Host and Workflow example with no external-system dependency.

## Go SDK

`sdk/go/` is a small Go SDK for the public HTTP API: health, capabilities,
Hosts, governance, commands, workflows, and audit reads. It does not embed
adapters, domain rules, credentials, or external-project paths.

## 下一步 / Next Step

在目标系统提供稳定、领域归属明确的命令入口后再接入真实适配器。初始接入应保持低风险：两个只读操作，以及一个必须明确确认的非破坏性动作。

Add the first real adapter only after the target system exposes a stable, domain-owned command endpoint. The initial integration should remain low-risk: two read-only operations and one explicitly confirmed non-destructive action.
