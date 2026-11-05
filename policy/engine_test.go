package policy_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func TestLoadFileRejectsPartialRateLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"commands":{"demo.echo":{"requiredRoles":["developer"],"rateLimit":1}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.LoadFile(path); err == nil {
		t.Fatal("expected invalid rate limit configuration")
	}
}

func TestLoadFileLoadsGovernedCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"commands":{"demo.echo":{"requiredRoles":["developer"],"rateLimit":2,"rateWindowSeconds":60}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	requirements, err := policy.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := requirements["demo.echo"]; got.RateLimit != 2 || got.RateWindowSeconds != 60 {
		t.Fatalf("loaded requirement = %#v", got)
	}
}

func TestLoadFileRejectsFileNotFound(t *testing.T) {
	_, err := policy.LoadFile(filepath.Join(t.TempDir(), "nonexistent.json"))
	if err == nil {
		t.Fatal("expected error for nonexistent file")
	}
}

func TestLoadFileRejectsInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`invalid json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.LoadFile(path); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestLoadFileRejectsEmptyCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"commands":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.LoadFile(path); err == nil {
		t.Fatal("expected error for empty commands")
	}
}

func TestLoadFileRejectsEmptyCommandName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"commands":{"":{"requiredRoles":["developer"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.LoadFile(path); err == nil {
		t.Fatal("expected error for empty command name")
	}
}

func TestLoadFileRejectsNoRequiredRoles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"commands":{"demo.echo":{"requiredRoles":[]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.LoadFile(path); err == nil {
		t.Fatal("expected error for empty required roles")
	}
}

func TestLoadFileRejectsNegativeRateLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"commands":{"demo.echo":{"requiredRoles":["developer"],"rateLimit":-1,"rateWindowSeconds":60}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.LoadFile(path); err == nil {
		t.Fatal("expected error for negative rate limit")
	}
}

func TestLoadFileRejectsNegativeRateWindow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"commands":{"demo.echo":{"requiredRoles":["developer"],"rateLimit":10,"rateWindowSeconds":-1}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.LoadFile(path); err == nil {
		t.Fatal("expected error for negative rate window")
	}
}

func TestLoadFileRejectsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"commands":{"demo.echo":{"requiredRoles":["developer"],"unknownField":true}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.LoadFile(path); err == nil {
		t.Fatal("expected error for unknown fields")
	}
}

func TestNewEngineCopiesRequirements(t *testing.T) {
	original := map[string]policy.Requirement{
		"demo.echo": {RequiredRoles: []string{"developer"}},
	}
	engine := policy.NewEngine(original)
	// Modify original to verify engine has a copy
	original["demo.echo"] = policy.Requirement{RequiredRoles: []string{"admin"}}
	req, ok := engine.Requirement("demo.echo")
	if !ok {
		t.Fatal("expected command to exist")
	}
	if len(req.RequiredRoles) != 1 || req.RequiredRoles[0] != "developer" {
		t.Fatalf("engine should have copy of requirements, got %#v", req)
	}
}

func TestEvaluateCommandNotRegistered(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{})
	actor := policy.Actor{Subject: "user@example.com", TenantID: "tenant-1", Roles: []string{"developer"}}
	decision := engine.Evaluate("unknown.command", actor)
	if decision.Allowed {
		t.Fatal("expected command to be denied")
	}
	if decision.Reason != "command is not registered in policy" {
		t.Fatalf("unexpected reason: %s", decision.Reason)
	}
}

func TestEvaluateEmptySubject(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"demo.echo": {RequiredRoles: []string{"developer"}},
	})
	actor := policy.Actor{Subject: "", TenantID: "tenant-1", Roles: []string{"developer"}}
	decision := engine.Evaluate("demo.echo", actor)
	if decision.Allowed {
		t.Fatal("expected command to be denied")
	}
	if decision.Reason != "actor subject and tenant are required" {
		t.Fatalf("unexpected reason: %s", decision.Reason)
	}
}

func TestEvaluateEmptyTenantID(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"demo.echo": {RequiredRoles: []string{"developer"}},
	})
	actor := policy.Actor{Subject: "user@example.com", TenantID: "", Roles: []string{"developer"}}
	decision := engine.Evaluate("demo.echo", actor)
	if decision.Allowed {
		t.Fatal("expected command to be denied")
	}
	if decision.Reason != "actor subject and tenant are required" {
		t.Fatalf("unexpected reason: %s", decision.Reason)
	}
}

func TestEvaluateMissingRole(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"demo.echo": {RequiredRoles: []string{"admin"}},
	})
	actor := policy.Actor{Subject: "user@example.com", TenantID: "tenant-1", Roles: []string{"developer"}}
	decision := engine.Evaluate("demo.echo", actor)
	if decision.Allowed {
		t.Fatal("expected command to be denied")
	}
	if decision.Reason != "missing required role: admin" {
		t.Fatalf("unexpected reason: %s", decision.Reason)
	}
}

func TestEvaluateSingleRoleSatisfied(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"demo.echo": {RequiredRoles: []string{"developer"}},
	})
	actor := policy.Actor{Subject: "user@example.com", TenantID: "tenant-1", Roles: []string{"developer"}}
	decision := engine.Evaluate("demo.echo", actor)
	if !decision.Allowed {
		t.Fatalf("expected command to be allowed, reason: %s", decision.Reason)
	}
	if decision.ConfirmationNeeded {
		t.Fatal("expected no confirmation needed")
	}
}

func TestEvaluateMultipleRolesSatisfied(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"demo.echo": {RequiredRoles: []string{"developer", "reviewer"}},
	})
	actor := policy.Actor{Subject: "user@example.com", TenantID: "tenant-1", Roles: []string{"developer", "reviewer", "admin"}}
	decision := engine.Evaluate("demo.echo", actor)
	if !decision.Allowed {
		t.Fatalf("expected command to be allowed, reason: %s", decision.Reason)
	}
}

func TestEvaluateMultipleRolesMissingOne(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"demo.echo": {RequiredRoles: []string{"developer", "reviewer"}},
	})
	actor := policy.Actor{Subject: "user@example.com", TenantID: "tenant-1", Roles: []string{"developer"}}
	decision := engine.Evaluate("demo.echo", actor)
	if decision.Allowed {
		t.Fatal("expected command to be denied")
	}
	if decision.Reason != "missing required role: reviewer" {
		t.Fatalf("unexpected reason: %s", decision.Reason)
	}
}

func TestEvaluateConfirmationNeeded(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"demo.risky": {RequiredRoles: []string{"developer"}, ConfirmationNeeded: true},
	})
	actor := policy.Actor{Subject: "user@example.com", TenantID: "tenant-1", Roles: []string{"developer"}}
	decision := engine.Evaluate("demo.risky", actor)
	if !decision.Allowed {
		t.Fatalf("expected command to be allowed, reason: %s", decision.Reason)
	}
	if !decision.ConfirmationNeeded {
		t.Fatal("expected confirmation needed")
	}
}

func TestCapabilitiesReturnsSortedList(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"z.command": {RequiredRoles: []string{"admin"}},
		"a.command": {RequiredRoles: []string{"developer"}, ConfirmationNeeded: true},
		"m.command": {RequiredRoles: []string{"reviewer"}, RateLimit: 10, RateWindowSeconds: 60},
	})
	caps := engine.Capabilities()
	if len(caps) != 3 {
		t.Fatalf("expected 3 capabilities, got %d", len(caps))
	}
	if caps[0].Command != "a.command" || caps[1].Command != "m.command" || caps[2].Command != "z.command" {
		t.Fatalf("capabilities not sorted: %v, %v, %v", caps[0].Command, caps[1].Command, caps[2].Command)
	}
	// Verify it's a copy
	caps[0].Command = "modified"
	req, _ := engine.Requirement("a.command")
	if req.RequiredRoles[0] != "developer" {
		t.Fatal("modifying capability should not affect engine")
	}
}

func TestRequirementExists(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"demo.echo": {RequiredRoles: []string{"developer"}, ConfirmationNeeded: true},
	})
	req, ok := engine.Requirement("demo.echo")
	if !ok {
		t.Fatal("expected command to exist")
	}
	if len(req.RequiredRoles) != 1 || req.RequiredRoles[0] != "developer" {
		t.Fatalf("unexpected requirement: %#v", req)
	}
	if !req.ConfirmationNeeded {
		t.Fatal("expected confirmation needed")
	}
	// Verify it's a copy
	req.RequiredRoles[0] = "admin"
	req2, _ := engine.Requirement("demo.echo")
	if req2.RequiredRoles[0] != "developer" {
		t.Fatal("modifying requirement should not affect engine")
	}
}

func TestRequirementNotExists(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{})
	_, ok := engine.Requirement("unknown.command")
	if ok {
		t.Fatal("expected command to not exist")
	}
}

func TestRequirementsReturnsAll(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"demo.echo":  {RequiredRoles: []string{"developer"}},
		"demo.admin": {RequiredRoles: []string{"admin"}},
	})
	reqs := engine.Requirements()
	if len(reqs) != 2 {
		t.Fatalf("expected 2 requirements, got %d", len(reqs))
	}
	// Verify it's a copy
	reqs["demo.echo"] = policy.Requirement{RequiredRoles: []string{"modified"}}
	req2, _ := engine.Requirement("demo.echo")
	if req2.RequiredRoles[0] != "developer" {
		t.Fatal("modifying requirements map should not affect engine")
	}
}

func TestEmptyEngineDefaultDeny(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{})
	actor := policy.Actor{Subject: "user@example.com", TenantID: "tenant-1", Roles: []string{"admin"}}
	decision := engine.Evaluate("any.command", actor)
	if decision.Allowed {
		t.Fatal("empty engine should deny all commands")
	}
}

// 风险级对应测试（L0=无确认低风险，L1=需确认中风险，L2=高风险多角色）
func TestEvaluateRiskLevelL0NoConfirmation(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"demo.l0": {RequiredRoles: []string{"viewer"}, ConfirmationNeeded: false},
	})
	actor := policy.Actor{Subject: "user@example.com", TenantID: "tenant-1", Roles: []string{"viewer"}}
	decision := engine.Evaluate("demo.l0", actor)
	if !decision.Allowed {
		t.Fatalf("L0 command should be allowed, reason: %s", decision.Reason)
	}
	if decision.ConfirmationNeeded {
		t.Fatal("L0 risk should not require confirmation")
	}
}

func TestEvaluateRiskLevelL1WithConfirmation(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"demo.l1": {RequiredRoles: []string{"developer"}, ConfirmationNeeded: true},
	})
	actor := policy.Actor{Subject: "user@example.com", TenantID: "tenant-1", Roles: []string{"developer"}}
	decision := engine.Evaluate("demo.l1", actor)
	if !decision.Allowed {
		t.Fatalf("L1 command should be allowed with confirmation, reason: %s", decision.Reason)
	}
	if !decision.ConfirmationNeeded {
		t.Fatal("L1 risk should require confirmation")
	}
}

func TestEvaluateRiskLevelL2MultipleRoles(t *testing.T) {
	engine := policy.NewEngine(map[string]policy.Requirement{
		"demo.l2": {RequiredRoles: []string{"developer", "reviewer", "admin"}, ConfirmationNeeded: true},
	})
	// 满足所有角色
	actor := policy.Actor{Subject: "user@example.com", TenantID: "tenant-1", Roles: []string{"developer", "reviewer", "admin"}}
	decision := engine.Evaluate("demo.l2", actor)
	if !decision.Allowed {
		t.Fatalf("L2 command with all roles should be allowed, reason: %s", decision.Reason)
	}
	if !decision.ConfirmationNeeded {
		t.Fatal("L2 risk should require confirmation")
	}
	// 缺少一个角色
	actor2 := policy.Actor{Subject: "user@example.com", TenantID: "tenant-1", Roles: []string{"developer", "reviewer"}}
	decision2 := engine.Evaluate("demo.l2", actor2)
	if decision2.Allowed {
		t.Fatal("L2 command missing admin role should be denied")
	}
}
