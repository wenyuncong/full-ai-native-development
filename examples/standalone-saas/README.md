# 独立 SaaS 示例

该示例不依赖 GERP、AI-OS 或任何外部运行时。

- `host-manifest.json`：声明宿主可提供的能力。
- `workflow.json`：声明一个只读预检工作流。
- 该结构可由任意 SaaS、客户项目或本地程序复用。

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel validate .\examples\standalone-saas
pwsh .\scripts\ps1\start-kernel-gateway.ps1 `
  -HostManifest .\examples\standalone-saas\host-manifest.json `
  -StandaloneSaaSRoot .\examples\standalone-saas
```

`kernel-status.json` 是该独立 SaaS 样例拥有的只读运行态事实。启动参数显式启用后，可执行 `example.workspace.status.read`；它仍经过 Kernel 的策略、幂等、审计与证据控制。
