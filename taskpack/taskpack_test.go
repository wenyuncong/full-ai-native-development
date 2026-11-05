package taskpack

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
)

func TestGenerateIsIdempotentAndDeterministic(t *testing.T) {
	request := GenerateRequest{
		Goal:       "为交付看板提供领域服务",
		TemplateID: TemplateDomainService,
		Inputs:     []Input{{Name: "entity", Type: "string", Required: true, Description: "看板条目"}},
	}
	first, err := Generate(request, "delivery-board")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Generate(request, "delivery-board")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("generation not idempotent: %s != %s", first.ID, second.ID)
	}
	if len(first.ID) != len("tpk_")+16 {
		t.Fatalf("id %q must be tpk_<hash16>", first.ID)
	}
	if first.Version != Version {
		t.Fatalf("version = %q", first.Version)
	}
	if first.Provenance.GeneratedBy != "deterministic" {
		t.Fatalf("generatedBy = %q", first.Provenance.GeneratedBy)
	}
	if err := Validate(first); err != nil {
		t.Fatalf("generated pack invalid: %v", err)
	}
}

func TestAllTemplatesGenerateValidPacks(t *testing.T) {
	for _, candidate := range Templates() {
		pack, err := Generate(GenerateRequest{Goal: "实现" + candidate.Summary, TemplateID: candidate.ID}, "probe")
		if err != nil {
			t.Fatalf("template %s failed: %v", candidate.ID, err)
		}
		if pack.TemplateID != candidate.ID {
			t.Fatalf("template mismatch: %s != %s", pack.TemplateID, candidate.ID)
		}
		if len(pack.Tasks) == 0 || len(pack.Acceptance) == 0 {
			t.Fatalf("template %s produced empty tasks/acceptance", candidate.ID)
		}
		if err := Validate(pack); err != nil {
			t.Fatalf("template %s pack invalid: %v", candidate.ID, err)
		}
	}
}

func TestValidateRejectsViolations(t *testing.T) {
	pack, err := Generate(GenerateRequest{Goal: "合法目标", TemplateID: TemplateDomainService}, "p")
	if err != nil {
		t.Fatal(err)
	}
	pack.Goal = ""
	if err := Validate(pack); err == nil {
		t.Fatal("expected goal length error")
	}
	pack, _ = Generate(GenerateRequest{Goal: "合法目标", TemplateID: TemplateDomainService}, "p")
	pack.Risks = append(pack.Risks, Risk{ID: "r9", Description: "x", Level: "critical"})
	if err := Validate(pack); err == nil {
		t.Fatal("expected risk level error")
	}
	pack, _ = Generate(GenerateRequest{Goal: "合法目标", TemplateID: TemplateDomainService}, "p")
	pack.Boundaries = append(pack.Boundaries, Boundary{Kind: "audit", Rule: "x"})
	if err := Validate(pack); err == nil {
		t.Fatal("expected boundary kind error")
	}
}

func TestStorePersistsAndLists(t *testing.T) {
	root := t.TempDir()
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	pack, err := Generate(GenerateRequest{Goal: "领域服务一", TemplateID: TemplateDomainService}, "t")
	if err != nil {
		t.Fatal(err)
	}
	if _, created, err := store.Save(pack, false); err != nil || !created {
		t.Fatalf("save: created=%v err=%v", created, err)
	}
	// Same id save returns existing without overwrite (idempotent).
	if _, created, err := store.Save(pack, false); err != nil || created {
		t.Fatalf("second save should be idempotent no-op: created=%v err=%v", created, err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	found, err := reloaded.Find(pack.ID)
	if err != nil {
		t.Fatalf("reload find: %v", err)
	}
	if found.Goal != pack.Goal {
		t.Fatalf("reloaded goal mismatch: %q != %q", found.Goal, pack.Goal)
	}
	items, total := reloaded.List("", "", 20, 0)
	if total != 1 || len(items) != 1 {
		t.Fatalf("list total=%d len=%d", total, len(items))
	}
}

func TestDomainMapDerivedFromProjectModel(t *testing.T) {
	project := &projectmodel.Map{
		Version: "0.1.0", ProjectID: "demo", Name: "Demo",
		Capabilities: []projectmodel.Capability{
			{ID: "c1", Name: "demo.echo", Owner: "host", Entry: "demo", Risk: "L0", Status: "active"},
			{ID: "c2", Name: "host.deploy", Owner: "host", Entry: "deploy", HostCommand: "host.deploy", Risk: "L2", Status: "active"},
		},
	}
	domainMap, err := DomainMapFrom(project)
	if err != nil {
		t.Fatal(err)
	}
	if domainMap.Version != "domain-map.v1" {
		t.Fatalf("version = %q", domainMap.Version)
	}
	if len(domainMap.Capabilities) != 2 {
		t.Fatalf("capabilities = %d", len(domainMap.Capabilities))
	}
	if !domainMap.Capabilities[0].Active {
		t.Fatal("active capability should be active")
	}
	for _, capability := range domainMap.Capabilities {
		if capability.DomainRef == "" {
			t.Fatalf("capability %s has no domainRef", capability.Command)
		}
	}
	// IDs must be derived from stable capability.ID, not slug of Chinese name.
	if domainMap.Capabilities[0].ID != "cap_c1" {
		t.Fatalf("capability[0].ID = %q, want cap_c1", domainMap.Capabilities[0].ID)
	}
	// Risk levels normalized: L0->low, L2->high.
	wantRisk := map[string]string{"demo.echo": "low", "host.deploy": "high"}
	for _, c := range domainMap.Capabilities {
		if wantRisk[c.Command] != c.RiskLevel {
			t.Fatalf("risk for %s = %q, want %q", c.Command, c.RiskLevel, wantRisk[c.Command])
		}
	}
}

func TestCleanCapabilityIDNeverEmitsEmptyOrCollides(t *testing.T) {
	// Pure-Chinese name with empty slug must fall back to a hash, not "cap_".
	got := cleanCapabilityID("")
	if got == "cap_" || got == "" {
		t.Fatalf("cleanCapabilityID(\"\") = %q, must not be empty", got)
	}
	// ASCII id keeps prefix.
	if got := cleanCapabilityID("cap_ai"); got != "cap_cap_ai" {
		t.Fatalf("cleanCapabilityID(cap_ai) = %q", got)
	}
	// Deterministic.
	if cleanCapabilityID("cap_ai") != cleanCapabilityID("cap_ai") {
		t.Fatal("cleanCapabilityID must be deterministic")
	}
}

func TestNormalizeRiskLevel(t *testing.T) {
	cases := map[string]string{
		"":      "medium",
		"L0":    "low",
		"L1":    "medium",
		"L2":    "high",
		"LOW":   "low",
		"high":  "high",
		"bogus": "medium",
	}
	for in, want := range cases {
		if got := projectmodel.NormalizeRiskLevel(in); got != want {
			t.Errorf("NormalizeRiskLevel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompleteReturnsSkeletonWithoutLLM(t *testing.T) {
	actor := policy.Actor{Subject: "dev@example.com", TenantID: "demo", Roles: []string{"developer"}}
	skeleton, err := Complete(CompleteRequest{Goal: "生成仓库上下文包"}, actor)
	if err != nil {
		t.Fatal(err)
	}
	if skeleton.Status != "pending_completion" {
		t.Fatalf("status = %q", skeleton.Status)
	}
	if len(skeleton.PendingFields) == 0 {
		t.Fatal("pending fields must be declared")
	}
	if skeleton.EnvelopePreview.Command != "taskpack.complete" {
		t.Fatalf("envelope command = %q", skeleton.EnvelopePreview.Command)
	}
	if skeleton.EnvelopePreview.Actor.Subject != actor.Subject {
		t.Fatal("envelope actor mismatch")
	}
}

func TestEnqueueBuildsValidatedEnvelopePreview(t *testing.T) {
	pack, err := Generate(GenerateRequest{Goal: "交付看板领域服务", TemplateID: TemplateDomainService}, "delivery-board")
	if err != nil {
		t.Fatal(err)
	}
	actor := policy.Actor{Subject: "dev@example.com", TenantID: "demo", Roles: []string{"developer"}}
	envelope, err := Enqueue(pack, EnqueueRequest{IdempotencyKey: "tpk-enqueue-test"}, actor)
	if err != nil {
		t.Fatal(err)
	}
	if envelope.Command != "taskpack.apply" {
		t.Fatalf("command = %q", envelope.Command)
	}
	if envelope.Payload["id"] != pack.ID {
		t.Fatalf("payload id mismatch: %v", envelope.Payload["id"])
	}
	encoded, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	var parsed gateway.Envelope
	if err := json.Unmarshal(encoded, &parsed); err != nil {
		t.Fatalf("envelope preview must round-trip: %v", err)
	}
}

var _ = os.Getenv
var _ = filepath.Join
var _ = time.Now
