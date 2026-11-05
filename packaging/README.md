# packaging/ — Kernel 两种安装即用打包形态

P0 / WP0-3 产物。把 `cmd/kernel-gateway`（治理控制台 SPA 已通过 `go:embed`
内嵌）打成两种**安装即用**的形态：

| 形态 | 目录 | 产物 |
| --- | --- | --- |
| Windows 单二进制 EXE | `windows/` | `kernel-gateway.exe` + `install.ps1` / `uninstall.ps1`（计划任务自启） |
| Linux 服务器版（tarball） | `linux/` | 静态二进制 + `install.sh` / `uninstall.sh` + `kernel-gateway.service`（systemd） |

构建产物统一落到 `build/`（与脚本同级）。

## 统一约定

- 默认端口 **8088**，健康检查 **`/healthz`**（返回 `{"status":"ok"}`，无认证），
  控制台 **`/console/`**（传统）与 `/`（内嵌 SPA，`AI_KERNEL_UI=spa`）。
- 所有安装脚本**参数化**：安装目录、数据目录、端口、监听网卡均可覆盖，
  无硬编码绝对路径。
- **默认拒绝**：包内不含任何密钥；GERP / AI-OS / OA-demo 三大 Agent 接入骨架
  在未配凭证时全部禁用。配置路径对接 Shard A/B（当前为占位结构，见各 README）。
- 安装/卸载脚本幂等、可重复执行。

## 快速构建

```powershell
# Windows EXE
pwsh -File packaging/windows/build.ps1

# Linux tarball（交叉编译）
bash packaging/linux/pack-tarball.sh
```

## 验证证据

Windows 干净安装实测日志与浏览器截图见 `evidence/p0/shard-c/`；
Linux 云主机 systemd 验证按 `linux/RUNBOOK.md` 执行。
