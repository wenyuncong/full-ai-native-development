# Kernel Adopter

这是一个独立项目的 AI Development Kernel 基础骨架。

它不复制外部方法论、AI-OS 或任何领域项目的业务真相。请先在本项目实现自己的领域服务或适配器，再将已验证能力声明到 `kernel-host.json`。

## First Steps

1. 将 `config/sources.example.json` 复制为 `config/sources.local.json`，填入本机只读来源路径。
2. 修改 `project-map.json`，填写项目目标、领域真相与第一项能力。
3. 修改 `kernel-host.json` 和 `kernel-workflow.json`，只声明已经存在且可验证的能力。
4. 执行：

```powershell
kernel validate .
kernel inspect-assets .\config\sources.local.json
kernel resolve-context .\config\sources.local.json --task "Describe the next project task"
```
