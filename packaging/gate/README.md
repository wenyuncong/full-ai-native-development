# Kernel Audit Gate (强制审计门禁)

编译 / 提交 / 推送 / CI 合并 / 发布 **绕不过去** 的底层能力。
每次提交、推送、合并、发布前，门禁都强制证明：内核网关审计链在线且哈希链有效；
不过即阻断（非零退出 + stderr 明确原因），不产出可发布产物。

## 一键接入（任何 git 项目）

```bash
# 进入目标仓库，运行安装脚本（bash / Git for Windows）
bash packaging/gate/install-gate.sh .

# Windows PowerShell
powershell -ExecutionPolicy Bypass -File packaging/gate/install-gate.ps1 -RepoRoot .
```

安装后仓库内生成 `.githooks/`（pre-commit / pre-push / commit-msg + gate-check），
并自动设置 `git config core.hooksPath .githooks`。

## 环境变量

| 变量 | 说明 | 默认 |
| --- | --- | --- |
| `AI_KERNEL_GATEWAY_URL` | 网关地址 | `http://127.0.0.1:8088` |
| `AI_KERNEL_BEARER_TOKEN` | 受保护端点的 bearer（可选） | 空 |
| `AI_KERNEL_GATE_ALLOW_INSECURE=1` | 逃生开关（**不推荐**，会告警） | 关 |

## 退出码约定（脚本化可调用，无交互）

- `0`：审计链有效 → 放行（commit / push / build / release 继续）
- `1`：审计链无效 / 网关不可达 / 不健康 → **阻断**，stderr 打印原因
- `2`：用法错误（如非 git 仓库）

## 手动验证

```bash
bash packaging/gate/gate-check.sh          # 或 gate-check.ps1
kernel check-audit http://127.0.0.1:8088  # 直接用 CLI 判定
```

## CI 接入

- GitHub Actions：复制 `ci/github-actions.yml` 到 `.github/workflows/kernel-gate.yml`
- GitLab CI：合并 `ci/gitlab-ci.yml` 的 `kernel_gate` 阶段，build/release `needs: [kernel_gate]`
- Azure Pipelines：合并 `ci/azure-pipelines.yml`，Build 任务 `dependsOn: KernelGate`

## 构建集成（release-gate 对齐）

把 `gate-check.sh` 作为构建流水线第一步：未过审计不产出可发布产物。
本机演示：`packaging/gate/gate-check.sh && ./build.sh && ./package.sh`。

## 卸载

```bash
git -C <repo> config --unset core.hooksPath
rm -rf <repo>/.githooks
```

## 随包分发

- Linux tarball：`kernel-gateway` + `kernel` CLI + `gate/`（hooks、gate-check、install-gate、ci 示例）
- Windows 安装包：同上，`.ps1` 为 Windows 原生入口
