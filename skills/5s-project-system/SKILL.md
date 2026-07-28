# 5S 项目体系技能

## 目标

在任何修改前，把人提出的想法翻译为同一份 `project-map.json`。人、AI、智能体和 Studio 必须读取这份结构化真相，不再各自维护说明、任务和完成状态。

## 五个对象

1. `Scope`：目标、非目标、任务范围与验收。
2. `Source`：数据、规则、权限、配置和运行态分别由谁拥有。
3. `Service`：可调用的原子服务、页面、命令、接口及其责任边界。
4. `State`：任务、变更、Git 分支、发布或运行状态。
5. `Signal`：测试、接口响应、截图、日志、审计、Git 提交等完成证据。

## 执行顺序

1. 读取 `project-map.json`，执行 `kernel validate-project-map <file>`。
2. 对当前任务确认 `scope`、`truthRefs`、`capabilityRefs` 和验收条件。
3. 修改只落在任务 `scope` 内；若需要越界，先更新 Project Map 并说明原因。
4. 优先复用真相拥有者的服务、命令、配置和 SDK；不得在页面、缓存、AI 提示词或新模块复制业务规则。
5. 执行声明的验证，并将结果作为 Evidence 记录在任务交付说明和 Git 提交中。
6. 使用 `kernel inspect-project <file>` 获取 Project Map 和 Git 状态，作为 AI 最终交付上下文。

## 不允许

- 用“代码已写”替代运行态或测试证据。
- 把缓存、前端状态或 AI 推断宣称为领域真相。
- 未声明范围就跨模块重构。
- 把 GERP、AI-OS 或客户项目当作 Kernel 的固定依赖。
