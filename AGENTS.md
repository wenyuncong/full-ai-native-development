# AI Development Kernel Agent Rules

## 目标

本仓库是可复用的软件架构，不是业务系统模板，也不是单独的方法论文档库。代码的目标是让人、AI、智能体和既有项目通过同一份 Project Map 理解并交付复杂开发任务。

## 先读什么

开始任何实现前必须读取：

1. `examples/project-studio/project-map.json`
2. `skills/5s-project-system/SKILL.md`
3. `skills/project-map-runtime/SKILL.md`

通过 `kernel validate-project-map <file>` 校验项目地图。通过 `kernel inspect-project <file>` 获取 Git 证据。

## 架构边界

- 不实现或复制 GERP、AI-OS、客户项目的实体、数据库、领域规则和副作用。
- Project Map 是项目级目标、真相、能力、任务和证据的唯一真相。
- 领域系统内的唯一真相仍归其拥有者：服务、命令、配置、数据库或运行时。
- 新功能优先接入现有 SDK、OpenAPI、MCP、CLI 或 Bridge；不得因为接入困难而复制领域逻辑。

## 交付

任何开发任务都必须明确：

1. Project Map 中的 task ID。
2. 允许修改的 scope。
3. truthRefs 和 capabilityRefs。
4. 验收条件与实际验证。
5. 精确 Git 变更和提交状态。

代码存在不等于完成。完成必须有测试、API、页面、日志或 Git 等对应证据。
