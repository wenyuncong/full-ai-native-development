# 独立项目采用示例

这个目录展示 `kernel init` 生成的语言无关基础骨架。

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel init .\my-new-project
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel validate .\my-new-project
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel verify-adoption .\my-new-project `
  --output .\my-new-project\evidence\runtime\kernel-adoption.json
```

生成项目只包含治理和接入边界：

- `project-map.json`：项目目标、真相引用、能力、任务和证据。
- `config/sources.example.json`：外部规则和 Skill 的只读来源占位。
- `kernel-host.json`：项目已实现能力的声明。
- `kernel-workflow.json`：对已声明能力的受控编排。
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
