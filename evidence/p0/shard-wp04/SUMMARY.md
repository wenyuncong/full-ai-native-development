# WP0-4 实弹闭环 — 交付总结

## 结论

WP0-4 已把「实弹闭环 + 安装即用可公开检验」做成事实：22 条真实命令全部跑通，写/删默认拒绝 8 次并经外部人审批准后执行，哈希链独立重算有效；其中 GERP 两条为真实远端调用，取代占位 `demo.echo` 的演示角色。脱敏证据包见 `evidence-package/`。

## 真实命令清单

### AI-OS 工作区治理（新包 `bridges/aios-workspace/`，20 条）

| 类型 | 命令 | 角色 | 确认 |
|---|---|---|---|
| 读 | aios.workspace.projects.list | aios_reader | L0 无 |
| 读 | aios.workspace.project.files.list | aios_reader | L0 无 |
| 读 | aios.workspace.conversations.list | aios_reader | L0 无 |
| 写 | aios.workspace.project.create（L2） | aios_operator | 需确认 |
| 写 | aios.workspace.conversation.create（L1） | aios_operator | 需确认 |
| 删 | aios.workspace.project.delete（L2） | aios_operator | 需确认 |
| 删 | aios.workspace.conversation.delete（L2） | aios_operator | 需确认 |

落点为 AI-OS 真实项目/对话 REST 资源（无需改 AI-OS 源码），由 Kernel 侧桥接包治理；Client 做字段白名单校验、上游非 2xx 映射错误。

### GERP 真实接入（2 条，真实远端）

- `gerp.access-profile.read`：返回真实租户（id 36，schema tenant_demo_s1_standard_3）、用户（SYSTEM_ADMIN）、版本号 `ap:v1:36:3:4743be028a396e368ff1b68f`。
- `gerp.document-capabilities.read`：真实文档能力读取。
- 凭证经测试账号登录获取，`AI_KERNEL_GERP_DELEGATED_BEARER_TOKEN` 以完整 `Authorization` 头（`Bearer <jwt>`）形式注入。

## 实弹结果

- 20 条 AI-OS 命令：12 读 + 8 写删，全部 HTTP 200；写删无确认默认拒绝 8 次，外部签名批准后重放成功。
- 事件总数 44：执行/批准执行 20 + 拦截 8 + 挑战签发 8 + 外部批准 8。
- 审计 22 条，链序号 1–22 连续，`/v1/audit/chain` valid=true；独立验证器逐链重算通过。
- 人审记录：8 挑战、8 决策。
- AI-OS 项目真实创建后已删除，实弹后仅余既存 `default-workspace`。

## 过程中修复的真实问题

1. **写命令 401**：AI-OS 生产模式对 loopback 写请求要求可信 Origin（CSRF/Host 绑定）。在桥接 Client 给所有请求加 `Origin=<baseURL>` 后通过；读请求无 Origin 也可放行。
2. **GERP 读取截断**：`access-profile` 实际响应约 1.2 MB，超过原 1 MiB 读取上限导致 JSON 解析失败；将有界读取上限提升到 8 MiB。
3. **GERP 鉴权格式**：桥接要求配置值为完整 `Bearer <token>`，裸 JWT 不被接受；按契约注入完整头。

## 工程边界

- 新增能力均接入命令目录与执行器，TDD 测试同交付（aios-workspace 12 场景全绿）。
- 未改 AI-OS 源码；`demo.echo` 因被测试与文档广泛引用而保留为开发者工具，其演示角色已由真实 GERP 命令取代。
- 未提交 git，由总控统一精确提交；未展开 P1/P2。
