//go:build saas

package main

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/auth"
	standalonesaas "github.com/ai-development-kernel/ai-development-kernel/bridges/standalone-saas"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
	"github.com/ai-development-kernel/ai-development-kernel/saas"
)

func commercialInitImpl(authMode string) (*commercialContext, auth.Authenticator, bool, error) {
	if authMode != "saas" {
		return nil, nil, false, nil
	}
	saasDBPath := strings.TrimSpace(os.Getenv("AI_KERNEL_SAAS_DB_PATH"))
	if saasDBPath == "" {
		saasDBPath = resolveKernelPath("data/saas.db")
	}
	saasDB, err := saas.Open(saasDBPath)
	if err != nil {
		return nil, nil, false, err
	}
	svc := saas.NewService(saasDB)
	authn := auth.NewSaaSAuthenticator(svc)
	log.Printf("SaaS commercial auth enabled (db: %s)", saasDBPath)

	if err := saasDB.EnsurePlatformTables(); err != nil {
		return nil, nil, false, err
	}
	pUser := strings.TrimSpace(os.Getenv("AI_KERNEL_PLATFORM_ADMIN_USERNAME"))
	pPass := strings.TrimSpace(os.Getenv("AI_KERNEL_PLATFORM_ADMIN_PASSWORD"))
	if pUser != "" && pPass != "" {
		booted, err := saasDB.BootPlatformAdmin(pUser, pPass)
		if err != nil {
			return nil, nil, false, err
		}
		if booted {
			log.Printf("platform-api: bootstrapped first platform admin (%s)", pUser)
		}
	}
	bootstrapped := false
	if count, err := saasDB.CountPlatformAdmins(); err == nil && count > 0 {
		bootstrapped = true
	} else if err != nil {
		return nil, nil, false, err
	}
	log.Printf("platform-api: bootstrapped=%v", bootstrapped)

	return &commercialContext{inner: svc}, authn, bootstrapped, nil
}

func commercialRegisterImpl(mux *http.ServeMux, ctx *commercialContext, platformBootstrapped bool) {
	svc, _ := ctx.inner.(*saas.Service)
	if svc == nil {
		return
	}
	registerSaaSAPI(mux, svc)
	registerPlatformAPI(mux, svc, platformBootstrapped)
}

func commercialStandaloneImpl() (map[string]gateway.Target, map[string]policy.Requirement, bool, error) {
	root := strings.TrimSpace(os.Getenv("AI_KERNEL_STANDALONE_SAAS_ROOT"))
	if root == "" {
		return nil, nil, false, nil
	}
	result := make(map[string]gateway.Target, 5)

	wsTarget, err := standalonesaas.NewWorkspaceStatusTarget(root)
	if err != nil {
		return nil, nil, false, err
	}
	result[standalonesaas.WorkspaceStatusReadCommand] = wsTarget

	tenantTarget, err := standalonesaas.NewTenantInfoTarget(root)
	if err != nil {
		return nil, nil, false, err
	}
	result[standalonesaas.TenantInfoReadCommand] = tenantTarget

	subTarget, err := standalonesaas.NewSubscriptionTarget(root)
	if err != nil {
		return nil, nil, false, err
	}
	result[standalonesaas.SubscriptionReadCommand] = subTarget

	quotaTarget, err := standalonesaas.NewQuotaTarget(root)
	if err != nil {
		return nil, nil, false, err
	}
	result[standalonesaas.QuotaReadCommand] = quotaTarget

	usageTarget, err := standalonesaas.NewUsageTarget(root)
	if err != nil {
		return nil, nil, false, err
	}
	result[standalonesaas.UsageReadCommand] = usageTarget

	reqs := map[string]policy.Requirement{
		standalonesaas.WorkspaceStatusReadCommand: {RequiredRoles: []string{"developer"}},
		standalonesaas.TenantInfoReadCommand:     {RequiredRoles: []string{"developer"}},
		standalonesaas.SubscriptionReadCommand:    {RequiredRoles: []string{"developer"}},
		standalonesaas.QuotaReadCommand:           {RequiredRoles: []string{"developer"}},
		standalonesaas.UsageReadCommand:           {RequiredRoles: []string{"developer"}},
	}
	log.Printf("Standalone SaaS bridge enabled (5 commands)")
	return result, reqs, true, nil
}

func commercialStatusCommandsImpl() []string {
	if strings.TrimSpace(os.Getenv("AI_KERNEL_STANDALONE_SAAS_ROOT")) == "" {
		return nil
	}
	return []string{
		standalonesaas.WorkspaceStatusReadCommand,
		standalonesaas.TenantInfoReadCommand,
		standalonesaas.SubscriptionReadCommand,
		standalonesaas.QuotaReadCommand,
		standalonesaas.UsageReadCommand,
	}
}

func commercialEnabledImpl() bool { return true }

// saasAdminOnly moves out of main.go because it depends on *saas.Service.
// It is referenced from saas_api.go / platform_api.go via the same package.
func saasAdminOnly(svc *saas.Service, next http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		session, err := svc.AuthenticateToken(extractBearerToken(request))
		if err != nil || session == nil {
			writeJSON(writer, http.StatusUnauthorized, errorResponse("UNAUTHORIZED", "authentication required", false, "auth"))
			return
		}
		if session.Role != saas.RoleAdmin {
			writeJSON(writer, http.StatusForbidden, errorResponse("FORBIDDEN", "admin role required", false, "auth"))
			return
		}
		next(writer, request)
	}
}
