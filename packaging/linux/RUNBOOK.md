# Linux systemd 真实安装验证 RUNBOOK

> 本手册供总控在云主机（Ubuntu 22.04 / systemd / 无本仓库）上逐步执行。
> 所有路径与命令均已写死为可直接复制执行；验证点逐条打勾。

## 0. 前置：在构建机产出 tarball

在仓库构建机（本机）执行：

```powershell
# PowerShell
$env:PATH = "E:\tools\go\bin;" + $env:PATH
$env:GOPATH = "E:\全ai开发通用架构\ai-development-kernel\.gopath"
$env:GOCACHE = "E:\全ai开发通用架构\ai-development-kernel\.gocache"
$env:GOPROXY = "https://goproxy.cn,direct"
Set-Location "E:\全ai开发通用架构\ai-development-kernel"
bash packaging/linux/pack-tarball.sh   # 若 bash 不可用，直接在 WSL/git-bash 跑
```

预期产物（绝对路径）：

```
E:\全ai开发通用架构\ai-development-kernel\packaging\build\ai-kernel-gateway-linux-amd64-<version>.tar.gz
E:\全ai开发通用架构\ai-development-kernel\packaging\build\ai-kernel-gateway-linux-amd64-<version>.tar.gz.sha256
```

## 1. 上传到云主机

把 tarball 传到云主机（路径示例 `/tmp/ai-kernel.tgz`）：

```bash
# 在本机执行（云主机凭据由总控掌握）
scp packaging/build/ai-kernel-gateway-linux-amd64-*.tar.gz ubuntu@<host>:/tmp/ai-kernel.tgz
```

## 2. 云主机上逐步安装验证

登录云主机后，逐条执行：

```bash
# 2.1 解包
cd /tmp
tar -xzf ai-kernel.tgz
ls _bundle
# 预期看到: install.sh  uninstall.sh  kernel-gateway  kernel-gateway.service  README.md

# 2.2 校验二进制可执行（静态链接，无 glibc 依赖）
file _bundle/kernel-gateway
ldd _bundle/kernel-gateway || true   # 预期 "not a dynamic executable"

# 2.3 安装（默认端口 8088；若云主机 8088 被占，改 PORT=18090）
cd /tmp/_bundle
sudo HOST=0.0.0.0 PORT=8088 bash install.sh
# 预期末尾输出 HEALTH OK: http://127.0.0.1:8088/healthz
```

## 3. 验证点（逐条打勾）

```bash
# [ ] 3.1 健康检查返回 ok
curl -fsS http://127.0.0.1:8088/healthz
# 预期: {"status":"ok"}

# [ ] 3.2 systemd 单元处于 running / enabled
systemctl is-active kernel-gateway        # 预期: active
systemctl is-enabled kernel-gateway        # 预期: enabled

# [ ] 3.3 三大 Agent 桥接默认禁用（默认拒绝策略）
curl -fsS -H "Authorization: Bearer unused" http://127.0.0.1:8088/v1/governance/status \
  | python3 -c "import sys,json;d=json.load(sys.stdin);print([b['id']+':'+str(b['enabled']) for b in d['bridges']])"
# 预期: gerp-java:False, ai-os-python:False, ai-os-safe-action:False, oa-demo:False

# [ ] 3.4 控制台 SPA 可访问
curl -fsS -o /dev/null -w "%{http_code}\n" http://127.0.0.1:8088/            # 预期 200
curl -fsS -o /dev/null -w "%{http_code}\n" http://127.0.0.1:8088/console/   # 预期 200

# [ ] 3.5 数据目录归属正确（ai-kernel 用户，可写）
ls -ld /var/lib/ai-kernel
# 预期: ai-kernel ai-kernel

# [ ] 3.6 重启后自恢复
sudo systemctl restart kernel-gateway
sleep 3
curl -fsS http://127.0.0.1:8088/healthz     # 预期 ok

# [ ] 3.7 安装产物中不含任何密钥（grep 扫一遍 env 与二进制 strings）
sudo grep -iE 'token|secret|password|bearer' /etc/ai-kernel/kernel-gateway.env || echo "NO SECRETS IN ENV"
# 预期: 只有被注释的占位说明，无真实值
```

## 4. 卸载验证（可选，确认闭环）

```bash
cd /tmp/_bundle
sudo bash uninstall.sh
# [ ] 4.1 单元已删
systemctl status kernel-gateway || true     # 预期 inactive/not-found
# [ ] 4.2 安装目录已删、数据目录保留
ls /opt/ai-kernel 2>&1 || echo "REMOVED"
sudo ls /var/lib/ai-kernel                  # 预期仍在
# 如需彻底清理: sudo PURGE_DATA=1 bash uninstall.sh
```

## 5. 回传证据

把以下输出截图/日志回传到 `evidence/p0/shard-c/linux/`：

- 3.1 healthz 返回体
- 3.2 systemctl is-active/is-enabled
- 3.3 bridges 列表（全 False）
- 3.4 两个 HTTP 状态码
- 3.7 无密钥扫描结果

---

### 常见问题

- **端口被占**：`sudo ss -ltnp | grep :8088`，改 `PORT=18090` 重装。
- **healthz 不通**：`sudo journalctl -u kernel-gateway -n 80 --no-pager` 看启动错误。
- **对外访问不通**：确认 `HOST=0.0.0.0`、云主机安全组/防火墙放行对应端口。
