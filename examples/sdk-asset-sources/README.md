# 多语言 SDK 来源摘要示例

四个示例都调用同一条 Kernel 只读接口：`GET /v1/assets/sources`。

它们只读取来源清单，不复制规则正文到前端或 SDK。Node 与 Python 示例输出来源摘要；Java 与 .NET 示例输出同一只读接口的 JSON，供接入项目使用自身已采用的 JSON 库再做展示。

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

.NET 示例为单文件源码，用现有应用项目引用 `sdk/dotnet/KernelClient.cs` 后运行即可。
