//go:build saas

package saas

// Plan represents a SaaS plan as defined by the frozen contract
// (api-contract.md): code, name, price (cents, CNY), currency, features and
// quota definitions. Plans are a static catalog preseeded in code; the plans
// endpoint serves this catalog and every new tenant gets default quotas from
// the PlanLimits table below.
type Plan struct {
	Code     string     `json:"code"`
	Name     string     `json:"name"`
	Price    int        `json:"price"` // in cents (CNY)
	Currency string     `json:"currency"`
	Features []string   `json:"features"`
	Quotas   []QuotaDef `json:"quotas"`
}

// QuotaDef describes one quota entry of a plan.
type QuotaDef struct {
	Resource string `json:"resource"`
	Limit    int    `json:"limit"` // 0 = unlimited
	Period   string `json:"period"`
}

// Plan catalog constants (contract enum: free / standard / pro).
const (
	PlanFree     = "free"
	PlanStandard = "standard"
	PlanPro      = "pro"
)

// PlanFeatures lists the headline features of each plan (display strings).
var PlanFeatures = map[string][]string{
	PlanFree:     {"基础任务编排", "10 个任务 / 月", "社区支持"},
	PlanStandard: {"全部免费版能力", "50 个任务 / 月", "优先工单支持", "方法包扩展"},
	PlanPro:      {"全部标准版能力", "100 个任务 / 月", "专属客户成功", "高级审计链"},
}

// Plans returns the full static plan catalog in contract order.
func Plans() []Plan {
	return []Plan{
		{
			Code: PlanFree, Name: "免费版", Price: PlanPrices[PlanFree], Currency: "CNY",
			Features: PlanFeatures[PlanFree],
			Quotas:   quotaDefsFor(PlanFree),
		},
		{
			Code: PlanStandard, Name: "标准版", Price: PlanPrices[PlanStandard], Currency: "CNY",
			Features: PlanFeatures[PlanStandard],
			Quotas:   quotaDefsFor(PlanStandard),
		},
		{
			Code: PlanPro, Name: "专业版", Price: PlanPrices[PlanPro], Currency: "CNY",
			Features: PlanFeatures[PlanPro],
			Quotas:   quotaDefsFor(PlanPro),
		},
	}
}

// PlanByCode returns the plan definition for a given plan code.
func PlanByCode(code string) (Plan, bool) {
	for _, p := range Plans() {
		if p.Code == code {
			return p, true
		}
	}
	return Plan{}, false
}

func quotaDefsFor(plan string) []QuotaDef {
	limits, ok := PlanLimits[plan]
	if !ok {
		limits = PlanLimits[PlanFree]
	}
	defs := make([]QuotaDef, 0, len(limits))
	for resource, limit := range limits {
		period := PeriodMonthly
		if resource == "users" || resource == "storage_mb" {
			period = PeriodTotal
		}
		defs = append(defs, QuotaDef{Resource: resource, Limit: limit, Period: period})
	}
	return defs
}
