# 独立项目采用示例

这个目录展示 `kernel init` 生成的语言无关基础骨架。

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel init .\my-new-project
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel validate .\my-new-project
```

生成项目只包含治理和接入边界：

- `project-map.json`：项目目标、真相引用、能力、任务和证据。
- `config/sources.example.json`：外部规则和 Skill 的只读来源占位。
- `kernel-host.json`：项目已实现能力的声明。
- `kernel-workflow.json`：对已声明能力的受控编排。
- `AGENTS.md`：项目级采用边界。

它不会生成 Java 实体、数据库表、Python Agent、前端页面或业务规则。新项目应该继续使用其最适合的成熟技术栈；Kernel 只负责让接入、验证和交付证据一致可控。
