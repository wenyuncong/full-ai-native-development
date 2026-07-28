package gerpjava_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	gerpjava "github.com/ai-development-kernel/ai-development-kernel/bridges/gerp-java"
)

func TestDocumentCapabilitiesTargetReturnsGERPOwnedProfiles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/v1/document-capabilities" {
			t.Fatalf("path = %s", request.URL.Path)
		}
		if got := request.Header.Get("Authorization"); got != "Bearer delegated-token" {
			t.Fatalf("authorization = %q", got)
		}
		_, _ = writer.Write([]byte(`{
      "code": 200,
      "message": "ok",
      "data": [{
        "documentType": "purchase_order",
        "businessCode": "purchase_order",
        "fieldPackageBacked": true,
        "actionDecisionRegistered": true,
        "pilot": false
      }]
    }`))
	}))
	defer server.Close()
	target, err := gerpjava.NewDocumentCapabilitiesTarget(gerpjava.AccessProfileTargetConfig{
		BaseURL:               server.URL,
		AuthorizationProvider: authorizationProvider("Bearer delegated-token"),
	})
	if err != nil {
		t.Fatalf("new target: %v", err)
	}
	result, err := target.Execute(context.Background(), testEnvelope())
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if result.Reference != "gerp://document-capabilities/1" {
		t.Fatalf("reference = %q", result.Reference)
	}
}
