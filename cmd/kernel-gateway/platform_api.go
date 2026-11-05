//go:build saas

package main

// Platform Admin API — super-admin endpoints for SaaS operators, fully
// separated from tenant auth. Mounted only in saas auth mode. When the
// platform is not bootstrapped (no platform_admins row and no boot env), every
// protected /v1/platform/* route returns 503 with a clear message.
//
// Authentication isolation:
//   - Platform routes accept ONLY Bearer tokens that resolve in
//     platform_sessions. Tenant tokens (sessions table) are rejected with 401.
//   - Tenant routes (/v1/saas/*) accept ONLY tenant sessions; platform
//     tokens are rejected there (the tenant middleware never looks at
//     platform_sessions).
//
// Every platform write operation (POST) records one row in platform_audit.

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/saas"
)

// saasCodePlatformNotBootstrapped is the dedicated 503 error code for the
// platform-not-bootstrapped state, separate from generic 50001 server errors.
const saasCodePlatformNotBootstrapped = 50301

// platformDeps carries the platform service dependencies.
type platformDeps struct {
	db           *saas.DB
	bootstrapped bool
}

// platformAuth returns an http.Handler that enforces platform-only auth.
// If not bootstrapped → 503. If token missing/invalid → 401.
// Otherwise the inner handler is called with the platform session loaded.
func platformAuth(deps *platformDeps, next func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !deps.bootstrapped {
			saasWriteErr(w, http.StatusServiceUnavailable, saasCodePlatformNotBootstrapped, "平台端未引导：请通过 AI_KERNEL_PLATFORM_ADMIN_USERNAME/PASSWORD 启动引导首个平台管理员")
			return
		}
		token := extractBearerToken(r)
		if token == "" {
			saasWriteErr(w, http.StatusUnauthorized, saasCodeAuth, "authentication required (platform session)")
			return
		}
		session, err := deps.db.GetPlatformSession(token)
		if err != nil || session == nil {
			saasWriteErr(w, http.StatusUnauthorized, saasCodeAuth, "invalid or expired platform session")
			return
		}
		admin, err := deps.db.GetPlatformAdminByID(session.AdminID)
		if err != nil || admin == nil || !admin.Active {
			saasWriteErr(w, http.StatusUnauthorized, saasCodeAuth, "platform admin not found or disabled")
			return
		}
		next(w, r, session, admin)
	}
}

// recordAudit writes one audit row; failures are logged but do not block the
// response (audit is best-effort after the business write has succeeded).
func recordAudit(deps *platformDeps, admin *saas.PlatformAdmin, action, targetType, targetID, detail string) {
	if err := deps.db.RecordPlatformAudit(admin.ID, action, targetType, targetID, detail); err != nil {
		log.Printf("platform-api: audit write failed action=%s target=%s/%s err=%v", action, targetType, targetID, err)
	}
}

// registerPlatformAPI mounts the /v1/platform/* routes on the mux.
func registerPlatformAPI(mux *http.ServeMux, svc *saas.Service, bootstrapped bool) {
	deps := &platformDeps{db: svc.DB(), bootstrapped: bootstrapped}

	// POST /v1/platform/login — public (no auth). Works only when bootstrapped.
	mux.HandleFunc("POST /v1/platform/login", func(w http.ResponseWriter, r *http.Request) {
		if !bootstrapped {
			saasWriteErr(w, http.StatusServiceUnavailable, saasCodePlatformNotBootstrapped, "平台端未引导：请通过 AI_KERNEL_PLATFORM_ADMIN_USERNAME/PASSWORD 启动引导首个平台管理员")
			return
		}
		var input struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			saasWriteErr(w, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		username := strings.TrimSpace(input.Username)
		if username == "" || input.Password == "" {
			saasWriteErr(w, http.StatusBadRequest, saasCodeValidation, "username and password are required")
			return
		}
		admin, err := deps.db.GetPlatformAdminByUsername(username)
		if err != nil || !admin.Active || !saas.VerifyPassword(input.Password, admin.PasswordHash, admin.Salt) {
			saasWriteErr(w, http.StatusUnauthorized, saasCodeAuth, "invalid platform credentials")
			return
		}
		session, err := deps.db.CreatePlatformSession(admin)
		if err != nil {
			saasWriteErr(w, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		_ = deps.db.TouchPlatformLastLogin(admin.ID)
		saasWriteOK(w, http.StatusOK, map[string]any{
			"token":    session.Token,
			"mode":     "platform",
			"username": admin.Username,
		})
	})

	// POST /v1/platform/logout — idempotent.
	mux.HandleFunc("POST /v1/platform/logout", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		_ = deps.db.DestroyPlatformSession(session.Token)
		saasWriteOK(w, http.StatusOK, map[string]any{"ok": true})
	}))

	// GET /v1/platform/status — current platform session.
	mux.HandleFunc("GET /v1/platform/status", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		saasWriteOK(w, http.StatusOK, map[string]any{
			"mode": "platform",
			"session": map[string]any{
				"adminId":  admin.ID,
				"username": admin.Username,
			},
		})
	}))

	// GET /v1/platform/metrics — operational indicators.
	mux.HandleFunc("GET /v1/platform/metrics", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		metrics, err := deps.db.Metrics()
		if err != nil {
			saasWriteErr(w, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(w, http.StatusOK, metrics)
	}))

	// GET /v1/platform/tenants — paginated list with filters.
	mux.HandleFunc("GET /v1/platform/tenants", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		page, pageSize, ok := saasPageParams(w, r)
		if !ok {
			return
		}
		keyword := strings.TrimSpace(r.URL.Query().Get("keyword"))
		status := strings.TrimSpace(r.URL.Query().Get("status"))
		plan := strings.TrimSpace(r.URL.Query().Get("plan"))
		tenants, total, err := deps.db.ListAllTenantsPage(page, pageSize, keyword, status, plan)
		if err != nil {
			saasWriteErr(w, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		list := make([]map[string]any, 0, len(tenants))
		for _, t := range tenants {
			list = append(list, map[string]any{
				"id":         t.ID,
				"name":       t.Name,
				"plan":       t.Plan,
				"status":     t.Status,
				"createdAt":  t.CreatedAt,
				"updatedAt":  t.UpdatedAt,
			})
		}
		saasWriteOK(w, http.StatusOK, map[string]any{"list": list, "total": total, "page": page, "pageSize": pageSize})
	}))

	// POST /v1/platform/tenants — provision a new tenant.
	mux.HandleFunc("POST /v1/platform/tenants", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		var input struct {
			Name           string `json:"name"`
			AdminUsername  string `json:"adminUsername"`
			AdminPassword string `json:"adminPassword"`
			Plan           string `json:"plan"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			saasWriteErr(w, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		name := strings.TrimSpace(input.Name)
		if name == "" {
			saasWriteErr(w, http.StatusBadRequest, saasCodeValidation, "tenant name is required")
			return
		}
		plan := strings.TrimSpace(input.Plan)
		if plan == "" {
			plan = saas.PlanFree
		}
		if _, found := saas.PlanByCode(plan); !found {
			saasWriteErr(w, http.StatusBadRequest, saasCodeValidation, "unknown plan (expected free/standard/pro)")
			return
		}
		username := strings.TrimSpace(input.AdminUsername)
		password := input.AdminPassword
		if username == "" {
			username = "admin"
		}
		if password == "" {
			password = "changeme-" + name
		}
		tenant, user, err := svc.RegisterTenant(name, username, password)
		if err != nil {
			if strings.Contains(err.Error(), "already exists") {
				saasWriteErr(w, http.StatusConflict, saasCodeConflict, err.Error())
			} else {
				saasWriteErr(w, http.StatusBadRequest, saasCodeValidation, err.Error())
			}
			return
		}
		_ = deps.db.UpdateTenantPlan(tenant.ID, plan)
		recordAudit(deps, admin, saas.PlatformActProvision, "tenant", tenant.ID, "provisioned tenant "+name+" plan="+plan)
		saasWriteOK(w, http.StatusCreated, map[string]any{
			"tenant": map[string]any{"id": tenant.ID, "name": tenant.Name, "plan": plan, "status": tenant.Status},
			"admin":  map[string]any{"id": user.ID, "username": user.Username},
		})
	}))

	// GET /v1/platform/tenants/{id} — tenant detail with subscription/quota/usage/users.
	mux.HandleFunc("GET /v1/platform/tenants/{id}", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		id := r.PathValue("id")
		tenant, err := deps.db.GetTenant(id)
		if err != nil {
			saasWriteErr(w, http.StatusNotFound, saasCodeNotFound, "tenant not found")
			return
		}
		sub, _ := deps.db.GetSubscription(id)
		quotas, _ := deps.db.ListQuotas(id)
		usage, _ := deps.db.GetUsageWithQuota(id)
		users, _, _ := deps.db.ListUsersPage(id, 1, 100, "", "")
		saasWriteOK(w, http.StatusOK, map[string]any{
			"tenant":       tenant,
			"subscription": sub,
			"quotas":       quotas,
			"usage":        usage,
			"users":        users,
		})
	}))

	// POST /v1/platform/tenants/{id}/suspend
	mux.HandleFunc("POST /v1/platform/tenants/{id}/suspend", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		id := r.PathValue("id")
		if _, err := deps.db.GetTenant(id); err != nil {
			saasWriteErr(w, http.StatusNotFound, saasCodeNotFound, "tenant not found")
			return
		}
		if err := deps.db.UpdateTenantStatus(id, saas.TenantSuspended); err != nil {
			saasWriteErr(w, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		recordAudit(deps, admin, saas.PlatformActSuspend, "tenant", id, "suspended tenant")
		saasWriteOK(w, http.StatusOK, map[string]any{"ok": true})
	}))

	// POST /v1/platform/tenants/{id}/resume
	mux.HandleFunc("POST /v1/platform/tenants/{id}/resume", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		id := r.PathValue("id")
		if _, err := deps.db.GetTenant(id); err != nil {
			saasWriteErr(w, http.StatusNotFound, saasCodeNotFound, "tenant not found")
			return
		}
		if err := deps.db.UpdateTenantStatus(id, saas.TenantActive); err != nil {
			saasWriteErr(w, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		recordAudit(deps, admin, saas.PlatformActResume, "tenant", id, "resumed tenant")
		saasWriteOK(w, http.StatusOK, map[string]any{"ok": true})
	}))

	// POST /v1/platform/tenants/{id}/ban
	mux.HandleFunc("POST /v1/platform/tenants/{id}/ban", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		id := r.PathValue("id")
		if _, err := deps.db.GetTenant(id); err != nil {
			saasWriteErr(w, http.StatusNotFound, saasCodeNotFound, "tenant not found")
			return
		}
		if err := deps.db.UpdateTenantStatus(id, saas.TenantBanned); err != nil {
			saasWriteErr(w, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		recordAudit(deps, admin, saas.PlatformActBan, "tenant", id, "banned tenant")
		saasWriteOK(w, http.StatusOK, map[string]any{"ok": true})
	}))

	// POST /v1/platform/tenants/{id}/plan
	mux.HandleFunc("POST /v1/platform/tenants/{id}/plan", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		id := r.PathValue("id")
		if _, err := deps.db.GetTenant(id); err != nil {
			saasWriteErr(w, http.StatusNotFound, saasCodeNotFound, "tenant not found")
			return
		}
		var input struct {
			Plan string `json:"plan"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			saasWriteErr(w, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		plan := strings.TrimSpace(input.Plan)
		if _, found := saas.PlanByCode(plan); !found {
			saasWriteErr(w, http.StatusBadRequest, saasCodeValidation, "unknown plan (expected free/standard/pro)")
			return
		}
		if err := deps.db.UpdateTenantPlan(id, plan); err != nil {
			saasWriteErr(w, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		recordAudit(deps, admin, saas.PlatformActSetPlan, "tenant", id, "set plan="+plan)
		saasWriteOK(w, http.StatusOK, map[string]any{"ok": true, "plan": plan})
	}))

	// POST /v1/platform/tenants/{id}/quota
	mux.HandleFunc("POST /v1/platform/tenants/{id}/quota", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		id := r.PathValue("id")
		if _, err := deps.db.GetTenant(id); err != nil {
			saasWriteErr(w, http.StatusNotFound, saasCodeNotFound, "tenant not found")
			return
		}
		var input struct {
			Resource string `json:"resource"`
			Limit    int    `json:"limit"`
			Period   string `json:"period"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			saasWriteErr(w, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		resource := strings.TrimSpace(input.Resource)
		if resource == "" {
			saasWriteErr(w, http.StatusBadRequest, saasCodeValidation, "resource is required")
			return
		}
		if input.Limit < 0 {
			saasWriteErr(w, http.StatusBadRequest, saasCodeValidation, "limit must be >= 0")
			return
		}
		period := strings.TrimSpace(input.Period)
		if period == "" {
			period = saas.PeriodMonthly
		}
		if period != saas.PeriodMonthly && period != saas.PeriodDaily && period != saas.PeriodTotal {
			saasWriteErr(w, http.StatusBadRequest, saasCodeValidation, "period must be monthly, daily or total")
			return
		}
		if err := deps.db.SetQuota(id, resource, input.Limit, period); err != nil {
			saasWriteErr(w, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		recordAudit(deps, admin, saas.PlatformActSetQuota, "tenant", id, "set quota "+resource+"="+strconv.Itoa(input.Limit)+"/"+period)
		saasWriteOK(w, http.StatusOK, map[string]any{"ok": true, "resource": resource, "limit": input.Limit, "period": period})
	}))

	// GET /v1/platform/payments — platform-wide payments.
	mux.HandleFunc("GET /v1/platform/payments", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		page, pageSize, ok := saasPageParams(w, r)
		if !ok {
			return
		}
		keyword := strings.TrimSpace(r.URL.Query().Get("keyword"))
		status := strings.TrimSpace(r.URL.Query().Get("status"))
		tenant := strings.TrimSpace(r.URL.Query().Get("tenant"))
		payments, total, err := deps.db.ListAllPaymentsPage(page, pageSize, keyword, status, tenant)
		if err != nil {
			saasWriteErr(w, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(w, http.StatusOK, map[string]any{"list": payments, "total": total, "page": page, "pageSize": pageSize})
	}))

	// GET /v1/platform/audit — platform audit stream.
	mux.HandleFunc("GET /v1/platform/audit", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		page, pageSize, ok := saasPageParams(w, r)
		if !ok {
			return
		}
		action := strings.TrimSpace(r.URL.Query().Get("action"))
		adminID := strings.TrimSpace(r.URL.Query().Get("admin"))
		entries, total, err := deps.db.ListPlatformAuditPage(page, pageSize, action, adminID)
		if err != nil {
			saasWriteErr(w, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(w, http.StatusOK, map[string]any{"list": entries, "total": total, "page": page, "pageSize": pageSize})
	}))

	// GET /v1/platform/audit/export — append-only full audit stream with
	// cursor (after/before) for backward/forward replay.
	mux.HandleFunc("GET /v1/platform/audit/export", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		after := strings.TrimSpace(r.URL.Query().Get("after"))
		before := strings.TrimSpace(r.URL.Query().Get("before"))
		limit := 200
		if raw := r.URL.Query().Get("limit"); raw != "" {
			if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 500 {
				limit = v
			}
		}
		entries, err := deps.db.ListAuditExport(after, before, limit)
		if err != nil {
			saasWriteErr(w, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		cursor := ""
		if n := len(entries); n > 0 {
			cursor = entries[n-1].CreatedAt.UTC().Format("2006-01-02T15:04:05.000000000Z")
		}
		saasWriteOK(w, http.StatusOK, map[string]any{"list": entries, "cursor": cursor, "count": len(entries)})
	}))

	// GET /v1/platform/admins — platform admin list (no sensitive fields).
	mux.HandleFunc("GET /v1/platform/admins", platformAuth(deps, func(w http.ResponseWriter, r *http.Request, session *saas.PlatformSession, admin *saas.PlatformAdmin) {
		admins, err := deps.db.ListPlatformAdmins()
		if err != nil {
			saasWriteErr(w, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(w, http.StatusOK, map[string]any{"list": admins, "total": len(admins)})
	}))

	log.Printf("platform-api: registered /v1/platform/* routes (bootstrapped=%v)", bootstrapped)
}
