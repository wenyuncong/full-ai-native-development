# Domain Extensions

Extensions declare domain-owned capabilities without moving their business semantics into the kernel.

Each extension should provide:

- the command name and request/response schema;
- required roles and confirmation behavior;
- the target system's immutable execution reference;
- evidence references that a verifier can resolve;
- compatibility versioning.

## 治理规则

- **内核校验范围**：内核仅验证扩展请求的信封格式、认证鉴权和策略规则，不解析、不推断扩展的业务语义（如库存、账务、审批、认知、训练等规则）。
- **版本化**：所有扩展契约不纳入 `contracts/compatibility.json` 的核心冻结范围，由各领域方独立进行版本化和兼容性管理，与内核版本、契约包版本无强制绑定关系。
- **兼容性**：各扩展遵循语义化版本规则，破坏性变更需升级主版本号，新增可选能力可升级次版本号。

## 扩展清单

### GERP 领域扩展

1. **gerp-access-profile-read.schema.json**
   - 用途：GERP 系统认证用户的只读访问配置查询接口，返回当前用户的角色、权限范围和访问配置，无请求载荷。

2. **gerp-document-capabilities-read.schema.json**
   - 用途：GERP 系统文档能力查询接口，返回当前用户可访问的文档类型、操作权限和元数据字段定义。

### AI-OS 领域扩展

3. **aios-agent-run-safe.schema.json**
   - 用途：AI-OS 安全代理执行接口，限定了可执行的安全动作枚举和载荷字段，用于在受控边界内执行代理任务。AI-OS 负责代理路由、认知、模型、训练和持久化执行证据，内核不介入具体执行逻辑。

4. **aios-chat-capabilities-read.schema.json**
   - 用途：AI-OS 聊天能力查询接口，返回当前可用的聊天模型、工具集、会话配置和速率限制。

5. **aios-runtime-ready-read.schema.json**
   - 用途：AI-OS 运行时就绪状态查询接口，返回 AI-OS 服务的健康状态、已加载模块、可用能力和版本信息。

6. **aios-native-workspace-inspect-readonly.schema.json**
   - 用途：AI-OS 原生工作区只读查询接口，用于查询工作区的文件结构、元数据和状态信息，仅支持只读操作，不修改任何工作区内容。

### 内核扩展

7. **kernel-taskgraph-schedule-confirm.schema.json**
   - 用途：内核任务图调度确认接口，用于确认任务调度结果、执行计划、依赖关系和预计执行时间。
