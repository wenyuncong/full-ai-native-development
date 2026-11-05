package taskpack

// Templates returns the frozen standard template set (taskpack-contract §3).
// Each template provides the default skeleton for inputs/outputs/nonGoals/
// acceptance/scenarios/boundaries/risks, filled per-goal at generation time.
func Templates() []template {
	return []template{
		{
			ID:      TemplateDomainService,
			Summary: "领域服务：默认 CRUD/边界/权限规则",
			Inputs: []Input{
				{Name: "entity", Type: "string", Required: true, Description: "服务管理的领域实体名称"},
				{Name: "operations", Type: "array", Required: false, Description: "需要暴露的操作（默认 create/read/update/delete）"},
			},
			Outputs: []Output{
				{Name: "api", Type: "string", Description: "对外 API 端点与载荷"},
				{Name: "storage", Type: "string", Description: "持久化模型与迁移"},
			},
			NonGoals: []string{"不实现模型推理", "不跨领域直接写库"},
			Acceptance: []Acceptance{
				{ID: "ac1", Criterion: "实体 CRUD 全链路可调用且幂等", Verifiable: true},
				{ID: "ac2", Criterion: "边界与权限规则生效", Verifiable: true},
			},
			Scenarios: []Scenario{
				{ID: "sc1", Name: "正常创建", Given: "调用者具备领域写权限", When: "提交合法创建请求", Then: "返回已落库实体与证据"},
			},
			Boundaries: []Boundary{
				{Kind: "scope", Rule: "仅处理本领域实体"},
				{Kind: "permission", Rule: "写操作需登录且角色匹配"},
				{Kind: "dependency", Rule: "外部依赖必须显式声明"},
			},
			Risks: []Risk{
				{ID: "r1", Description: "领域边界漂移", Level: "medium", Mitigation: "契约语义测试 enforcement"},
			},
			TaskTitles: []string{"定义实体模型与迁移", "实现 CRUD 端点", "接入鉴权与审计", "补契约语义测试"},
			Capability: "domain.service",
		},
		{
			ID:      TemplateAtomicCapability,
			Summary: "原子能力：单输入单输出、能力面注册",
			Inputs: []Input{
				{Name: "capability", Type: "string", Required: true, Description: "原子能力命令名（如 demo.echo）"},
			},
			Outputs: []Output{
				{Name: "result", Type: "object", Description: "单输出结果与证据引用"},
			},
			NonGoals: []string{"不做多步骤编排", "不持有领域真相副本"},
			Acceptance: []Acceptance{
				{ID: "ac1", Criterion: "能力在能力面注册且可被网关调用", Verifiable: true},
				{ID: "ac2", Criterion: "同输入幂等返回一致结果", Verifiable: true},
			},
			Scenarios: []Scenario{
				{ID: "sc1", Name: "调用原子能力", Given: "能力已注册且启用", When: "提交单输入请求", Then: "返回结果并写入审计链"},
			},
			Boundaries: []Boundary{
				{Kind: "scope", Rule: "单输入单输出，无副作用越界"},
				{Kind: "permission", Rule: "requiredRoles 校验"},
			},
			Risks: []Risk{
				{ID: "r1", Description: "能力面声明与实现漂移", Level: "low", Mitigation: "能力清单自动校验"},
			},
			TaskTitles: []string{"实现能力入口", "注册能力面", "接审计证据", "补幂等测试"},
			Capability: "atomic.capability",
		},
		{
			ID:      TemplateAggregateRead,
			Summary: "聚合读：只读模型、多源汇总",
			Inputs: []Input{
				{Name: "aggregate", Type: "string", Required: true, Description: "聚合读模型名称"},
			},
			Outputs: []Output{
				{Name: "view", Type: "object", Description: "只读聚合视图"},
			},
			NonGoals: []string{"不写源数据", "不做跨源一致性承诺"},
			Acceptance: []Acceptance{
				{ID: "ac1", Criterion: "只读端点返回聚合视图", Verifiable: true},
				{ID: "ac2", Criterion: "源列表与时间戳可审计", Verifiable: true},
			},
			Scenarios: []Scenario{
				{ID: "sc1", Name: "读取聚合", Given: "多源已声明", When: "请求只读聚合", Then: "返回汇总视图与源元数据"},
			},
			Boundaries: []Boundary{
				{Kind: "scope", Rule: "只读，禁止写路径"},
				{Kind: "risk", Rule: "多源延迟以源级新鲜度标注"},
			},
			Risks: []Risk{
				{ID: "r1", Description: "源不一致导致视图误导", Level: "medium", Mitigation: "返回每源时间戳与状态"},
			},
			TaskTitles: []string{"声明只读模型", "接入多源读取", "暴露聚合端点", "补源级审计"},
			Capability: "aggregate.read",
		},
		{
			ID:      TemplateCommandBoundary,
			Summary: "命令边界：风险/审批/审计要求",
			Inputs: []Input{
				{Name: "command", Type: "string", Required: true, Description: "命令名"},
			},
			Outputs: []Output{
				{Name: "policy", Type: "object", Description: "风险、确认与审计策略"},
			},
			NonGoals: []string{"不绕过审批", "不静默执行高风险写操作"},
			Acceptance: []Acceptance{
				{ID: "ac1", Criterion: "高风险写操作需确认与审批", Verifiable: true},
				{ID: "ac2", Criterion: "执行全链路写入审计链", Verifiable: true},
			},
			Scenarios: []Scenario{
				{ID: "sc1", Name: "受控执行", Given: "命令被声明为写操作", When: "提交执行", Then: "按风险级别触发确认/审批并留痕"},
			},
			Boundaries: []Boundary{
				{Kind: "permission", Rule: "按命令声明角色与确认策略"},
				{Kind: "risk", Rule: "证据与审计链强一致"},
			},
			Risks: []Risk{
				{ID: "r1", Description: "审批被绕过", Level: "high", Mitigation: "策略对象化 + 门控测试"},
			},
			TaskTitles: []string{"声明风险级别与角色", "实现确认/审批门控", "接审计链", "补绕过防护测试"},
			Capability: "command.boundary",
		},
		{
			ID:      TemplateFrontendHost,
			Summary: "前端 Host 集成：Host 能力与页面契约",
			Inputs: []Input{
				{Name: "page", Type: "string", Required: true, Description: "页面/路由标识"},
			},
			Outputs: []Output{
				{Name: "contract", Type: "object", Description: "Host 能力与页面数据契约"},
			},
			NonGoals: []string{"不包含领域后端实现", "不直接访问领域库"},
			Acceptance: []Acceptance{
				{ID: "ac1", Criterion: "页面按契约渲染数据", Verifiable: true},
				{ID: "ac2", Criterion: "Host 能力只读加载", Verifiable: true},
			},
			Scenarios: []Scenario{
				{ID: "sc1", Name: "页面加载", Given: "Host 已声明能力", When: "打开页面", Then: "按契约展示治理数据"},
			},
			Boundaries: []Boundary{
				{Kind: "scope", Rule: "仅前端集成契约"},
				{Kind: "dependency", Rule: "数据经网关只读获取"},
			},
			Risks: []Risk{
				{ID: "r1", Description: "页面与后端契约漂移", Level: "low", Mitigation: "契约语义测试覆盖"},
			},
			TaskTitles: []string{"声明 Host 能力", "定义页面数据契约", "接入网关只读接口", "补渲染验收"},
			Capability: "frontend.host",
		},
	}
}

func templateByID(id string) (template, bool) {
	for _, candidate := range Templates() {
		if candidate.ID == id {
			return candidate, true
		}
	}
	return template{}, false
}
