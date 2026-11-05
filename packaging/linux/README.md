# Linux 服务器版（单二进制 + systemd）

面向 Ubuntu/Debian 等使用 systemd 的 Linux 服务器，交付物是一个 **tarball**：
预编译的静态二进制（`CGO_ENABLED=0`，无 glibc 依赖）+ `install.sh` +
`uninstall.sh` + systemd 单元模板 + 说明。目标机器只要有 `systemd`、`curl`、
`bash`，不需要 Go、Node 或任何运行时。

## 目录内容

| 文件 | 作用 |
| --- | --- |
| `build.sh` | 在构建机上交叉编译出 `kernel-gateway-linux-amd64`（幂等） |
| `pack-tarball.sh` | 调用 build.sh 并产出可分发 tarball + sha256 |
| `install.sh` | 建专用系统用户、装二进制、写 EnvironmentFile、装 systemd 单元、启动并健康检查 |
| `uninstall.sh` | 停服务、删单元/安装目录/配置；默认保留数据目录 |
| `kernel-gateway.service` | systemd 单元模板（安装时由 install.sh 替换路径） |
| `README.md` | 本文件 |
| `RUNBOOK.md` | 云主机真实 systemd 安装的逐步验证手册 |

## 在构建机上产出 tarball

```bash
# 在仓库根（或任意位置，脚本自动定位）执行
bash packaging/linux/pack-tarball.sh
# 产物：packaging/build/ai-kernel-gateway-linux-amd64-<version>.tar.gz
```

## 在目标服务器上安装

```bash
# 1. 上传并解包
tar -xzf ai-kernel-gateway-linux-amd64-*.tar.gz
cd _bundle   # 解出的目录名

# 2. 安装（默认 /opt/ai-kernel、/var/lib/ai-kernel、端口 8088）
sudo bash install.sh

# 3. 验证
curl -fsS http://127.0.0.1:8088/healthz        # {"status":"ok"}
systemctl status kernel-gateway --no-pager
# 控制台（绑定 127.0.0.1 时用 SSH 隧道；对外暴露改 HOST=0.0.0.0）
```

## 参数（全部可用环境变量覆盖，无硬编码路径）

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `INSTALL_DIR` | `/opt/ai-kernel` | 二进制目录（只读） |
| `DATA_DIR` | `/var/lib/ai-kernel` | 审计/状态/日志（可写，属 ai-kernel 用户） |
| `CONFIG_DIR` | `/etc/ai-kernel` | `kernel-gateway.env` |
| `HOST` | `127.0.0.1` | 监听网卡 |
| `PORT` | `8088` | 监听端口 |
| `SERVICE_NAME` | `kernel-gateway` | systemd 单元名 |
| `RUN_USER` | `ai-kernel` | 专用系统用户 |
| `SKIP_START=1` | 关 | 只装不启动 |

示例（对外暴露、换端口）：

```bash
sudo HOST=0.0.0.0 PORT=18090 bash install.sh
```

## 安全默认值（无凭证 = 默认拒绝）

- 包内**不含任何密钥**；`kernel-gateway.env` 只写监听地址和数据路径。
- 三大 Agent 接入骨架（GERP Java、AI-OS Python runtime/safe-action、OA demo）
  在未设置对应 `AI_KERNEL_*` 环境变量时全部 `Enabled=false`（默认拒绝）。
- 需要启用某桥接时，编辑 `/etc/ai-kernel/kernel-gateway.env` 加入凭证后
  `sudo systemctl restart kernel-gateway`。
- 生产环境请把 `AI_KERNEL_AUTH_MODE` 设为 `static-bearer` 或 `oidc-jwks`
  （当前默认 `development` 仅适合本机/内网验证）。

## 卸载

```bash
sudo bash uninstall.sh            # 保留 /var/lib/ai-kernel 数据
sudo PURGE_DATA=1 bash uninstall.sh   # 连数据一起删
```

> deb/rpm 包为后续可选交付项；当前以 tarball 为准，安装脚本已覆盖 systemd
> 环境下的全部安装/卸载闭环。
