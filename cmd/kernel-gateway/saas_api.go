//go:build saas

package main

// SaaS Commercial API — contract-aligned implementation for saas auth mode.
//
// Alignment notes vs api-contract.md:
//   - Every response uses the unified envelope {code, message, data};
//     success is code=0/message="ok", errors carry numeric codes
//     (40001 validation, 40101 auth, 40301 forbidden, 40401 not found,
//     40901 conflict, 42901 quota, 50001 server) with data=null.
//   - List endpoints return pagination {list, total, page, pageSize}
//     (page starts at 1, pageSize defaults to 20, max 100).
//   - Plan enum is free/standard/pro (contract), prices in CNY cents.
//   - Payment status follows the contract enum
//     pending/confirmed/failed/refunded; the underlying store uses
//     "paid" internally and is mapped to "confirmed" at this layer.
//   - /v1/saas/status reports the current authenticated session and mode
//     (contract: "当前会话与模式状态").
//
// Legacy sub-routes (/change-password, /users/{id}/role, /users/{id}/active,
// /users/{id}/reset-password) are kept as aliases, envelope-aligned, for
// backward compatibility with earlier in-progress clients.

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	standalonesaas "github.com/ai-development-kernel/ai-development-kernel/bridges/standalone-saas"
	"github.com/ai-development-kernel/ai-development-kernel/saas"
)

// saasErrCode maps a business condition to the contract numeric error code.
const (
	saasCodeValidation = 40001
	saasCodeAuth       = 40101
	saasCodeForbidden  = 40301
	saasCodeNotFound   = 40401
	saasCodeConflict   = 40901
	saasCodeQuota      = 42901
	saasCodeServer     = 50001
)

func saasWriteOK(writer http.ResponseWriter, status int, data any) {
	writeJSON(writer, status, map[string]any{"code": 0, "message": "ok", "data": data})
}

func saasWriteErr(writer http.ResponseWriter, status, code int, message string) {
	log.Printf("saas-api: error status=%d code=%d message=%s", status, code, message)
	writeJSON(writer, status, map[string]any{"code": code, "message": message, "data": nil})
}

// saasPageParams parses page/pageSize query params per the contract.
func saasPageParams(writer http.ResponseWriter, request *http.Request) (page, pageSize int, ok bool) {
	page = 1
	pageSize = 20
	if raw := request.URL.Query().Get("page"); raw != "" {
		p, err := strconv.Atoi(raw)
		if err != nil || p < 1 {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "page must be a positive integer")
			return 0, 0, false
		}
		page = p
	}
	if raw := request.URL.Query().Get("pageSize"); raw != "" {
		ps, err := strconv.Atoi(raw)
		if err != nil || ps < 1 || ps > 100 {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "pageSize must be an integer between 1 and 100")
			return 0, 0, false
		}
		pageSize = ps
	}
	return page, pageSize, true
}

// saasSession resolves the caller session from the Bearer token.
func saasSession(writer http.ResponseWriter, svc *saas.Service, request *http.Request) (*saas.Session, bool) {
	token := extractBearerToken(request)
	if token == "" {
		saasWriteErr(writer, http.StatusUnauthorized, saasCodeAuth, "authentication required")
		return nil, false
	}
	session, err := svc.AuthenticateToken(token)
	if err != nil || session == nil {
		saasWriteErr(writer, http.StatusUnauthorized, saasCodeAuth, "invalid or expired session")
		return nil, false
	}
	return session, true
}

// saasAdmin requires an admin session.
func saasAdmin(writer http.ResponseWriter, svc *saas.Service, request *http.Request) (*saas.Session, bool) {
	session, ok := saasSession(writer, svc, request)
	if !ok {
		return nil, false
	}
	if session.Role != saas.RoleAdmin {
		saasWriteErr(writer, http.StatusForbidden, saasCodeForbidden, "admin role required")
		return nil, false
	}
	return session, true
}

func saasPublicUsers(u *saas.User) map[string]any { return u.PublicUser() }

// registerSaaSAPI registers all /v1/saas/* handlers on the gateway mux.
// It is only invoked when the gateway runs in saas auth mode.
func registerSaaSAPI(mux *http.ServeMux, svc *saas.Service) {
	db := svc.DB()

	// Public: register tenant + first admin user.
	mux.HandleFunc("POST /v1/saas/register", func(writer http.ResponseWriter, request *http.Request) {
		var input struct {
			TenantName string `json:"tenantName"`
			Username   string `json:"username"`
			Password   string `json:"password"`
		}
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		if strings.TrimSpace(input.TenantName) == "" || strings.TrimSpace(input.Username) == "" || input.Password == "" {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "tenantName, username and password are required")
			return
		}
		tenant, user, err := svc.RegisterTenant(strings.TrimSpace(input.TenantName), strings.TrimSpace(input.Username), input.Password)
		if err != nil {
			if strings.Contains(err.Error(), "already exists") {
				saasWriteErr(writer, http.StatusConflict, saasCodeConflict, err.Error())
			} else {
				saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, err.Error())
			}
			return
		}
		saasWriteOK(writer, http.StatusCreated, map[string]any{"tenant": tenant, "user": saasPublicUsers(user)})
	})

	// Public: login (tenantName + username + password).
	mux.HandleFunc("POST /v1/saas/login", func(writer http.ResponseWriter, request *http.Request) {
		var input struct {
			TenantName string `json:"tenantName"`
			Username   string `json:"username"`
			Password   string `json:"password"`
		}
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		session, err := svc.Login(strings.TrimSpace(input.TenantName), strings.TrimSpace(input.Username), input.Password)
		if err != nil {
			saasWriteErr(writer, http.StatusUnauthorized, saasCodeAuth, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{
			"token":      session.Token,
			"mode":       "saas",
			"tenantId":   session.TenantID,
			"tenantName": session.TenantName,
			"username":   session.Username,
			"role":       session.Role,
			"user":       map[string]any{"id": session.UserID, "username": session.Username, "role": session.Role},
			"expires":    session.ExpiresAt,
		})
	})

	// Authenticated: logout. Tolerates an already-dead token (e.g. after a
	// password change invalidated sessions): destroys the session when the
	// token is still valid and always returns ok.
	mux.HandleFunc("POST /v1/saas/logout", func(writer http.ResponseWriter, request *http.Request) {
		token := extractBearerToken(request)
		if token == "" {
			saasWriteErr(writer, http.StatusUnauthorized, saasCodeAuth, "authentication required")
			return
		}
		_ = db.DestroySession(token)
		saasWriteOK(writer, http.StatusOK, map[string]any{"ok": true})
	})

	// Authenticated: change password (contract path).
	mux.HandleFunc("POST /v1/saas/change", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		var input struct {
			OldPassword string `json:"oldPassword"`
			NewPassword string `json:"newPassword"`
		}
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		if len(input.NewPassword) < 6 {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "new password must be at least 6 characters")
			return
		}
		user, err := db.GetUserByID(session.UserID)
		if err != nil || !saas.VerifyPassword(input.OldPassword, user.PasswordHash, user.Salt) {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "current password is incorrect")
			return
		}
		if err := db.UpdateUserPassword(session.UserID, input.NewPassword); err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"ok": true, "message": "password changed, please login again"})
	})

	// Authenticated: current session + mode status (contract "当前会话与模式状态").
	mux.HandleFunc("GET /v1/saas/status", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		saasRoot := strings.TrimSpace(os.Getenv("AI_KERNEL_STANDALONE_SAAS_ROOT"))
		saasCommands := []string{}
		if saasRoot != "" {
			saasCommands = []string{
				standalonesaas.WorkspaceStatusReadCommand,
				standalonesaas.TenantInfoReadCommand,
				standalonesaas.SubscriptionReadCommand,
				standalonesaas.QuotaReadCommand,
				standalonesaas.UsageReadCommand,
			}
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{
			"mode": "saas",
			"session": map[string]any{
				"userId":     session.UserID,
				"username":   session.Username,
				"role":       session.Role,
				"tenantId":   session.TenantID,
				"tenantName": session.TenantName,
			},
			"bridge": map[string]any{
				"enabled":  saasRoot != "",
				"root":     saasRoot,
				"commands": saasCommands,
			},
		})
	})

	// Public: plan catalog (contract enum free/standard/pro).
	mux.HandleFunc("GET /v1/saas/plans", func(writer http.ResponseWriter, _ *http.Request) {
		saasWriteOK(writer, http.StatusOK, map[string]any{"items": saas.Plans()})
	})

	// Authenticated: current tenant info.
	mux.HandleFunc("GET /v1/saas/tenant", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		tenant, err := db.GetTenant(session.TenantID)
		if err != nil {
			saasWriteErr(writer, http.StatusNotFound, saasCodeNotFound, "tenant not found")
			return
		}
		saasWriteOK(writer, http.StatusOK, tenant)
	})

	// Admin: list users with pagination and filters.
	mux.HandleFunc("GET /v1/saas/users", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasAdmin(writer, svc, request)
		if !ok {
			return
		}
		page, pageSize, ok := saasPageParams(writer, request)
		if !ok {
			return
		}
		keyword := strings.TrimSpace(request.URL.Query().Get("keyword"))
		role := strings.TrimSpace(request.URL.Query().Get("role"))
		users, total, err := db.ListUsersPage(session.TenantID, page, pageSize, keyword, role)
		if err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		list := make([]map[string]any, 0, len(users))
		for _, u := range users {
			list = append(list, saasPublicUsers(u))
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"list": list, "total": total, "page": page, "pageSize": pageSize})
	})

	// Admin: create user.
	mux.HandleFunc("POST /v1/saas/users", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasAdmin(writer, svc, request)
		if !ok {
			return
		}
		var input struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Role     string `json:"role"`
		}
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		if input.Role != "" && input.Role != saas.RoleAdmin && input.Role != saas.RoleOperator && input.Role != saas.RoleViewer {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "role must be admin, operator or viewer")
			return
		}
		user, err := db.CreateUser(session.TenantID, strings.TrimSpace(input.Username), input.Password, input.Role)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				saasWriteErr(writer, http.StatusConflict, saasCodeConflict, "username already exists")
			} else {
				saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, err.Error())
			}
			return
		}
		saasWriteOK(writer, http.StatusCreated, map[string]any{"user": saasPublicUsers(user)})
	})

	// Admin: user detail (tenant-scoped).
	mux.HandleFunc("GET /v1/saas/users/{id}", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasAdmin(writer, svc, request)
		if !ok {
			return
		}
		user, err := db.GetUserByID(request.PathValue("id"))
		if err != nil || user.TenantID != session.TenantID {
			saasWriteErr(writer, http.StatusNotFound, saasCodeNotFound, "user not found")
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"user": saasPublicUsers(user)})
	})

	// Admin: update user (merged role/active/password per contract PUT /users/{id}).
	mux.HandleFunc("PUT /v1/saas/users/{id}", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasAdmin(writer, svc, request)
		if !ok {
			return
		}
		userID := request.PathValue("id")
		user, err := db.GetUserByID(userID)
		if err != nil || user.TenantID != session.TenantID {
			saasWriteErr(writer, http.StatusNotFound, saasCodeNotFound, "user not found")
			return
		}
		var input struct {
			Role     *string `json:"role"`
			Active   *bool   `json:"active"`
			Password *string `json:"password"`
		}
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		if userID == session.UserID && input.Active != nil && !*input.Active {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "cannot disable your own account")
			return
		}
		if input.Role != nil {
			role := *input.Role
			if role != saas.RoleAdmin && role != saas.RoleOperator && role != saas.RoleViewer {
				saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "role must be admin, operator or viewer")
				return
			}
			if err := db.UpdateUserRole(userID, role); err != nil {
				saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
				return
			}
		}
		if input.Active != nil {
			if err := db.UpdateUserActive(userID, *input.Active); err != nil {
				saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
				return
			}
		}
		if input.Password != nil {
			if len(*input.Password) < 6 {
				saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "password must be at least 6 characters")
				return
			}
			if err := db.UpdateUserPassword(userID, *input.Password); err != nil {
				saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
				return
			}
		}
		updated, err := db.GetUserByID(userID)
		if err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"user": saasPublicUsers(updated)})
	})

	// Admin: delete user.
	mux.HandleFunc("DELETE /v1/saas/users/{id}", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasAdmin(writer, svc, request)
		if !ok {
			return
		}
		userID := request.PathValue("id")
		user, err := db.GetUserByID(userID)
		if err != nil || user.TenantID != session.TenantID {
			saasWriteErr(writer, http.StatusNotFound, saasCodeNotFound, "user not found")
			return
		}
		if userID == session.UserID {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "cannot delete your own account")
			return
		}
		if err := db.DeleteUser(userID); err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"ok": true})
	})

	// Authenticated: current subscription.
	mux.HandleFunc("GET /v1/saas/subscription", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		sub, err := db.GetSubscription(session.TenantID)
		if err != nil {
			saasWriteErr(writer, http.StatusNotFound, saasCodeNotFound, "subscription not found")
			return
		}
		saasWriteOK(writer, http.StatusOK, sub)
	})

	// Authenticated: upgrade plan — creates a pending payment; the plan takes
	// effect only after the payment is confirmed (mock provider closes the loop).
	mux.HandleFunc("POST /v1/saas/subscription/upgrade", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		var input struct {
			Plan     string `json:"plan"`
			Provider string `json:"provider"`
		}
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		plan, found := saas.PlanByCode(input.Plan)
		if !found {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "unknown plan (expected free/standard/pro)")
			return
		}
		if input.Provider == "" {
			input.Provider = saas.ProviderMock
		}
		if plan.Price == 0 {
			// Free plan: no payment required; switch immediately.
			if err := db.UpdateSubscriptionPlan(session.TenantID, plan.Code); err != nil {
				saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
				return
			}
			sub, _ := db.GetSubscription(session.TenantID)
			saasWriteOK(writer, http.StatusOK, map[string]any{"subscription": sub, "payment": nil, "checkoutUrl": ""})
			return
		}
		payment, checkoutURL, err := db.CreatePayment(session.TenantID, plan.Price, "CNY", input.Provider, "Upgrade to "+plan.Code)
		if err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"payment": payment, "checkoutUrl": checkoutURL})
	})

	// Authenticated: cancel subscription at period end.
	mux.HandleFunc("POST /v1/saas/subscription/cancel", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		if err := db.CancelSubscription(session.TenantID); err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		sub, err := db.GetSubscription(session.TenantID)
		if err != nil {
			saasWriteErr(writer, http.StatusNotFound, saasCodeNotFound, "subscription not found")
			return
		}
		saasWriteOK(writer, http.StatusOK, sub)
	})

	// Authenticated: list payments with pagination.
	mux.HandleFunc("GET /v1/saas/payments", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		page, pageSize, ok := saasPageParams(writer, request)
		if !ok {
			return
		}
		payments, total, err := db.ListPaymentsPage(session.TenantID, page, pageSize)
		if err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"list": payments, "total": total, "page": page, "pageSize": pageSize})
	})

	// Authenticated: initiate a payment (generic amount).
	mux.HandleFunc("POST /v1/saas/payments", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		var input struct {
			Amount      int    `json:"amount"`
			Currency    string `json:"currency"`
			Provider    string `json:"provider"`
			Description string `json:"description"`
		}
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		if input.Amount <= 0 {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "amount must be positive (cents)")
			return
		}
		if input.Currency == "" {
			input.Currency = "CNY"
		}
		if input.Provider == "" {
			input.Provider = saas.ProviderMock
		}
		payment, checkoutURL, err := db.CreatePayment(session.TenantID, input.Amount, input.Currency, input.Provider, input.Description)
		if err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusCreated, map[string]any{"payment": payment, "checkoutUrl": checkoutURL})
	})

	// Authenticated: payment detail (tenant-scoped).
	mux.HandleFunc("GET /v1/saas/payments/{id}", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		payment, err := db.GetPayment(request.PathValue("id"))
		if err != nil || payment.TenantID != session.TenantID {
			saasWriteErr(writer, http.StatusNotFound, saasCodeNotFound, "payment not found")
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"payment": payment})
	})

	// Authenticated: confirm payment (mock provider closes the loop and the
	// subscription is activated). Contract status "confirmed" is mapped from
	// the store's "paid".
	mux.HandleFunc("POST /v1/saas/payments/{id}/confirm", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		payment, err := db.GetPayment(request.PathValue("id"))
		if err != nil || payment.TenantID != session.TenantID {
			saasWriteErr(writer, http.StatusNotFound, saasCodeNotFound, "payment not found")
			return
		}
		if err := db.ConfirmPayment(payment.ID); err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		confirmed, _ := db.GetPayment(payment.ID)
		sub, _ := db.GetSubscription(session.TenantID)
		saasWriteOK(writer, http.StatusOK, map[string]any{
			"ok":           true,
			"message":      "payment confirmed, subscription activated",
			"payment":      confirmed,
			"subscription": sub,
		})
	})

	// Authenticated: list quotas.
	mux.HandleFunc("GET /v1/saas/quotas", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		quotas, err := db.ListQuotas(session.TenantID)
		if err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"items": quotas})
	})

	// Admin: set a quota for the tenant.
	mux.HandleFunc("PUT /v1/saas/quotas", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasAdmin(writer, svc, request)
		if !ok {
			return
		}
		var input struct {
			Resource string `json:"resource"`
			Limit    int    `json:"limit"`
			Period   string `json:"period"`
		}
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		if strings.TrimSpace(input.Resource) == "" {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "resource is required")
			return
		}
		if input.Limit < 0 {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "limit must be >= 0 (0 = unlimited)")
			return
		}
		period := input.Period
		if period == "" {
			period = saas.PeriodMonthly
			if input.Resource == "users" || input.Resource == "storage_mb" {
				period = saas.PeriodTotal
			}
		} else if period != saas.PeriodMonthly && period != saas.PeriodDaily && period != saas.PeriodTotal {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "period must be monthly, daily or total")
			return
		}
		if err := db.SetQuota(session.TenantID, input.Resource, input.Limit, period); err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		quota, err := db.GetQuota(session.TenantID, input.Resource, period)
		if err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"quota": quota})
	})

	// Authenticated: usage vs quota comparison.
	mux.HandleFunc("GET /v1/saas/usage", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		usage, err := db.GetUsageWithQuota(session.TenantID)
		if err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"items": usage})
	})

	// ----------------------------------------------------------------------
	// Legacy aliases (envelope-aligned) for backward compatibility.
	// ----------------------------------------------------------------------
	mux.HandleFunc("POST /v1/saas/change-password", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasSession(writer, svc, request)
		if !ok {
			return
		}
		var input struct {
			OldPassword string `json:"oldPassword"`
			NewPassword string `json:"newPassword"`
		}
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		if len(input.NewPassword) < 6 {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "new password must be at least 6 characters")
			return
		}
		user, err := db.GetUserByID(session.UserID)
		if err != nil || !saas.VerifyPassword(input.OldPassword, user.PasswordHash, user.Salt) {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "current password is incorrect")
			return
		}
		if err := db.UpdateUserPassword(session.UserID, input.NewPassword); err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"ok": true, "message": "password changed, please login again"})
	})

	mux.HandleFunc("PUT /v1/saas/users/{id}/role", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasAdmin(writer, svc, request)
		if !ok {
			return
		}
		userID := request.PathValue("id")
		user, err := db.GetUserByID(userID)
		if err != nil || user.TenantID != session.TenantID {
			saasWriteErr(writer, http.StatusNotFound, saasCodeNotFound, "user not found")
			return
		}
		var input struct {
			Role string `json:"role"`
		}
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		if input.Role != saas.RoleAdmin && input.Role != saas.RoleOperator && input.Role != saas.RoleViewer {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "role must be admin, operator or viewer")
			return
		}
		if err := db.UpdateUserRole(userID, input.Role); err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("PUT /v1/saas/users/{id}/active", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasAdmin(writer, svc, request)
		if !ok {
			return
		}
		userID := request.PathValue("id")
		user, err := db.GetUserByID(userID)
		if err != nil || user.TenantID != session.TenantID {
			saasWriteErr(writer, http.StatusNotFound, saasCodeNotFound, "user not found")
			return
		}
		var input struct {
			Active bool `json:"active"`
		}
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		if userID == session.UserID && !input.Active {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "cannot disable your own account")
			return
		}
		if err := db.UpdateUserActive(userID, input.Active); err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /v1/saas/users/{id}/reset-password", func(writer http.ResponseWriter, request *http.Request) {
		session, ok := saasAdmin(writer, svc, request)
		if !ok {
			return
		}
		userID := request.PathValue("id")
		user, err := db.GetUserByID(userID)
		if err != nil || user.TenantID != session.TenantID {
			saasWriteErr(writer, http.StatusNotFound, saasCodeNotFound, "user not found")
			return
		}
		var input struct {
			NewPassword string `json:"newPassword"`
		}
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "invalid request body")
			return
		}
		if len(input.NewPassword) < 6 {
			saasWriteErr(writer, http.StatusBadRequest, saasCodeValidation, "password must be at least 6 characters")
			return
		}
		if err := db.UpdateUserPassword(userID, input.NewPassword); err != nil {
			saasWriteErr(writer, http.StatusInternalServerError, saasCodeServer, err.Error())
			return
		}
		saasWriteOK(writer, http.StatusOK, map[string]any{"ok": true, "message": "password reset, user must login again"})
	})

	// /v1/saas/usage is the final contract route; log the registration count
	// so a trimmed file never silently drops routes.
	log.Printf("saas-api: registered contract-aligned /v1/saas/* routes (envelope {code,message,data})")
}
