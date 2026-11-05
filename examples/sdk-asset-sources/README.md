# 多语言 SDK 来源摘要与任务上下文示例

四个示例默认调用同一条 Kernel 只读接口：`GET /v1/assets/sources`。SDK 同时提供 `POST /v1/tasks/context`，用于按 `taskId` 获取一个已声明任务的受限上下文。

它们只读取来源清单，不复制规则正文到前端或 SDK。Node 与 Python 示例输出来源摘要；Java 与 .NET 示例输出同一只读接口的 JSON，供接入项目使用自身已采用的 JSON 库再做展示。

任务上下文应由项目后端或智能体运行时调用，例如 Node：

```javascript
const context = await client.taskContext({ taskId: "task-demo" })
```

它要求与网关相同的认证策略，只返回当前任务的范围、真相、能力与运行态证据，不能作为读取完整项目地图或绕过执行治理的通道。

先启动 Kernel 或交付看板 Demo：

```powershell
pwsh .\scripts\ps1\start-delivery-board-demo.ps1
```

随后按各语言运行：

```powershell
node .\examples\sdk-asset-sources\node.mjs
$env:PYTHONPATH = (Get-Location).Path
python .\examples\sdk-asset-sources\python.py
javac -d .\temp\sdk-java .\sdk\java\KernelClient.java .\examples\sdk-asset-sources\java\AssetSourcesExample.java
java -cp .\temp\sdk-java AssetSourcesExample
```

.NET SDK 与示例均为独立 .NET 8 项目；已安装 .NET SDK 时可运行：

```powershell
dotnet run --project .\examples\sdk-asset-sources\dotnet\AssetSourcesExample.csproj
```

设置 `AI_KERNEL_TASK_ID=task-demo` 后，上述示例会改为调用 `POST /v1/tasks/context` 并输出该任务的受限上下文，而不是来源摘要。
