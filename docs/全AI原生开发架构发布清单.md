# 全 AI 原生开发架构发布清单

## 本地发布

执行一致性认证：

```powershell
pwsh .\scripts\ps1\verify-conformance.ps1 -IncludeEnvironment
```

生成发布包：

```powershell
pwsh .\scripts\ps1\package-release.ps1
```

本地发布必须生成：

- `dist/<version>/ai-development-kernel-<version>-source.zip`
- `dist/<version>/ai-development-kernel-<version>-windows-amd64.zip`
- `dist/<version>/ai-development-kernel-<version>-sdk.zip`
- `dist/<version>/release-manifest.json`
- `dist/<version>/checksums.sha256`
- `dist/<version>/release-evidence.json`

## 采用发布

采用方需要验证：

- AI 原生项目声明存在并可验证。
- Project Map 声明目标、真相边界、能力、任务和证据。
- Host manifest 声明原子能力。
- Agent Adapter 声明原生或第三方智能体运行时接入。
- Mission 与 TaskGraph 是有效的中立控制记录。
- SDK 或 Bridge 通过 Kernel 契约接入，不复制 Kernel 源码。
- 完成工作后生成可追溯证据。

## 可选生产证据

以下项目需要额外本机或外部环境支持：

- 容器镜像构建与运行冒烟。
- 真实 Redis 或兼容共享状态验证。
- SBOM 生成。
- 发布产物签名。
- 仓库外独立采用证据。
- 公开 benchmark 方法与结果。

如果本机不具备工具，应在环境报告里保持 blocked，不应宣称完成。
