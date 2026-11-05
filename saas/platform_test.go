//go:build saas

package saas

import (
	"path/filepath"
	"testing"
)

func openTestPlatformDB(t *testing.T) *DB {
	t.Helper()
	dir := t.TempDir()
	db, err := Open(filepath.Join(dir, "saas.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestPlatformTablesIdempotent(t *testing.T) {
	db := openTestPlatformDB(t)
	if err := db.EnsurePlatformTables(); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if err := db.EnsurePlatformTables(); err != nil {
		t.Fatalf("second migrate (must be idempotent): %v", err)
	}
}

func TestBootPlatformAdminOnlyWhenEmpty(t *testing.T) {
	db := openTestPlatformDB(t)
	if err := db.EnsurePlatformTables(); err != nil {
		t.Fatal(err)
	}
	booted, err := db.BootPlatformAdmin("root", "Secret123!")
	if err != nil || !booted {
		t.Fatalf("boot: booted=%v err=%v", booted, err)
	}
	// Second boot must not create another admin.
	booted2, err := db.BootPlatformAdmin("root2", "Secret456!")
	if err != nil || booted2 {
		t.Fatalf("second boot should be no-op: booted=%v err=%v", booted2, err)
	}
	count, _ := db.CountPlatformAdmins()
	if count != 1 {
		t.Fatalf("expected 1 admin, got %d", count)
	}
	// Password hash must be verifiable.
	admin, err := db.GetPlatformAdminByUsername("root")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword("Secret123!", admin.PasswordHash, admin.Salt) {
		t.Fatal("password verify failed")
	}
	if VerifyPassword("wrong", admin.PasswordHash, admin.Salt) {
		t.Fatal("wrong password should not verify")
	}
}

func TestPlatformSessionIsolatedFromTenantSession(t *testing.T) {
	db := openTestPlatformDB(t)
	db.EnsurePlatformTables()
	db.BootPlatformAdmin("root", "Secret123!")
	admin, _ := db.GetPlatformAdminByUsername("root")

	// Real tenant + user + tenant session.
	tenant2, err := db.CreateTenant("acme", PlanFree)
	if err != nil {
		t.Fatal(err)
	}
	tenantUser, err := db.CreateUser(tenant2.ID, "opuser", "OpPass123!", RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	tenantSession, err := db.CreateSession(tenantUser)
	if err != nil {
		t.Fatal(err)
	}

	// Platform session
	platformSession, err := db.CreatePlatformSession(admin)
	if err != nil {
		t.Fatal(err)
	}

	// Cross-check: platform token must NOT resolve as tenant session, and tenant token must NOT resolve as platform session.
	if s, _ := db.GetSession(platformSession.Token); s != nil {
		t.Fatal("platform token must not be accepted as tenant session")
	}
	if s, _ := db.GetPlatformSession(tenantSession.Token); s != nil {
		t.Fatal("tenant token must not be accepted as platform session")
	}
	// Positive: platform token resolves only via GetPlatformSession.
	if s, _ := db.GetPlatformSession(platformSession.Token); s == nil || s.AdminID != admin.ID {
		t.Fatal("platform token should resolve as platform session")
	}
}

func TestPlatformAuditRecordedOnWrite(t *testing.T) {
	db := openTestPlatformDB(t)
	db.EnsurePlatformTables()
	db.BootPlatformAdmin("root", "Secret123!")
	admin, _ := db.GetPlatformAdminByUsername("root")

	if err := db.RecordPlatformAudit(admin.ID, PlatformActProvision, "tenant", "tid-1", "created tenant acme"); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordPlatformAudit(admin.ID, PlatformActBan, "tenant", "tid-2", "banned"); err != nil {
		t.Fatal(err)
	}

	entries, total, err := db.ListPlatformAuditPage(1, 20, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(entries) != 2 {
		t.Fatalf("expected 2 audit entries, got total=%d len=%d", total, len(entries))
	}
	// Filter by action
	entries, total, err = db.ListPlatformAuditPage(1, 20, PlatformActBan, "")
	if err != nil || total != 1 || entries[0].Action != PlatformActBan {
		t.Fatalf("action filter failed: total=%d entry=%v err=%v", total, entries, err)
	}
}

func TestPlatformTenantStatusTransitions(t *testing.T) {
	db := openTestPlatformDB(t)
	db.EnsurePlatformTables()
	tenant, err := db.CreateTenant("acme", PlanFree)
	if err != nil {
		t.Fatal(err)
	}
	if tenant.Status != TenantActive {
		t.Fatalf("expected active, got %s", tenant.Status)
	}
	if err := db.UpdateTenantStatus(tenant.ID, TenantSuspended); err != nil {
		t.Fatal(err)
	}
	loaded, _ := db.GetTenant(tenant.ID)
	if loaded.Status != TenantSuspended {
		t.Fatalf("expected suspended, got %s", loaded.Status)
	}
	if err := db.UpdateTenantStatus(tenant.ID, TenantBanned); err != nil {
		t.Fatal(err)
	}
	loaded, _ = db.GetTenant(tenant.ID)
	if loaded.Status != TenantBanned {
		t.Fatalf("expected banned, got %s", loaded.Status)
	}
}

func TestPlatformMetricsAcrossTenants(t *testing.T) {
	db := openTestPlatformDB(t)
	db.EnsurePlatformTables()
	t1, _ := db.CreateTenant("acme", PlanStandard)
	t2, _ := db.CreateTenant("globex", PlanPro)
	_, _ = db.CreateTenant("initech", PlanFree)
	_ = t1
	_ = t2
	db.CreateUser(t1.ID, "alice", "Pass12345!", RoleAdmin)
	db.CreateUser(t2.ID, "bob", "Pass12345!", RoleAdmin)

	metrics, err := db.Metrics()
	if err != nil {
		t.Fatal(err)
	}
	if metrics.TenantTotal != 3 {
		t.Fatalf("expected 3 tenants, got %d", metrics.TenantTotal)
	}
	if metrics.TenantByPlan["standard"] != 1 || metrics.TenantByPlan["pro"] != 1 || metrics.TenantByPlan["free"] != 1 {
		t.Fatalf("plan distribution wrong: %v", metrics.TenantByPlan)
	}
	if metrics.UserTotal != 2 {
		t.Fatalf("expected 2 users, got %d", metrics.UserTotal)
	}
	// MRR computed from plan prices * active tenant count.
	if metrics.MRRCents <= 0 {
		t.Fatalf("expected positive MRR, got %d", metrics.MRRCents)
	}
}

func TestPlatformListAllTenantsFilters(t *testing.T) {
	db := openTestPlatformDB(t)
	db.EnsurePlatformTables()
	db.CreateTenant("acme", PlanFree)
	db.CreateTenant("globex", PlanStandard)
	db.CreateTenant("initech", PlanPro)

	all, total, err := db.ListAllTenantsPage(1, 20, "", "", "")
	if err != nil || total != 3 || len(all) != 3 {
		t.Fatalf("all: total=%d len=%d err=%v", total, len(all), err)
	}
	filtered, total, err := db.ListAllTenantsPage(1, 20, "acme", "", "")
	if err != nil || total != 1 || filtered[0].Name != "acme" {
		t.Fatalf("keyword filter: total=%d len=%d name=%s err=%v", total, len(filtered), func() string {
			if len(filtered) > 0 {
				return filtered[0].Name
			}
			return ""
		}(), err)
	}
	filtered, total, err = db.ListAllTenantsPage(1, 20, "", "", PlanStandard)
	if err != nil || total != 1 || filtered[0].Plan != PlanStandard {
		t.Fatalf("plan filter: total=%d plan=%s err=%v", total, func() string {
			if len(filtered) > 0 {
				return filtered[0].Plan
			}
			return ""
		}(), err)
	}
}

func TestValidatePasswordStrength(t *testing.T) {
	cases := []struct {
		name     string
		password string
		wantErr  bool
	}{
		{"good", "Secret123!", false},
		{"too-short", "Sec1!", true},
		{"no-upper", "secret123!", true},
		{"no-lower", "SECRET123!", true},
		{"no-digit", "Secret!!!", true},
		{"no-special", "Secret1234", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePasswordStrength(tc.password)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for %q", tc.password)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.password, err)
			}
		})
	}
}

func TestMetricsMRRAndRevenueBreakdown(t *testing.T) {
	db := openTestPlatformDB(t)
	db.EnsurePlatformTables()
	// Two active tenants on paid plans, one banned (should not contribute to MRR).
	activeStandard, _ := db.CreateTenant("acme", PlanStandard)
	activePro, _ := db.CreateTenant("globex", PlanPro)
	banned, _ := db.CreateTenant("initech", PlanPro)
	db.UpdateTenantStatus(banned.ID, TenantBanned)

	// Manually insert payments with known status to avoid ConfirmPayment side-effects.
	db.Exec(`INSERT INTO payments (id, tenant_id, amount, currency, status, provider, description, created_at) VALUES ('p1', ?, 4900, 'CNY', 'paid', 'mock', 'monthly', ?)`, activeStandard.ID, now())
	db.Exec(`INSERT INTO payments (id, tenant_id, amount, currency, status, provider, description, created_at) VALUES ('p2', ?, 5000, 'CNY', 'pending', 'mock', 'pending', ?)`, activeStandard.ID, now())
	db.Exec(`INSERT INTO payments (id, tenant_id, amount, currency, status, provider, description, created_at) VALUES ('p3', ?, 9900, 'CNY', 'refunded', 'mock', 'refunded', ?)`, activePro.ID, now())

	metrics, err := db.Metrics()
	if err != nil {
		t.Fatal(err)
	}
	// MRR: active standard (4900) + active pro (9900), banned excluded.
	if metrics.MRRCents != 4900+9900 {
		t.Fatalf("MRR = %d, want %d (banned pro should be excluded)", metrics.MRRCents, 4900+9900)
	}
	if metrics.PaidTotalCents != 4900 {
		t.Fatalf("paid = %d, want 4900", metrics.PaidTotalCents)
	}
	if metrics.PendingRevenueCents != 5000 {
		t.Fatalf("pending = %d, want 5000", metrics.PendingRevenueCents)
	}
	if metrics.RefundedCents != 9900 {
		t.Fatalf("refunded = %d, want 9900", metrics.RefundedCents)
	}
	if metrics.RecognizedRevenueCents != 4900-9900 {
		t.Fatalf("recognized = %d, want %d", metrics.RecognizedRevenueCents, 4900-9900)
	}
}

func TestAuditExportCursor(t *testing.T) {
	db := openTestPlatformDB(t)
	db.EnsurePlatformTables()
	db.BootPlatformAdmin("root", "Secret123!")
	admin, _ := db.GetPlatformAdminByUsername("root")
	for i := 0; i < 5; i++ {
		db.RecordPlatformAudit(admin.ID, PlatformActSuspend, "tenant", "tid", "item")
	}
	all, err := db.ListAuditExport("", "", 100)
	if err != nil || len(all) != 5 {
		t.Fatalf("all: len=%d err=%v", len(all), err)
	}
	// Limit caps the page size.
	limited, err := db.ListAuditExport("", "", 2)
	if err != nil || len(limited) != 2 {
		t.Fatalf("limit=2: len=%d err=%v", len(limited), err)
	}
}

func TestQuotaExceededCheckAndIncrementFalse(t *testing.T) {
	db := openTestPlatformDB(t)
	tenant, _ := db.CreateTenant("limitco", PlanFree)
	// Set api_calls quota to 5.
	db.SetQuota(tenant.ID, "api_calls", 5, PeriodMonthly)
	svc := NewService(db)
	// Use up to 5.
	ok, err := svc.CheckAndIncrement(tenant.ID, "api_calls", 5)
	if err != nil || !ok {
		t.Fatalf("first batch ok=%v err=%v", ok, err)
	}
	// Next call should fail (quota exhausted).
	ok, err = svc.CheckAndIncrement(tenant.ID, "api_calls", 1)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if ok {
		t.Fatal("expected false when quota exhausted")
	}
}
