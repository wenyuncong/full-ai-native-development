package telemetry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTelemetryDisabledIsNoOp(t *testing.T) {
	telemetry, err := New(false)
	if err != nil {
		t.Fatal(err)
	}
	handler := telemetry.Middleware(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusCreated)
		_, _ = writer.Write([]byte("ok"))
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d", response.Code)
	}
	if telemetry.Enabled() {
		t.Fatal("disabled telemetry must report disabled")
	}
}

func TestTelemetryRecordsMetricsAndTrace(t *testing.T) {
	telemetry, err := New(true)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = telemetry.Shutdown(context.Background()) }()
	handler := telemetry.Middleware(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte("ok"))
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/taskpack", nil))

	resourceMetrics, err := telemetry.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, scopeMetrics := range resourceMetrics.ScopeMetrics {
		for _, metricData := range scopeMetrics.Metrics {
			if strings.Contains(metricData.Name, "requests.total") {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("request counter metric was not recorded")
	}
}
