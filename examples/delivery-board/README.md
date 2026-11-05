# 交付看板 Demo

这是一个独立、可启动的前后端 Demo，用来证明新项目如何采用 AI Development Kernel。

它也是首个仓库内独立 AI-native 采用样例：`ai-native-project.json` 同时声明
项目原生智能体和第三方智能体 Adapter；`missions/` 与 `taskgraphs/` 提供可由
Kernel 持久化控制、但不包含模型推理或 Agent 思考过程的中立任务样例。

## 真相边界

- `kernel-status.json` 是 Demo 项目自有的只读运行态事实。
- Demo 后端使用 `sdk/go` 调用 Kernel，读取治理、审计链和外部来源摘要。
- Demo 后端读取任务上下文后，只向浏览器返回任务、真相、能力、来源计数和
  运行状态等安全摘要。
- Demo 前端只调用 `/api/*`，不直接调用 Kernel，也不持有外部来源路径或业务规则。
- 点击“验证项目状态”会执行 `example.workspace.status.read`，并展示 Kernel 生成的审计证据。

## 启动

```powershell
pwsh .\scripts\ps1\start-delivery-board-demo.ps1
```

打开 `http://127.0.0.1:8090/`。停止：

```powershell
pwsh .\scripts\ps1\stop-delivery-board-demo.ps1
pwsh .\scripts\ps1\stop-kernel-gateway.ps1
```

一键启动会显式加载本 Demo 的 Host、Project Map 和状态文件，并先校验工作流。若存在被 Git 忽略的 `config/sources.local.json`，会使用其中的只读方法论/AI-OS 来源；否则仍可独立运行，并把外部来源报告为不可用。

只运行采用门禁：

```powershell
pwsh .\scripts\ps1\verify-third-party-adoption.ps1
pwsh .\scripts\ps1\start-delivery-board-demo.ps1 -Check
```

正式门禁会验证 Project Map、Host、工作流、AI-native 清单、双 Agent Adapter、
Mission、TaskGraph、采用报告和 Demo 后端测试。运行时仍由采用者选择；Kernel
只拥有中立控制状态和证据。
