# 独立项目采用示例

这个目录展示 `kernel init` 生成的语言无关基础骨架，以及可直接复制
的 `template/` 采用模板。

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel init .\my-new-project
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel validate .\my-new-project
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel verify-adoption .\my-new-project `
  --output .\my-new-project\evidence\runtime\kernel-adoption.json
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel verify-ai-native .\my-new-project
pwsh .\scripts\ps1\run-local-benchmark.ps1
```

生成项目只包含治理和接入边界：

- `project-map.json`：项目目标、真相引用、能力、任务和证据。
- `config/sources.example.json`：外部规则和 Skill 的只读来源占位。
- `kernel-host.json`：项目已实现能力的声明。
- `kernel-workflow.json`：对已声明能力的受控编排。
- `ai-native-project.json`：AI 可识别、原生与第三方智能体适配、项目内可编排能力和验证入口。
- `adapters/`：项目原生与第三方智能体的中立 Adapter 声明，运行时模式与声明必须一致。
- `AGENTS.md`：项目级采用边界。

它不会生成 Java 实体、数据库表、Python Agent、前端页面或业务规则。新项目应该继续使用其最适合的成熟技术栈；Kernel 只负责让接入、验证和交付证据一致可控。

项目已经启动 Kernel 并加载自己的 Host 后，可追加 `--gateway http://127.0.0.1:8088`，验证 Host 激活、策略对齐和审计链状态。

AI 或智能体处理某项已声明任务前，可生成任务包：

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel prepare-task .\my-new-project `
  --task task-adopt-kernel `
  --gateway http://127.0.0.1:8088 `
  --output .\my-new-project\evidence\runtime\task-adopt-kernel.json
```

它只返回项目摘要与当前任务声明的范围、真相、能力、Git 状态和已配置的只读规则/Skill，不包含其他任务。能力需要受治理命令时，可在 `project-map.json` 的能力上设置 `hostCommand`，并确保其已在 `kernel-host.json` 声明。追加 `--gateway` 时只会返回当前任务关联命令的 Host、策略和审计链快照及阻塞项。它不生成领域代码，也不赋予执行权限。

`ai-native-project.json` 不实现或替代 AI-OS、Codex、Claude、GPT 或本地模型的推理和调度。
它只让项目用中立、可验证方式声明运行时可发现哪些能力、可在什么边界内编排，以及
如何验证结果。`kernel verify-ai-native` 会校验该声明与 Project Map、Host 的一致性。

## 模板入口

`template/` 是可直接复制的起点。复制后先执行：

```powershell
pwsh .\scripts\ps1\verify-third-party-adoption.ps1
pwsh .\scripts\ps1\run-local-benchmark.ps1
```

它们会帮助新项目确认声明、模板和基础证据链已经接通。
