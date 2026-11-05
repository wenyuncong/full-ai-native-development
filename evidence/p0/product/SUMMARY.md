# 网关成品落地报告（v0.8.1）

基线：commit 2012ad0，工作区未 commit、未推送远端。全部产物落在 `evidence/p0/product/`。

## 1. 构建门禁（全绿）

工具链：go1.26.0（toolchain@v0.0.1-go1.26.0.windows-amd64），GOTOOLCHAIN=local。

| 命令 | 退出码 | 日志 |
| --- | --- | --- |
| `go test ./... -p 1 -count=1` | 0 | logs/go-test.log（全 ok，无 no test files 报错） |
| `go vet ./...` | 0 | logs/go-vet.log（0 字节=无告警） |
| `go build ./...` | 0 | logs/go-build.log（0 字节=无告警） |

## 2. 交叉编译产物（SHA256）

| 产物 | SHA256 |
| --- | --- |
| bin/kernel-gateway.exe（Windows 网关，内嵌 SPA） | 5f813026cbc8df6dc54ffda91b7d762b228a34e5eea83dbd5c5289c452565344 |
| bin/kernel.exe（Windows CLI） | 4e86cf1de1d8fe61144559709bcf95d36249dfe4af84ea33d197c881ef3cf1bc |
| linux/kernel-gateway-linux-amd64（CGO=0） | 97ee8ae343e8325db2b296f6bcd5007c7250c817e9f969b62c2dc9e7c2f007c4 |
| linux/kernel-linux-amd64 | e6bac5aeb917e48e17aeca7214114c4135f5c051e9f1424abc406c1214ab43ed |
| linux/ai-kernel-gateway-linux-amd64-0.8.1.tar.gz | c445d8c6e412c7648dd2f3111605f863c35899a72bf6195cfd2573a6fadc0d29 |

tarball 内含：kernel-gateway、kernel CLI、install.sh/uninstall.sh/kernel-gateway.service/README、gate/（gate-check.sh、install-gate.sh、hooks/pre-commit|pre-push|commit-msg.sh、ci/github-actions|gitlab-ci|azure-pipelines.yml、README）。

## 3. 网关 + AI-OS Bridge（8088）

- 监听 127.0.0.1:8088，AI_KERNEL_UI=spa，AI_KERNEL_AIOS_BASE_URL=http://127.0.0.1:8000（外部 Python 进程 PID 19444，未触碰）。
- webhook 指向外部确认端 8089（HMAC kernel-review-dev-secret），审计落在 livefire/audit/audit.jsonl。
- healthz=ok，/v1/audit/chain enabled=true valid=true。

## 4. 真实命令治理闭环（livefire/run-live-fire.ps1）

走真实 AI-OS 资源（projects.list / project.create / project.files.list / conversations.list / conversation.create / conversation.delete / project.delete + runtime.ready.read / chat-capabilities.read）。

- 业务命令执行（含批准后）：16 条，全部 HTTP 200
- 受治理写/删默认拒绝拦截：7 次（每个写删无确认先被拒）
- 外部人审签名回调 → 带 confirmation 重新执行 → 全部 200
- 审计记录：16 条，序列 1-16 连续，独立 verifier 校验通过（verifier-output.log，exit 0）
- **demo.echo 调用次数：0**（执行事件与审计文件中均为 0）
- 脱敏：审计文件中 Bearer=0、secret 字面量=0

## 5. kernel CLI 子命令与退出码

cmd/kernel 已含 24 个子命令：init / validate / verify-adoption / verify-ai-native / validate-agent-adapter / validate-mission / validate-taskgraph / verify-delivery / assess / plan-migration / prepare-task / validate-host / check-host / check-audit / execute / execute-workflow / anchor-audit / archive-audit / validate-project-map / inspect-project / inspect-assets / resolve-context / doctor / version。

退出码约定：成功 0；校验/审计不过 stderr 打印原因 + exit 1；用法错误 exit 2。`kernel check-audit <url>` 即门禁底层判定命令（链无效返回非零）。

## 6. 强制审计门禁（packaging/gate/）

- fail-closed：gate-check.sh / gate-check.ps1，优先 `kernel check-audit`，回退 curl /healthz + /v1/audit/chain。
- 一键安装：install-gate.sh / install-gate.ps1，写 .githooks 并设 core.hooksPath=.githooks。
- 钩子：pre-commit / pre-push / commit-msg（bash + pwsh）。
- CI：GitHub Actions / GitLab CI / Azure Pipelines 示例各一，build/release needs gate。

干净测试仓库 gate-demo/ 实演：

| 场景 | 操作 | 结果 |
| --- | --- | --- |
| A 提交阻断 | 不可达网关（:59999）git commit | pre-commit exit 1，stderr「gateway unreachable...」，提交未落地 |
| B 提交放行 | 在线有效网关 git commit | pre-commit + commit-msg 均「audit chain valid」，commit 7dc020c 落地 |
| C 构建阻断 | 不可达网关 `gate-check && build` | gate exit 1，build 不执行，未产出 release.tar.gz |
| D 构建放行 | 在线有效网关 `gate-check && build` | gate exit 0，build 执行，产出 release.tar.gz |

## 7. Windows 干净安装/卸载（18090）

- 基于新 exe 组包 windows/AIKernel-windows-amd64-0.8.1（网关+kernel.exe+gate/+install.ps1+uninstall.ps1）。
- 干净安装：临时 InstallDir/DataDir、18090，install.ps1 exit 0 → 启动 → healthz=ok → 控制台 / HTTP 200，title「AI 开发治理控制台」，审计链 enabled/valid。
- 卸载：uninstall.ps1 -PurgeData，杀掉孤儿进程 PID、删除 install-demo 与 data-demo、18090 下线；livefire 8088 不受影响。

## 8. 截图

screenshots/01-console-livefire-8088.png、02-console-installed-18090.png、03-external-review-cards.png（无头 Chrome --headless=new，1600x1000）。

## 未完成项

- /console/ 旧路径截图未产出（SPA 新路径已验证，旧路径非验收项）。
- launcher 经计划任务自启动路径未在本环境验证（用 -NoService 直接跑 exe 验证；install.ps1 的 -StartNow 计划任务路径为既有设计，未改）。
