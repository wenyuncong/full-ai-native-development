# Windows 单二进制安装包（Windows amd64）

把 AI Development Kernel 网关打成**一个自包含 EXE**：治理控制台 SPA 通过
`go:embed`（构建标签 `spa_embed`）内嵌进二进制，目标机器**不需要 Go、不需要
Node、不需要任何外部运行时**，从零安装到控制台可访问只需要 PowerShell。

## 目录内容

| 文件 | 作用 |
| --- | --- |
| `build.ps1` | 在仓库里构建出内嵌 SPA 的 `kernel-gateway.exe`（幂等、可重复执行） |
| `install.ps1` | 拷贝二进制、建数据目录、生成启动器、注册开机自启计划任务并健康检查 |
| `uninstall.ps1` | 停止并注销计划任务、删除安装目录；默认保留数据目录 |

## 快速开始（在仓库构建机上）

```powershell
# 1. 构建（产物在 packaging/build/kernel-gateway.exe）
pwsh -File packaging/windows/build.ps1

# 2. 在干净机器上安装（默认 C:\Program Files\AIKernel，端口 8088）
pwsh -File packaging/windows/install.ps1 `
  -ExePath packaging\build\kernel-gateway.exe -StartNow

# 3. 访问
#    健康检查 : http://127.0.0.1:8088/healthz   -> {"status":"ok"}
#    控制台   : http://127.0.0.1:8088/          （内嵌 SPA）
#               http://127.0.0.1:8088/console/  （传统控制台）
```

## 参数（全部可配，无硬编码绝对路径）

`install.ps1`：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-ExePath` | （必填） | 预构建的 `kernel-gateway.exe` |
| `-InstallDir` | `C:\Program Files\AIKernel` | 二进制 + 启动器目录 |
| `-DataDir` | `C:\ProgramData\AIKernel\data` | 审计/任务状态/日志（与安装目录分离，Program Files 保持只读） |
| `-ListenHost` | `127.0.0.1` | 监听网卡；对外暴露改为 `0.0.0.0` |
| `-Port` | `8088` | 监听端口 |
| `-ServiceName` | `AIKernelGateway` | 计划任务名 |
| `-NoService` | 关闭 | 只落文件，不注册计划任务 |
| `-StartNow` | 关闭 | 注册后立即启动并等待 `/healthz=ok` |

`uninstall.ps1`：`-InstallDir`、`-DataDir`、`-ServiceName` 与安装时一致；
加 `-PurgeData` 才会删除数据目录。

## 服务注册方式

采用**计划任务**而非 SCM 服务：网关是普通控制台程序，未实现 Windows 服务
控制处理器，直接 `sc.exe create` 会被 SCM 在超时后杀掉。计划任务以 SYSTEM、
开机触发、崩溃自动重启 3 次，是 Windows 自带、零依赖的后台运行方案。

启动器 `InstallDir\Start-KernelGateway.ps1` 由安装脚本自动生成，把所有
`AI_KERNEL_*` 环境变量写成**解析后的绝对路径**，计划任务直接调用它。

## 安全默认值（无凭证 = 默认拒绝）

包内**不携带任何密钥**。安装后默认：

- 认证模式 `development`（本机开发用途；对外暴露前请配置
  `AI_KERNEL_AUTH_MODE=static-bearer` 或 `oidc-jwks`）。
- 三大 Agent 接入骨架（GERP Java、AI-OS Python runtime/safe-action、OA demo）
  全部 `Enabled=false`，直到在启动器里配上对应 `AI_KERNEL_*` 凭证。
- 审计日志落在 `DataDir\audit.jsonl`，可写 `AI_KERNEL_AUDIT_HMAC_SECRET` 启用签名链。

需要启用某个 Agent 桥接时，编辑启动器里对应的环境变量后重启计划任务即可
（配置路径由 Shard A/B 落地后再对接；当前为占位结构）。

## 重复执行 / 幂等

- `build.ps1`：覆盖输出 EXE，可反复跑。
- `install.ps1`：重复执行会先删除旧计划任务、覆盖二进制与启动器，**不删数据**。
- `uninstall.ps1`：计划任务/安装目录不存在时不报错误。
