# 全 AI 原生开发架构进度与发布准备

## 当前定位

AI Development Kernel 是中立的全 AI 原生开发控制面。它提供 AI 可识别项目声明、Project Map、Host 能力声明、Agent Adapter、Mission、TaskGraph、TaskRun、调度、审查闭环、审计、证据、验证和多语言 SDK。

它不承担模型推理、Agent 思考、训练、规划内部状态或采用项目的领域真相。AI-OS、Codex、Claude、GPT、本地模型和其他运行时通过契约接入。

## 已完成能力

- AI-native project 标准与 `ai-native-project.json`。
- Project Map、Host manifest、Workflow、Agent Adapter 标准。
- Mission、TaskGraph、TaskRun、Scheduler、Review/Closure、Audit 控制状态。
- Redis CAS 共享状态：Mission、TaskGraph、Scheduler、TaskRun、Review、Audit。
- Redis idempotency claim：pending 围栏、completed replay、abort 后重新 claim。
- 审计链：本地 SHA-256 追加链、可选 HMAC、锚点、归档、Redis CAS 冲突后重算 sequence/hash/signature。
- 多语言 SDK：Go、Node、Python、Java、.NET。
- 独立采用样例：Delivery Board。
- 可复制采用模板：`examples/adopter-scaffold/template`。

## 当前发布门禁

```powershell
pwsh .\scripts\ps1\install-dotnet-sdk.ps1 -SkipInstall
pwsh .\scripts\ps1\verify-sdk-compatibility.ps1 -RequireAll
pwsh .\scripts\ps1\verify-third-party-adoption.ps1
pwsh .\scripts\ps1\run-local-benchmark.ps1
pwsh .\scripts\ps1\verify-kernel-self-adoption.ps1 -RequireAllSdk
& "C:\Program Files\Go\bin\go.exe" test ./... -count=1
git diff --check
```

## 当前发布包

本地发布包可通过以下命令生成：

```powershell
pwsh .\scripts\ps1\package-release.ps1
```

一键一致性认证：

```powershell
pwsh .\scripts\ps1\verify-conformance.ps1 -IncludeEnvironment
```

版本化产物位于 `dist/<version>/`，包括源码包、Windows 运行包、SDK 包、发布清单、SHA-256 校验和发布证据。该产物可用于本地分发、第三方试用和采用验证，但仍属于本地 release candidate 证据，不等同于生产 HA 或公开公证发布。

## 当前可宣称

- 已具备可验证的全 AI 原生项目控制面底座。
- 已具备任何项目可采用的标准声明、模板、SDK 和验证入口。
- 已具备第三方 Agent/项目采用样例和自动化门禁。
- 已具备共享控制状态的基础故障注入证据。
- 已具备多语言 SDK 发布级本地验证。

## 当前不可过度宣称

- 不能宣称完整生产多节点 HA。
- 不能宣称远端不可变审计、公证时间戳或公钥不可抵赖。
- 不能宣称已经有外部独立组织生产采用。
- 不能宣称 Kernel 负责模型推理、Agent 思考、训练或项目领域规则。

## 下一阶段

1. 使用真实 Redis 或兼容存储做多进程 Gateway 压测。
2. 输出公开 benchmark 报告和方法说明。
3. 引入至少一个仓库外独立项目作为采用证明。
4. 增加容器发布、SBOM、签名和安全基线扫描。
5. 冻结 release 分支并生成版本化 release evidence。
