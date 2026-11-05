// Package telemetry provides OpenTelemetry metrics and tracing for the
// gateway (G-2). A middleware records per-route request counters, latencies,
// and a server span; exporters are pluggable and default to an in-memory
// reader so tests observe real signals without external collectors.
package telemetry

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Meter names used by the middleware.
const (
	meterName = "ai-development-kernel/gateway"
)

// Telemetry owns the providers and middleware state.
type Telemetry struct {
	tracerProvider *sdktrace.TracerProvider
	meterProvider  *sdkmetric.MeterProvider
	tracer         trace.Tracer
	requestCount   metric.Int64Counter
	requestLatency metric.Float64Histogram
	reader         sdkmetric.Reader
	enabled        bool
}

// New creates a Telemetry instance. When disabled, middleware is a no-op and
// tests can still exercise the disabled path.
func New(enabled bool) (*Telemetry, error) {
	telemetry := &Telemetry{enabled: enabled}
	if !enabled {
		return telemetry, nil
	}
	tracerExporter, err := stdouttrace.New(stdouttrace.WithPrettyPrint())
	if err != nil {
		return nil, fmt.Errorf("create tracer exporter: %w", err)
	}
	telemetry.tracerProvider = sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(tracerExporter),
	)
	telemetry.reader = sdkmetric.NewManualReader()
	telemetry.meterProvider = sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(telemetry.reader),
	)
	otel.SetTracerProvider(telemetry.tracerProvider)
	otel.SetMeterProvider(telemetry.meterProvider)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))
	meter := telemetry.meterProvider.Meter(meterName)
	telemetry.tracer = telemetry.tracerProvider.Tracer("kernel-gateway")
	telemetry.requestCount, err = meter.Int64Counter("kernel.gateway.requests.total",
		metric.WithDescription("total gateway requests by route and status"))
	if err != nil {
		return nil, err
	}
	telemetry.requestLatency, err = meter.Float64Histogram("kernel.gateway.requests.duration",
		metric.WithDescription("gateway request latency in seconds"),
		metric.WithExplicitBucketBoundaries(0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10))
	if err != nil {
		return nil, err
	}
	return telemetry, nil
}

// Enabled reports whether the middleware records signals.
func (telemetry *Telemetry) Enabled() bool { return telemetry.enabled }

// Middleware wraps a handler with a server span and request metrics.
func (telemetry *Telemetry) Middleware(next http.Handler) http.Handler {
	if !telemetry.enabled {
		return next
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		ctx, span := telemetry.tracer.Start(request.Context(), request.Method+" "+request.URL.Path)
		recorder := &statusRecorder{ResponseWriter: writer, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(recorder, request.WithContext(ctx))
		elapsed := time.Since(start).Seconds()
		attributes := []attribute.KeyValue{
			attribute.String("http.method", request.Method),
			attribute.String("http.route", request.URL.Path),
			attribute.Int("http.status_code", recorder.status),
		}
		telemetry.requestCount.Add(ctx, 1, metric.WithAttributes(attributes...))
		telemetry.requestLatency.Record(ctx, elapsed, metric.WithAttributes(attributes...))
		span.SetAttributes(attributes...)
		if recorder.status >= 400 {
			span.SetStatus(codes.Error, "http error "+string(rune(recorder.status)))
		} else {
			span.SetStatus(codes.Ok, "")
		}
		span.End()
	})
}

// Collect returns the current metrics snapshot (test/ops aid).
func (telemetry *Telemetry) Collect(ctx context.Context) (*metricdata.ResourceMetrics, error) {
	if !telemetry.enabled {
		return nil, nil
	}
	resourceMetrics := &metricdata.ResourceMetrics{}
	if err := telemetry.reader.Collect(ctx, resourceMetrics); err != nil {
		return nil, err
	}
	return resourceMetrics, nil
}

// Shutdown flushes providers.
func (telemetry *Telemetry) Shutdown(ctx context.Context) error {
	if !telemetry.enabled {
		return nil
	}
	_ = telemetry.tracerProvider.Shutdown(ctx)
	return telemetry.meterProvider.Shutdown(ctx)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (recorder *statusRecorder) WriteHeader(status int) {
	recorder.status = status
	recorder.ResponseWriter.WriteHeader(status)
}
