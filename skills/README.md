# 本地 Skill 边界

本目录不维护正式方法论 Skill。

正式规则与 Skill 的唯一来源由 `examples/assets/sources.example.json` 指向的外部权威项目提供。Kernel 只负责只读加载、来源指纹、任务上下文组装和验证，不复制或改写 Skill 正文。

历史上的 `5s-project-system` 与 `project-map-runtime` 已停止使用：

- 前者重复并错误改写了正式 5S；正式定义为 `Scope -> Specify -> Ship -> Safeguard -> Sell`。
- 后者属于 Kernel 软件 API 文档，应由 `README.md`、OpenAPI/接口和 CLI 帮助表达，不应伪装成方法论 Skill。
