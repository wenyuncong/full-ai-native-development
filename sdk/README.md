# SDKs

All SDKs call the same public HTTP contract. They do not embed domain rules,
Bridge credentials, fixed project paths, or business state.

| Language | Location | Runtime verification |
| --- | --- | --- |
| Go | `sdk/go` | Go tests |
| Java | `sdk/java/KernelClient.java` | Java syntax compile where JDK is available |
| Python | `sdk/python/kernel_client.py` | Standard-library source |
| Node | `sdk/node/kernel-client.mjs` | Node module syntax |
| .NET | `sdk/dotnet/KernelClient.cs` | Standard HttpClient source |

All clients expose health, Host directory, audit-chain status, external
rule/Skill source summaries, direct command execution, and workflow execution.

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
