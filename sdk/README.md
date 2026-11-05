# SDKs

All SDKs call the same public HTTP contract. They do not embed domain rules,
Bridge credentials, fixed project paths, or business state.

| Language | Location | Runtime verification |
| --- | --- | --- |
| Go | `sdk/go` | Go tests |
| Java | `sdk/java/KernelClient.java` | Java syntax compile where JDK is available |
| Python | `sdk/python/kernel_client.py` | Standard-library source |
| Node | `sdk/node/kernel-client.mjs` | Node module syntax |
| .NET | `sdk/dotnet/AiDevelopmentKernel.Sdk.csproj` | .NET 8 project build where SDK is available |
| C | `sdk/c` | Project-owned HTTP callback |
| C++ | `sdk/cpp` | C++17 wrapper over the C callback boundary |

All clients expose health, Host directory, audit-chain status, external
rule/Skill source summaries, bounded task context, direct command execution,
and workflow execution.

The published-package metadata is versioned with the Kernel contract:

| Language | Package metadata |
| --- | --- |
| Node | `sdk/node/package.json` |
| Python | `sdk/python/pyproject.toml` |
| Java | `sdk/java/pom.xml` |
| .NET | `sdk/dotnet/AiDevelopmentKernel.Sdk.csproj` |

Run the transparent local verification gate:

```powershell
pwsh .\scripts\ps1\install-dotnet-sdk.ps1
pwsh .\scripts\ps1\verify-sdk-compatibility.ps1
pwsh .\scripts\ps1\verify-sdk-compatibility.ps1 -RequireAll
```

The first command reports every available toolchain without treating missing
tooling as success. `-RequireAll` is intentionally blocked until every
published SDK has a real local build or syntax verification path. For .NET,
the gate reports source/package/example consistency separately from the
release-grade `dotnet build`, so a missing .NET SDK remains visible as a build
environment blocker instead of being counted as a passed compiler check.

## 来源摘要 / Asset Source Summary

每种 SDK 都提供同一条只读能力：

| Language | Method |
| --- | --- |
| Go | `AssetSources(ctx)` |
| Node | `assetSources()` |
| Python | `asset_sources()` |
| Java | `assetSources()` |
| .NET | `AssetSourcesAsync()` |

它读取 `GET /v1/assets/sources`，返回外部来源的可用性、只读属性、Git 指纹和正式 Skill 数量。SDK 只读取来源清单；任务上下文和 Skill 正文仍应由后端或智能体运行时按需请求，不能直接放入浏览器前端。

## 任务上下文 / Task Context

每种 SDK 都提供 `POST /v1/tasks/context` 的对应方法：

| Language | Method |
| --- | --- |
| Go | `TaskContext(ctx, sdk.TaskContextRequest{TaskID: "..."})` |
| Node | `taskContext({ taskId: "..." })` |
| Python | `task_context({"taskId": "..."})` |
| Java | `taskContext("{\"taskId\":\"...\"}")` |
| .NET | `TaskContextAsync(new { taskId = "..." })` |

接口要求认证，且只返回请求任务自身的范围、真相、能力、按需来源上下文与关联运行态证据。网关使用启动时的只读来源快照，重启后才刷新来源内容。它不返回其他任务、目标或历史证据；SDK 也不应把返回的规则或 Skill 正文直接发送到浏览器。
