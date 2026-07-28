# 独立 SaaS 示例

该示例不依赖 GERP、AI-OS 或任何外部运行时。

- `host-manifest.json`：声明宿主可提供的能力。
- `workflow.json`：声明一个只读预检工作流。
- 该结构可由任意 SaaS、客户项目或本地程序复用。

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel validate .\examples\standalone-saas
pwsh .\scripts\ps1\start-kernel-gateway.ps1 `
  -HostManifest .\examples\standalone-saas\host-manifest.json
```

Host 清单仅供治理目录与兼容性校验使用。实际执行仍需由宿主提供对应 Adapter，并经过 Kernel 的策略、确认、审计与证据控制。
