# AI Development Kernel

> 中文优先；English follows each section.

AI Development Kernel 是全 AI 原生开发范式的标准、控制与证据内核：它以只读来源注册、可执行 Project Map、统一命令治理和证据验证，让人、AI、智能体与既有项目共享同一份可追溯上下文。

它提供统一命令契约、策略决策、确认控制、幂等、审计链路和可验证执行证据。它不持有 ERP 业务状态、不复制领域规则，也不替代智能体运行时。

AI Development Kernel is a language-neutral governance kernel for AI-initiated and cross-system commands.

It provides source-aware asset loading, an executable Project Map, AI context, runtime adapters, command governance, and verifiable evidence. It is not a Code Harness or an agent runtime: it does not own ERP business state, duplicate domain rules, or replace agent reasoning, code-editing loops, or model execution.

## 全 AI 原生开发范式 / Full AI-Native Development Architecture

完整范式由解释层、标准层、执行层、控制层和项目运行层组成。人负责结果、
约束、验收与高风险确认；模型与智能体负责分析、拆解、实现、测试、修复与证据；
项目自身继续拥有领域真相、授权和业务结果。

Kernel 只实现其中的标准、控制与证据内核。Code Harness、Agent Runtime、模型、
IDE、CI 和 Worker 属于可替换执行层，不是 Kernel 要重复实现的对象。

详见：[全 AI 原生开发范式：边界与非目标](docs/全AI原生开发范式边界与非目标.md)。

## Kernel 自身采用 / Kernel Self-Adoption

Kernel 根目录现在也是其 AI 原生标准的正式采用项目：

- `ai-native-project.json` 声明 AI 可识别性、原生与第三方 Agent Adapter。
- `project-map.json` 声明 Kernel 自己的契约、控制状态、能力、任务和外部真相边界。
- `kernel-host.json` 与 `kernel-workflow.json` 声明只读验证原子能力和自举预检编排。
- `adapters/` 提供运行时中立的原生与第三方 Agent 接入声明。
- `scripts/ps1/verify-kernel-self-adoption.ps1` 验证自身声明、采用结构、契约、SDK 和 Go 测试。

```powershell
pwsh .\scripts\ps1\verify-kernel-self-adoption.ps1 `
  -Output .\evidence\runtime\kernel-self-adoption.json
```

本地开发门禁允许把缺失工具链明确报告为 `blocked`；发布级门禁使用
`-RequireAllSdk`，任何 SDK 工具链缺失都会阻止通过。Kernel 自身采用不改变
架构边界：采用项目继续拥有领域真相，AI-OS 或第三方 Runtime 继续拥有模型推理
与 Agent 思考。

The repository root is also a formal adopter of the AI-native standard. Its
manifest, Project Map, Host, workflow, and runtime-neutral Adapter declarations
are verified by `verify-kernel-self-adoption.ps1`. Local checks report missing
SDK toolchains as blocked; release checks use `-RequireAllSdk`. Self-adoption
does not transfer adopter domain truth or Agent reasoning into the Kernel.

## 四个项目的关系 / Four-Project Relationship

| 项目 | 唯一职责 |
| --- | --- |
| 企业级梦境系统 | 正式方法论、规则和可移植 Skill 来源 |
| AI-OS | 智能体运行时、规则/Skill 加载、原子体系、模型与认知循环 |
| GERP | 受保护的 ERP 领域与产品真相，只作为经验和验证来源 |
| AI Development Kernel | 跨项目来源加载、上下文组装、命令治理、验证、证据、SDK 与 Studio |

这些项目相互提供经验和验证，但不互相复制真相。Kernel 通过显式只读注册表接入来源；外部来源缺失时仍可独立运行。

The projects exchange experience and verification without copying authority. Kernel uses an explicit read-only registry and remains independently runnable when sources are absent.

## 项目开发 Studio / Project Development Studio

`examples/project-studio/project-map.json` 是当前 Demo 的项目级唯一真相。它不是说明文档副本，而是由 Runtime、CLI、Studio 和 AI Skill 共同读取的结构化数据：

启动后打开 `http://127.0.0.1:8088/console/`，Studio 会展示相同的 Project Map。AI/智能体调用 `GET /v1/project-map/context` 可获得同一份执行上下文和约束。

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel validate-project-map `
  .\examples\project-studio\project-map.json
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel inspect-project `
  .\examples\project-studio\project-map.json
```

内核自身规则位于 `AGENTS.md`。正式方法论和 Skill 不在本仓库重复维护，而是从来源注册表读取，并带回来源仓、文件和 Git 提交指纹。正式 5S 由方法论项目定义为 `Scope -> Specify -> Ship -> Safeguard -> Sell`。

## 外部规则与技能 / External Rules and Skills

示例注册表位于 `examples/assets/sources.example.json`，其中只提交环境变量占位，不提交本机绝对路径。复制为本地配置后，可以检查来源并按任务组装上下文：

```powershell
$env:AI_KERNEL_METHODOLOGY_ROOT = "G:\path\to\methodology"
$env:AI_KERNEL_AIOS_ROOT = "G:\path\to\ai-os"

& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel inspect-assets `
  .\examples\assets\sources.example.json

& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel resolve-context `
  .\examples\assets\sources.example.json `
  --task "验证一个新项目的运行态与交付证据" `
  --skills "ai-runtime-verify,ai-single-truth-enforcer"
```

`GET /v1/assets/sources` 返回来源可用性、只读策略、规则/技能数量和 Git 指纹；`POST /v1/assets/context` 返回任务所需规则与最多 5 个正式 Skill，并保留来源路径和提交证据。

`POST /v1/tasks/context` 是给项目后端或智能体运行时的受认证入口。它只按 `taskId` 返回当前任务声明的范围、真相、能力、按需来源上下文和相关运行态证据，不会返回其他任务、目标或历史证据。请求限制为一个最多 128 字符的 `taskId` 与最多 5 个唯一 `skillIds`，防止上下文无限膨胀。网关启动时会读取一次显式来源注册表并复用该只读快照；来源更新后重启网关即可刷新。规则和 Skill 正文可能在响应中，因此浏览器前端不得直接调用此接口：

```powershell
$body = @{ taskId = "task-demo" } | ConvertTo-Json
Invoke-RestMethod http://127.0.0.1:8088/v1/tasks/context `
  -Method Post `
  -ContentType "application/json" `
  -Body $body
```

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
POST /mcp
GET  /v1/audit/{executionId}
GET  /v1/hosts
GET  /v1/governance/status
GET  /v1/assets/sources
POST /v1/assets/context
POST /v1/tasks/context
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

显式加载外部来源：

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1 `
  -AssetRegistry .\config\sources.local.json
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

## 新项目采用 / Adopt in a New Project

任何新项目先使用其成熟技术栈实现自己的领域能力，再用 Kernel 统一接入、验证和交付证据。不要把这个仓库误当成要求所有项目改用 Go、统一数据库或重写前后端的模板。

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel init .\my-new-project
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel validate .\my-new-project
```

`kernel init` 生成的是语言无关的采用骨架：

- `project-map.json`：目标、领域真相引用、能力、任务与证据。
- `config/sources.example.json`：外部方法论/AI-OS 的只读来源占位。
- `kernel-host.json`、`kernel-workflow.json`：项目已经实现且可验证的能力声明。
- `AGENTS.md`：项目级边界，防止 AI、页面或适配器复制业务真相。

先把 `config/sources.example.json` 复制为被 Git 忽略的 `config/sources.local.json`，再填入本机来源路径。随后以项目自己的任务解析上下文：

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel resolve-context `
  .\config\sources.local.json `
  --task "Describe the first safe project capability"
```

`kernel validate .` 会一并校验 Project Map、来源注册表、Host 清单和工作流引用；它不要求来源项目存在，因此新项目可离线初始化、按需接入。

`kernel init` 还会生成 `ai-native-project.json`：项目可被 AI 识别，同时声明
原生与第三方智能体 Adapter，以及由运行时在项目边界内编排的能力和验证入口。
Kernel 不替代 AI-OS 或第三方运行时的推理、规划和调度；它只验证编排能力已回链
到 Project Map 和 Host：

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel verify-ai-native .\my-new-project
```

`kernel init` also creates `ai-native-project.json`: an AI-recognizable project
declaration with native and third-party Agent Adapters, runtime-owned
orchestrable capabilities, and verification entry points. Kernel does not
replace AI-OS or a third-party runtime for reasoning, planning, or scheduling;
it verifies that orchestration capabilities link back to the Project Map and Host.

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel verify-ai-native .\my-new-project
```

验证本机可用的多语言 SDK 工具链：

```powershell
pwsh .\scripts\ps1\install-dotnet-sdk.ps1
pwsh .\scripts\ps1\verify-sdk-compatibility.ps1
pwsh .\scripts\ps1\verify-sdk-compatibility.ps1 -RequireAll
```

The SDK compatibility check reports each available toolchain separately.
`-RequireAll` is the release gate and fails until every published SDK has a
real local compile or syntax verification path.

验证独立采用样例和第三方 Agent Adapter 兼容性：

```powershell
pwsh .\scripts\ps1\verify-third-party-adoption.ps1
pwsh .\scripts\ps1\verify-third-party-adoption.ps1 `
  -Output .\evidence\runtime\third-party-adoption.json
```

This gate checks the Delivery Board adopter without starting the runtime:
Project Map, Host/Workflow, AI-native manifest, native and third-party Agent
Adapters, Mission, TaskGraph, adoption report, and adopter backend tests.

验证共享控制状态的 Redis CAS 故障注入路径：

```powershell
& "C:\Program Files\Go\bin\go.exe" test ./kernel/sharedstate -count=1
pwsh .\scripts\ps1\run-local-benchmark.ps1
```

This integration test uses the real Redis CAS adapters against a local RESP
stub. It proves independent Store instances can refresh shared Mission,
TaskGraph, Scheduler, TaskRun, and Review state; Redis idempotency claim can
fence pending work and replay completed evidence; and audit writes recompute
chain sequence/hash after a CAS conflict. It is a failure-injection gate, not a
full multi-node HA benchmark.

发布准备进度见：

- `docs/全AI原生开发架构进度与发布准备.md`
- `docs/AI-Native-Development-Kernel-Progress-and-Release-Readiness.md`

生成本地发布包：

```powershell
pwsh .\scripts\ps1\package-release.ps1
```

执行一键一致性认证：

```powershell
pwsh .\scripts\ps1\verify-conformance.ps1 -IncludeEnvironment
```

The release package script runs the release gates, builds Windows binaries,
and writes versioned artifacts under `dist/<contract-version>/`:

- `ai-development-kernel-<version>-source.zip`
- `ai-development-kernel-<version>-windows-amd64.zip`
- `ai-development-kernel-<version>-sdk.zip`
- `release-manifest.json`
- `checksums.sha256`
- `release-evidence.json`

The generated evidence is local release evidence. It proves packaging,
contracts, SDK compatibility, self-adoption, third-party adoption, and local
readiness checks; it does not claim production multi-node HA, remote immutable
audit notarization, or independent external production adoption.

Release checklists:

- `docs/全AI原生开发架构发布清单.md`
- `docs/AI-Native-Development-Kernel-Release-Checklist.md`

## Agent Adapter Standard

`contracts/core/agent-adapter.schema.json` is the neutral declaration for
AI-OS, Codex, Claude, GPT, local models, and future agent runtimes. An Adapter
declares task-context, capability-discovery, orchestration, and evidence
interfaces. It does not define or duplicate runtime reasoning, planning,
training, or learning.

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel validate-agent-adapter `
  .\examples\ai-os\agent-adapter.json
```

AI-OS is the first reference Adapter, not a mandatory runtime or an exclusive
implementation.

`examples/third-party-agent/` supplies a second, runtime-neutral reference:
it shows how an adopter-selected Agent can read bounded task context, discover
declared capabilities, submit only governed work, and observe evidence through
the same public contract.

需要将 5S 交付状态作为机器可读记录时，在项目中维护
`delivery/5s-record.json`。它记录 Scope、Specify、Ship、Safeguard、Sell
及其 Git 和证据引用；`kernel verify-delivery .` 只会在五个阶段均完成、
工作区干净、Ship 提交存在于当前历史且 Safeguard 证据路径存在时通过。

当项目完成第一项能力后，使用采用验收命令生成项目自己的 JSON 证据。离线模式验证骨架、Project Map、Host、工作流、来源配置和 Git 状态；提供网关地址时，还会核验运行中的 Host 是否已激活并与策略一致，以及审计链是否有效：

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel verify-adoption . `
  --output .\evidence\runtime\kernel-adoption.json

& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel verify-adoption . `
  --gateway http://127.0.0.1:8088 `
  --output .\evidence\runtime\kernel-adoption-runtime.json
```

这份报告是接入项目自己的交付证据，不会替代领域测试、发布审批或业务验收。

## 存量项目调研与迁移 / Assess and Migrate an Existing Project

先只读评估，再决定改造范围：

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel assess D:\existing-project `
  --output D:\existing-project\evidence\kernel-assessment.json

& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel plan-migration D:\existing-project `
  --output D:\existing-project\evidence\kernel-migration-plan.json
```

`assess` 只扫描技术栈、前端/后端/API/数据库/交付信号和 Git 状态；不会读取
密钥、修改目标项目、猜测领域真相或声称迁移完成。`plan-migration` 生成只读草案：
边界建图、一个聚合读取、一个低风险受治理写命令、再逐条扩展。草案里的
Project Map 必须由领域负责人确认真相归属后才可采用。

AI 或智能体开始某个已声明任务前，使用任务包命令读取该任务的范围、真相引用、能力入口、Git 状态，以及按需选择的正式规则和 Skill。它不会猜测项目范围，也不会复制来源内容到 Kernel：

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel prepare-task . `
  --task task-adopt-kernel `
  --skills ai-task-decomposer,ai-runtime-verify `
  --gateway http://127.0.0.1:8088 `
  --output .\evidence\runtime\task-adopt-kernel.json
```

来源未配置时仍会返回 Project Map 中的任务范围；来源配置后，正式规则与 Skill 会附带来源和 Git 指纹。任务包只保留项目摘要与当前 `task-id` 的真相、能力和验收条件，不携带其他任务。需要把项目能力关联到受治理命令时，在该能力上声明可选 `hostCommand`，它必须存在于项目 Host 清单。追加 `--gateway` 后，任务包只检查当前任务引用的 `hostCommand`：Host 是否加载、命令是否激活/策略对齐、审计链是否健康；任何异常都会写入 `runtime.blockers`。任务包是 AI 的受控输入，不等于执行授权；命令执行仍必须通过 Host、策略、确认和审计。

相同能力也通过受认证的 `POST /v1/tasks/context` 提供给 Go、Node、Python、Java 和 .NET SDK。HTTP 接口执行同一份按任务边界过滤；当任务映射了 Host 命令时，也只回传该命令的激活、策略和审计状态。

显式启用 AI-OS 只读示例 Bridge：

```powershell
pwsh .\scripts\ps1\start-kernel-gateway.ps1 `
  -AIOSBaseUrl "http://127.0.0.1:8000" `
  -ProjectMap "D:\sources\ai-os\kernel\project-map.json" `
  -AssetRegistry ".\examples\assets\sources.example.json" `
  -MethodologyRoot "D:\sources\methodology" `
  -AIOSRoot "D:\sources\ai-os"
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

## 审计链与留存 / Audit Chain and Retention

新写入的审计记录会形成 SHA-256 追加完整性链，并在网关启动时重新校验。可通过 `GET /v1/audit/chain` 或以下 CLI 检查本地链状态：

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel check-audit `
  http://127.0.0.1:8088
```

链用于发现本地 JSONL 记录的改写、顺序断裂和中段删除。设置 `AI_KERNEL_AUDIT_HMAC_SECRET` 后，每个链节点和本地锚点还会带 HMAC-SHA-256 签名；密钥不会写入日志或审计记录。HMAC 适合单组织本地篡改检测，不等于公钥不可否认、第三方时间戳或远端不可变存储。

默认锚点路径为 `data/audit-anchors.jsonl`，可手动写入锚点或执行安全归档：

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel anchor-audit `
  .\data\audit.jsonl .\data\audit-anchors.jsonl
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel archive-audit `
  .\data\audit.jsonl .\data\audit-archive
```

归档会复制 JSONL 和 SHA-256 清单，默认不删除审计源。远端不可变存储、KMS 签名和合规保留策略应在实际部署环境以独立存储适配器接入，当前仓库不将其宣称为已启用。

New audit records form a local SHA-256 append-integrity chain and are checked
again when the gateway starts. Use `GET /v1/audit/chain` or:

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel check-audit `
  http://127.0.0.1:8088
```

The chain detects local JSONL rewrites, ordering breaks, and middle-entry
deletions. Optional local HMAC signatures and anchors are available. They are
not public-key nonrepudiation, a timestamp authority, or remote immutable
storage.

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
assets/         外部规则与 Skill 的只读注册、指纹和上下文组装 / Read-only source catalog and context assembly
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

`examples/adopter-scaffold/` 说明新项目采用骨架的用途与边界；实际项目使用 `kernel init <directory>` 生成，不需要复制示例目录。

`examples/delivery-board/` 是可直接启动的独立前后端 Demo。它的后端通过 Go SDK 调用 Kernel，前端只调用 Demo 后端，验证动作会返回 Kernel 审计证据：

```powershell
pwsh .\scripts\ps1\start-delivery-board-demo.ps1
```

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

发布、分支和 GitHub 远端接入规则见 `docs/发布与版本治理.md`。

Run before committing:

```powershell
pwsh .\scripts\ps1\verify-contracts.ps1
```

Release, branch, and GitHub remote rules are documented in `docs/发布与版本治理.md`.

## Host 与工作流 / Host and Workflow

v0.2 提供独立 Host 能力注册、确定性 DAG 工作流执行器、L0-L3 / 5S 证据评估，以及 `kernel` CLI。

工作流通过 `POST /v1/workflows/execute` 执行。每个步骤仍经过与单命令相同的策略、确认、幂等、审计与证据校验；v0.2 支持 `dependsOn`、受限的 `result.<stepId>.<field> == '<value>'` 条件和逆序补偿。调度保持确定性的顺序执行，不是并行引擎；恢复由稳定的步骤幂等键提供，不是已持久化的工作流状态机。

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

v0.2 provides independent Host capability registration, a deterministic DAG
workflow executor, L0-L3 / 5S evidence assessment, and the `kernel` CLI.

Linear workflows can also run through `POST /v1/workflows/execute`. Each step
uses the same policy, confirmation, idempotency, audit, and evidence controls
as direct command execution; v0.2 supports dependencies, a restricted result
condition, and reverse compensation. It is deliberately not a parallel or
persisted workflow-state engine.

`examples/standalone-saas/` is a Host and Workflow example with no external-system dependency.

## Go SDK

`sdk/go/` is a small Go SDK for the public HTTP API: health, capabilities,
Hosts, governance, commands, workflows, and audit reads. It does not embed
adapters, domain rules, credentials, or external-project paths.

## 协议适配与生产治理 / Protocol Adapters and Production Governance

- `POST /mcp` 提供 MCP JSON-RPC 的 `initialize`、`tools/list`、`tools/call`；所有调用仍回到 Kernel 网关，不允许 MCP 绕过策略。配置显式 Host 清单后，MCP 仅暴露清单中已激活且策略一致的命令；未声明、未激活或策略不一致的命令不能通过 MCP 列出或调用。工作流在具备独立的声明与验证模型前不会在该模式下暴露。
- `contracts/proto/kernel-v0.2.proto` 是 gRPC/Protobuf 契约源。仓库尚未在未安装 `protoc` 的环境假装提供运行中的 gRPC 服务。
- `kernel execute` 与 `kernel execute-workflow` 可用 JSON 请求文件调用 HTTP 网关，是可自动化的 CLI 适配器。
- Webhook 默认关闭。只有同时设置 `AI_KERNEL_WEBHOOK_URL` 与 `AI_KERNEL_WEBHOOK_HMAC_SECRET` 才会异步发送已完成的证据事件；调用失败不会改变已经成功的命令结果。
- 默认 `development` 身份模式仅用于本地示例。生产可使用 `AI_KERNEL_AUTH_MODE=static-bearer`，或使用 `AI_KERNEL_AUTH_MODE=oidc-jwks` 接入外部 OIDC。OIDC 模式严格验证 RS256 JWT 的 `kid`、JWKS 公钥签名、`iss`、`aud`、`exp` 和可选 `nbf`，再从已验证 claims 映射 subject、tenant 和 roles，并拒绝请求体冒充身份。必填配置为 `AI_KERNEL_OIDC_JWKS_URL`、`AI_KERNEL_OIDC_ISSUER`、`AI_KERNEL_OIDC_AUDIENCE`；`AI_KERNEL_OIDC_TENANT_CLAIM` 与 `AI_KERNEL_OIDC_ROLES_CLAIM` 默认为 `tenant_id`、`roles`。JWKS 缓存最多 5 分钟，未知 `kid` 会立即刷新一次。
- `AI_KERNEL_POLICY_FILE` 可将每个活跃命令的角色、确认和限流策略冻结为文件。限流是进程内、按 tenant + subject + command 的窗口计数。默认幂等由本地审计记录重放提供；可设置 `AI_KERNEL_IDEMPOTENCY_MODE=redis-claim`，并提供 `AI_KERNEL_SCHEDULER_REDIS_ADDRESS`，在外部命令执行前用 Redis 原子占用 `idempotencyKey`，完成后保存可重放结果。`AI_KERNEL_IDEMPOTENCY_REDIS_KEY` 可覆盖键前缀，`AI_KERNEL_IDEMPOTENCY_PENDING_TTL_SECONDS` 控制处理中占用 TTL。
- Scheduler 默认也是本地单节点 JSON 存储。配置 `AI_KERNEL_SCHEDULER_NODE_ID` 后，Gateway 会取得持久化节点所有权围栏，并以 `AI_KERNEL_SCHEDULER_COORDINATOR_TTL_SECONDS`（默认 15 秒）续期；其他节点只能在租约到期后以更高 epoch 接管。该围栏只保护 Scheduler 控制状态，不授予 Worker 执行外部能力的权限。本地 JSON 后端没有跨进程原子比较交换，不能作为生产多节点高可用部署的共享存储；生产适配器必须提供原子租约/epoch 写入。
- 可设置 `AI_KERNEL_SCHEDULER_COORDINATOR_MODE=redis-lease`，并提供 `AI_KERNEL_SCHEDULER_REDIS_ADDRESS`、可选的 `AI_KERNEL_SCHEDULER_REDIS_KEY`、`AI_KERNEL_SCHEDULER_REDIS_PASSWORD`、`AI_KERNEL_SCHEDULER_REDIS_TLS=true`，以 Redis Lua 脚本取得原子 Scheduler 写入者租约和单调 epoch。该适配器只解决协调租约；Mission、TaskGraph、TaskRun、Scheduler 任务状态仍默认使用本地 JSON，`GET /v1/governance/status` 会明确报告状态模式。因此它是共享状态改造的前置能力，不是完整多节点 Scheduler HA。
- 可设置 `AI_KERNEL_MISSION_STATE_MODE=redis-cas`、`AI_KERNEL_TASKGRAPH_STATE_MODE=redis-cas`、`AI_KERNEL_SCHEDULER_STATE_MODE=redis-cas`、`AI_KERNEL_TASKRUN_STATE_MODE=redis-cas`、`AI_KERNEL_REVIEW_STATE_MODE=redis-cas`，分别将 Mission 事件/outbox、TaskGraph、Scheduler 任务集合、TaskRun/审批/检查点/效果/补偿/租约、ReviewDecision/ClosureRecord/EvidenceBundle 迁移到 Redis 版本化 CAS；对应的 `AI_KERNEL_*_REDIS_STATE_KEY` 可覆盖默认状态键。这些模式都会拒绝陈旧版本写入并在控制操作前刷新共享状态。配合 `AI_KERNEL_IDEMPOTENCY_MODE=redis-claim` 后，外部命令执行前幂等占用也可跨 Gateway 生效。`AI_KERNEL_AUDIT_STATE_MODE=redis-cas` 可将审计链快照迁移到 Redis CAS，并在 CAS 冲突后按最新链头重算 sequence/hash/signature；这属于共享审计链状态，不等于远端不可变存储、公证时间戳或公钥不可抵赖。治理状态中的 `sharedTaskState` 只有在 Scheduler 与 TaskRun 均启用共享状态时才为 `true`，且不代表完整生产 HA。
- `POST /v1/task-runs/{taskRunID}/review-decisions` 与 `POST /v1/task-runs/{taskRunID}/closure-records` 提供中立的 ReviewDecision / ClosureRecord 控制记录。接受审查必须由已成功的 reviewer TaskRun 对同图且直接依赖的已成功目标 TaskRun 提交，并满足 TaskGraph 声明的全部必需 EvidenceBundle 项；integrator 只能在依赖该已接受审查的已成功 TaskRun 上登记闭环。Kernel 保存审查与闭环证据，不判断代码质量、不进行模型推理，也不替运行时执行工作、审查或集成。
- `GET /healthz` 是唯一保持匿名的运行探针；`/v1/*` 和 `/mcp` 在 `static-bearer` 模式下都需要 Bearer Token。Go SDK 使用 `sdk.WithBearerToken(...)`，CLI 使用 `AI_KERNEL_BEARER_TOKEN`，控制台令牌只保存在当前浏览器会话。

单节点容器部署、审计卷与安全配置见 `docs/部署指南.md`，模板位于 `deploy/docker/`。

## 下一步 / Next Step

在目标系统提供稳定、领域归属明确的命令入口后再接入真实适配器。初始接入应保持低风险：两个只读操作，以及一个必须明确确认的非破坏性动作。

Add the first real adapter only after the target system exposes a stable, domain-owned command endpoint. The initial integration should remain low-risk: two read-only operations and one explicitly confirmed non-destructive action.
