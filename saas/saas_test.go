//go:build saas

package saas

import (
	"path/filepath"
	"testing"
)

func openTestDB(t *testing.T) *DB {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestOpenEnablesWAL(t *testing.T) {
	db := openTestDB(t)
	var mode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}
}

func TestPlansCatalog(t *testing.T) {
	plans := Plans()
	if len(plans) != 3 {
		t.Fatalf("Plans() len = %d, want 3", len(plans))
	}
	want := []string{PlanFree, PlanStandard, PlanPro}
	for i, p := range plans {
		if p.Code != want[i] {
			t.Errorf("plans[%d].Code = %q, want %q", i, p.Code, want[i])
		}
		if p.Currency != "CNY" {
			t.Errorf("plans[%d].Currency = %q, want CNY", i, p.Currency)
		}
		if len(p.Quotas) == 0 {
			t.Errorf("plans[%d].Quotas empty", i)
		}
	}
	if p, ok := PlanByCode(PlanStandard); !ok || p.Price != 4900 {
		t.Errorf("PlanByCode(standard) = %+v ok=%v, want price 4900", p, ok)
	}
	if _, ok := PlanByCode("enterprise"); ok {
		t.Error("PlanByCode(enterprise) should not exist (contract enum free/standard/pro)")
	}
}

func TestFullCommercialFlow(t *testing.T) {
	db := openTestDB(t)
	svc := NewService(db)

	// Register tenant + admin.
	tenant, admin, err := svc.RegisterTenant("acme", "alice", "Secret123!")
	if err != nil {
		t.Fatalf("RegisterTenant: %v", err)
	}
	if tenant.Plan != PlanFree {
		t.Errorf("tenant.Plan = %q, want free", tenant.Plan)
	}
	if admin.Role != RoleAdmin {
		t.Errorf("admin.Role = %q, want admin", admin.Role)
	}
	// Default quotas from free plan.
	quotas, err := db.ListQuotas(tenant.ID)
	if err != nil {
		t.Fatalf("ListQuotas: %v", err)
	}
	if len(quotas) != 4 {
		t.Errorf("default quotas = %d, want 4 (users/missions/api_calls/storage_mb)", len(quotas))
	}
	sub, err := db.GetSubscription(tenant.ID)
	if err != nil || sub.Plan != PlanFree || sub.Status != SubActive {
		t.Errorf("subscription = %+v err=%v, want free/active", sub, err)
	}

	// Duplicate tenant -> conflict.
	if _, _, err := svc.RegisterTenant("acme", "bob", "Secret123!"); err == nil || err.Error() != "tenant name already exists" {
		t.Errorf("duplicate register err = %v, want 'tenant name already exists'", err)
	}

	// Login.
	session, err := svc.Login("acme", "alice", "Secret123!")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if session.Token == "" || session.TenantID != tenant.ID {
		t.Errorf("session = %+v", session)
	}
	if _, err := svc.Login("acme", "alice", "WrongPW!9"); err == nil {
		t.Error("Login with wrong password should fail")
	}
	if s, _ := svc.AuthenticateToken("bogus-token"); s != nil {
		t.Error("bogus token must yield nil session")
	}
	if s, _ := svc.AuthenticateToken(session.Token); s == nil || s.Username != "alice" {
		t.Errorf("AuthenticateToken(valid) = %+v", s)
	}

	// Users CRUD.
	op, err := db.CreateUser(tenant.ID, "bob", "Secret123!", RoleOperator)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	users, total, err := db.ListUsersPage(tenant.ID, 1, 20, "", "")
	if err != nil || total != 2 || len(users) != 2 {
		t.Errorf("ListUsersPage = %d/%d err=%v, want 2/2", len(users), total, err)
	}
	page, total, err := db.ListUsersPage(tenant.ID, 1, 1, "", RoleOperator)
	if err != nil || total != 1 || len(page) != 1 || page[0].Username != "bob" {
		t.Errorf("ListUsersPage(role=operator) = %d/%d err=%v", len(page), total, err)
	}
	if err := db.UpdateUserRole(op.ID, RoleViewer); err != nil {
		t.Fatalf("UpdateUserRole: %v", err)
	}
	got, _ := db.GetUserByID(op.ID)
	if got.Role != RoleViewer {
		t.Errorf("after role update role = %q", got.Role)
	}
	if err := db.UpdateUserActive(op.ID, false); err != nil {
		t.Fatalf("UpdateUserActive: %v", err)
	}
	if _, err := svc.Login("acme", "bob", "Secret123!"); err == nil {
		t.Error("disabled user must not log in")
	}
	if err := db.UpdateUserActive(op.ID, true); err != nil {
		t.Fatalf("re-enable: %v", err)
	}
	opSess, err := svc.Login("acme", "bob", "Secret123!")
	if err != nil {
		t.Fatalf("re-login: %v", err)
	}
	if err := db.UpdateUserPassword(op.ID, "NewPass456!"); err != nil {
		t.Fatalf("UpdateUserPassword: %v", err)
	}
	if s, _ := svc.AuthenticateToken(opSess.Token); s != nil {
		t.Error("password change must invalidate sessions")
	}
	if err := db.DeleteUser(op.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}

	// Payments + subscription upgrade (mock provider closes the loop).
	payment, checkout, err := db.CreatePayment(tenant.ID, PlanPrices[PlanStandard], "CNY", ProviderMock, "Upgrade to standard")
	if err != nil {
		t.Fatalf("CreatePayment: %v", err)
	}
	if payment.Status != PaymentPending || checkout == "" {
		t.Errorf("payment = %+v checkout=%q, want pending + checkout url", payment, checkout)
	}
	payments, total, err := db.ListPaymentsPage(tenant.ID, 1, 20)
	if err != nil || total != 1 || len(payments) != 1 {
		t.Errorf("ListPaymentsPage = %d/%d err=%v", len(payments), total, err)
	}
	if err := db.ConfirmPayment(payment.ID); err != nil {
		t.Fatalf("ConfirmPayment: %v", err)
	}
	confirmed, _ := db.GetPayment(payment.ID)
	if confirmed.Status != PaymentPaid || confirmed.PaidAt == nil {
		t.Errorf("confirmed payment = %+v, want paid with paidAt", confirmed)
	}
	sub, err = db.GetSubscription(tenant.ID)
	if err != nil || sub.Plan != PlanStandard {
		t.Errorf("subscription after confirm = %+v err=%v, want standard", sub, err)
	}
	quotas, _ = db.ListQuotas(tenant.ID)
	for _, q := range quotas {
		if q.Resource == "users" && q.Limit != 20 {
			t.Errorf("users quota after upgrade = %d, want 20 (standard)", q.Limit)
		}
	}

	// Quotas: custom set + usage vs quota.
	if err := db.SetQuota(tenant.ID, "api_calls", 2500, PeriodMonthly); err != nil {
		t.Fatalf("SetQuota: %v", err)
	}
	q, err := db.GetQuota(tenant.ID, "api_calls", PeriodMonthly)
	if err != nil || q.Limit != 2500 {
		t.Errorf("GetQuota = %+v err=%v, want 2500", q, err)
	}
	if err := db.IncrementUsage(tenant.ID, "api_calls", 3); err != nil {
		t.Fatalf("IncrementUsage: %v", err)
	}
	usage, err := db.GetUsageWithQuota(tenant.ID)
	if err != nil {
		t.Fatalf("GetUsageWithQuota: %v", err)
	}
	var apiUsage *map[string]any
	for i := range usage {
		if usage[i]["resource"] == "api_calls" {
			apiUsage = &usage[i]
		}
	}
	if apiUsage == nil || (*apiUsage)["current"] != 3 || (*apiUsage)["limit"] != 2500 {
		t.Errorf("api_calls usage = %+v, want current=3 limit=2500", apiUsage)
	}
	allowed, limit, current, err := db.CheckQuota(tenant.ID, "api_calls")
	if err != nil || !allowed || limit != 2500 || current != 3 {
		t.Errorf("CheckQuota = allowed=%v limit=%d current=%d err=%v", allowed, limit, current, err)
	}
	if ok, err := svc.CheckAndIncrement(tenant.ID, "api_calls", 10); !ok || err != nil {
		t.Errorf("CheckAndIncrement = %v err=%v", ok, err)
	}

	// Cancel subscription.
	if err := db.CancelSubscription(tenant.ID); err != nil {
		t.Fatalf("CancelSubscription: %v", err)
	}
	sub, _ = db.GetSubscription(tenant.ID)
	if !sub.CancelAtPeriodEnd {
		t.Error("CancelSubscription must set cancel_at_period_end")
	}
}

func TestGatewaySaaSAuthenticator(t *testing.T) {
	db := openTestDB(t)
	svc := NewService(db)
	_, _, err := svc.RegisterTenant("authco", "root", "Secret123!")
	if err != nil {
		t.Fatalf("RegisterTenant: %v", err)
	}
	session, err := svc.Login("authco", "root", "Secret123!")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	subject, tenantID, roles, ok := svc.ValidateToken(session.Token)
	if !ok || subject != "root" || tenantID == "" || len(roles) != 1 || roles[0] != RoleAdmin {
		t.Errorf("ValidateToken = %q/%q/%v/%v", subject, tenantID, roles, ok)
	}
	_, _, _, ok = svc.ValidateToken("nope")
	if ok {
		t.Error("ValidateToken(bogus) must fail")
	}
}
