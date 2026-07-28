# AI Development Kernel Agent Rules

## 目标

本仓库是可复用的软件架构，不是业务系统模板，也不是方法论或智能体运行时的副本。

Kernel 负责把外部项目已有的规则、技能、运行时能力、项目真相和交付证据，以只读、可追溯、可验证的方式提供给人、AI 和智能体。

## 启动顺序

1. 读取显式配置的来源注册表，默认示例为 `examples/assets/sources.example.json`。
2. 通过 `kernel inspect-assets <registry>` 确认来源可用性、所有者和 Git 指纹。
3. 读取 `examples/project-studio/project-map.json` 或调用方指定的 Project Map。
4. 通过 `kernel validate-project-map <file>` 校验项目地图。
5. 根据任务调用 `kernel resolve-context <registry> --task <description>`，或显式指定正式 Skill ID。

未配置外部来源时，Kernel 必须继续独立启动，并清楚报告来源不可用；不得自动扫描固定磁盘路径。

## 唯一真相

- 企业级梦境系统拥有可移植方法论、正式规则和正式 Skill 清单。
- AI-OS 拥有智能体运行时、规则/Skill 加载、原子体系、模型与认知循环。
- GERP 拥有 ERP 领域事实、命令、库存、资金、会计、审批和产品发布线。
- Kernel 拥有跨项目的来源注册、加载、上下文组装、协议、策略、审计、验证、证据、SDK 与 Studio。
- Project Map 只描述当前项目的目标、真相引用、能力入口、任务和证据，不替代领域项目内部真相。

## 禁止

- 不复制外部仓库的规则或 Skill 正文作为 Kernel 权威资产。
- 不重新定义 5S、原子服务、唯一真相或 AI-OS 已有的运行时机制。
- 不实现或复制 GERP、AI-OS、客户项目的实体、数据库、领域规则和副作用。
- 不自动修改外部来源项目。
- 不因接入困难而创建第二套业务真相。

## 交付

任何开发任务都必须明确范围、真相拥有者、能力入口、验收条件、实际验证和精确 Git 状态。代码存在不等于完成。
