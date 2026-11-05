package webhook

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
)

func TestDispatcherSendsSignedEvent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("X-AI-Kernel-Event") != "kernel.execution.completed" || request.Header.Get("X-AI-Kernel-Signature") == "" {
			t.Fatalf("headers = %#v", request.Header)
		}
		writer.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	dispatcher, err := New(server.URL, "test-secret")
	if err != nil {
		t.Fatal(err)
	}
	if err := dispatcher.Send(context.Background(), audit.Record{Evidence: audit.Evidence{
		ExecutionID: "exec-webhook", Command: "demo.echo", RecordedAt: time.Now().UTC(),
	}}); err != nil {
		t.Fatal(err)
	}
}
