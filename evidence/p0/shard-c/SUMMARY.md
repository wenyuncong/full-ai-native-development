# WP0-3 Kernel 打包形态 — 实测证据汇总

Shard C 产出，时间 2026-11-05。

## 文件清单（绝对路径）

源码产物（`E:\全ai开发通用架构\ai-development-kernel\`）：

- `packaging\README.md`
- `packaging\windows\build.ps1` — 构建内嵌 SPA 单 EXE（幂等）
- `packaging\windows\install.ps1` — 参数化安装 + 计划任务自启 + 健康检查
- `packaging\windows\uninstall.ps1` — 停止/注销/删安装目录（默认保留数据）
- `packaging\windows\README.md`
- `packaging\linux\build.sh` — GOOS=linux GOARCH=amd64 交叉编译
- `packaging\linux\install.sh` — 建系统用户、装二进制、写 EnvironmentFile、装 systemd 单元、健康检查
- `packaging\linux\uninstall.sh`
- `packaging\linux\kernel-gateway.service` — systemd 单元模板（路径占位符）
- `packaging\linux\pack-tarball.sh` — 产出 tarball + sha256
- `packaging\linux\README.md`
- `packaging\linux\RUNBOOK.md` — 云主机 systemd 验证逐步手册

构建产物（`packaging\build\`）：

- `kernel-gateway.exe`（Windows amd64，13,831,168 字节，内嵌 SPA）
- `kernel-gateway-linux-amd64`（13,455,522 字节，CGO 关闭静态链接）
- `ai-kernel-gateway-linux-amd64-0.8.0.tar.gz`（5,007,138 字节）+ `.sha256`

## Windows 实测结果（干净安装全链路）

测试目录 `E:\tmp\clean-install-win`，端口 18090（8088 被既有进程占用，按要求换端口）。

| 步骤 | 结果 |
| --- | --- |
| install.ps1 安装（拷贝 EXE/建数据目录/生成启动器/注册计划任务） | 通过 |
| 计划任务启动为 SYSTEM、开机触发、崩溃自重启 | 通过 |
| `GET /healthz` | `{"status":"ok"}` |
| `GET /`（内嵌 SPA） | 200，685 字节 |
| `GET /console/`（传统控制台） | 200，19,395 字节 |
| `GET /console-spa/` | 200 |
| 三大 Agent 桥接默认状态 | `gerp-java=False, ai-os-python=False, ai-os-safe-action=False, oa-demo=False`（默认拒绝） |
| 认证模式 | `development`（无凭证默认） |
| 安装产物密钥扫描 | 启动器无 token/secret/password/bearer 真实值，仅注释占位 |
| uninstall.ps1 卸载 | 计划任务注销、安装目录删除、端口释放、进程退出 |
| 数据目录 | 默认保留（`-PurgeData` 才删） |

日志与截图：

- `win-01-install.log`、`win-05-uninstall.log`
- `win-02-verify.json`
- `win-03-console-spa.png`（SPA "AI 开发治理控制台"登录页真实渲染）
- `win-04-console-legacy.png`（传统控制台登录页真实渲染）

调试中修复的两个安装脚本 bug（已在脚本中改正）：
1. 生成的启动器误把 `$env:AI_KERNEL_*` 当当前环境变量求值（双引号字符串），改为单引号拼接字面量。
2. 启动器 `$ErrorActionPreference=Stop` 会把 Go 写到 stderr 的日志行在 PS5.1 下当成终止错误杀掉子进程，改为 `Continue`。

## Linux 产物与待验证项

- 交叉编译二进制与 tarball 已在本机产出（见上），tarball 内容校验通过：
  `_bundle/{kernel-gateway, install.sh, uninstall.sh, kernel-gateway.service, README.md}`。
- **待总控在云主机执行**：按 `packaging\linux\RUNBOOK.md` 逐步安装验证（healthz、systemd active/enabled、桥接全 False、SPA/console 200、无密钥扫描、卸载闭环）。
- 本 Shard 不直接登录云主机；RUNBOOK 已写死全部命令与验证点。

## 未完成项 / 边界说明

- deb/rpm 包未做（任务说明"如时间允许再补"）；当前 tarball + install.sh 已覆盖 systemd 安装闭环。
- 三大 Agent 接入的**具体配置文件路径**对接 Shard A/B：当前在 env 文件中以注释占位（`AI_KERNEL_GERP_*` / `AI_KERNEL_AIOS_*` / `AI_KERNEL_OA_DEMO_*`），默认全部禁用；待 Shard A/B 配置落地后在 README/env 中补齐真实路径。
- Linux 真实 systemd 安装未在本 Shard 执行，由总控按 RUNBOOK 验证。
- 未新增外部 Go 依赖，未修改 `cmd/`、`go.mod`、`scripts/`、`contracts/`、`console-spa/` 既有文件，未 git commit。
