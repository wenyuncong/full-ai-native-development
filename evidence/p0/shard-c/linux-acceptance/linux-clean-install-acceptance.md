# Linux 干净安装验收报告（WP0-3 / task#14）

- 验收时间：2026-11-05（UTC+8）
- 目标主机：Linux 云主机（Ubuntu 22.04.5，systemd 249.11）
- 交付物：单二进制 + install.sh + kernel-gateway.service + uninstall.sh（tgz，SPA 已内嵌）
- 版本：0.8.0（contracts/VERSION）

## 一、结论（先行）

在干净主机上从零完成「解包 → 安装 → 服务用户运行 → 健康检查 → 真实中文 SPA 可访问 →
默认拒绝/桥接全关 → 卸载闭环 → 再安装」的完整闭环，全部检查通过。

本验收过程中发现并修复了两个真实打包缺陷（见第四节），修复后重新构建并复验通过。

## 二、环境限制（如实标注）

该主机 PID 1 为 dumb-init（ByteFaaS 容器），**不是 systemd**。因此：

- `systemctl start/stop/enable/is-active/daemon-reload/restart` 无法在本容器真实执行
  （报错 "System has not been booted with systemd as init system"）。
- 已采用等价证据替代：
  1. `systemd-analyze verify` 对 unit 文件静态校验，exit=0、无任何告警；
  2. 以 unit 声明的同一服务用户（ai-kernel）、同一 WorkingDirectory、同一 EnvironmentFile
     手动运行等价进程，healthz 通过；
  3. 手动 kill 进程后重新拉起，验证可恢复（等价 restart 路径）；
  4. unit 指令已含 `Restart=on-failure`、`RestartSec=3`、`WantedBy=multi-user.target`。
- 真实 `systemctl is-active/enabled` 与开机自恢复需在以 systemd 为 PID 1 的主机补验。

## 三、验收项与结果

| # | 验收项 | 结果 | 证据 |
|---|---|---|---|
| 1 | 二进制静态链接、无动态依赖 | 通过 | file=statically linked；ldd=not a dynamic executable |
| 2 | 系统服务用户 ai-kernel | 通过 | uid=999，独立用户组 |
| 3 | 安装布局 /opt/ai-kernel、/etc/ai-kernel、/var/lib/ai-kernel | 通过 | install.sh 输出 |
| 4 | 以服务用户运行，healthz 200 | 通过 | `{"status":"ok"}`，进程属主 ai-kernel |
| 5 | 真实中文 SPA 可访问（非占位页） | 通过 | GET / 200，真实 index.html；/assets/*.js 200 |
| 6 | 无头浏览器渲染 SPA | 通过 | spa-login.png、fresh-install-spa.png |
| 7 | 外部凭证桥接默认全关（默认拒绝） | 通过 | 7 个外部桥 enabled=false，仅本地 aios-workspace 启用 |
| 8 | 审计哈希链可用 | 通过 | /v1/audit/chain enabled=true、valid=true |
| 9 | 数据目录最小权限 | 通过 | /var/lib/ai-kernel=0750 ai-kernel:ai-kernel |
| 10 | 安装目录归属 | 通过 | /opt/ai-kernel=root:ai-kernel |
| 11 | 无密钥落盘 | 通过 | 全目录密钥特征扫描无命中 |
| 12 | unit 静态校验 | 通过 | systemd-analyze verify exit=0 |
| 13 | 进程可恢复（等价 restart） | 通过 | kill 后重新拉起，healthz 恢复 |
| 14 | 卸载闭环（默认保留数据） | 通过 | unit/安装目录/配置目录移除，进程停止，数据保留 |
| 15 | 卸载 PURGE_DATA=1（清除数据） | 通过 | 数据目录一并删除 |
| 16 | 干净主机再次安装 | 通过 | 全新安装后 healthz/SPA/审计链全部通过 |

## 四、本阶段发现并修复的真实打包缺陷

1. **install.sh 可写路径重定向不完整**：method-pack、task-pack、review、user-store
   四类存储各有独立环境变量，但首版 install.sh 只重定向了 audit/anchor/mission/
   taskgraph/taskrun/scheduler 六个路径，导致服务用户在只读 /opt 下 mkdir 失败。
   修复：install.sh 补齐四个可写路径（AI_KERNEL_TASKPACK_PATH /
   AI_KERNEL_METHOD_PACK_PATH / AI_KERNEL_REVIEW_PATH / AI_KERNEL_USER_STORE_PATH），
   并创建对应数据子目录。

2. **交叉编译未内嵌真实 SPA**：默认 `go build` 不带 `-tags spa_embed`，console-spa
   仅提供占位页。修复：先 `npm run build` 生成 dist/，再以 `-tags spa_embed -trimpath
   -ldflags "-s -w"` 重新交叉编译，内嵌真实中文 SPA（15.07MB，stripped）。

## 五、默认桥接状态（无任何外部凭证时）

| 桥接 | enabled | 原因 |
|---|---|---|
| gerp-java | false | 未配置委托授权 |
| ai-os-python | false | 未配置 base URL |
| ai-os-safe-action | false | 未配置 base URL 或 bridge token |
| oa-demo | false | 未配置 base URL |
| doubao-ark | false | 未配置 Ark API key |
| workbuddy | false | base URL 非绝对 HTTP/HTTPS |
| ai-os-builtin | false | 未配置 bridge token |
| aios-workspace | true | 本地内置适配器，无需外部凭证 |

## 六、最终状态

- 网关以 ai-kernel 用户运行，监听 127.0.0.1:8088，healthz=ok。
- 真实中文 SPA、审计哈希链、默认拒绝策略均处于可用状态。
- 卸载脚本两条路径（保留数据 / 清除数据）均已验证。
- 唯一遗留：systemd 真实 `systemctl` 与开机自恢复受容器环境限制，需在真实 systemd 主机补验。
