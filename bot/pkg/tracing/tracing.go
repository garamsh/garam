// Package tracing turns on a garam-bot process's traces from the standard OpenTelemetry environment
// (garam#2961): the OTLP exporter's own variables name where spans go, and a process whose environment
// names no endpoint exports nothing and opens no connection for it. No setting of its own is read.
//
// It is lib/tracing's twin for the code under bot/, which imports nothing of garam outside bot/
// (garam ADR-0218); a change to one is made to the other.
package tracing

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
)

// NewExporter answers the OTLP span exporter the environment configures, or nil where it names no
// endpoint: neither OTEL_EXPORTER_OTLP_TRACES_ENDPOINT nor OTEL_EXPORTER_OTLP_ENDPOINT is set, or
// OTEL_SDK_DISABLED is true, or OTEL_TRACES_EXPORTER is none. The protocol is
// OTEL_EXPORTER_OTLP_TRACES_PROTOCOL's, else OTEL_EXPORTER_OTLP_PROTOCOL's, http/protobuf where
// neither is set; the exporter reads the rest of its variables itself.
func NewExporter(ctx context.Context) (sdktrace.SpanExporter, error) {
	if !exporting() {
		return nil, nil
	}
	switch protocol := protocolOf(); protocol {
	case "http/protobuf":
		return otlptracehttp.New(ctx)
	case "grpc":
		return otlptracegrpc.New(ctx)
	default:
		return nil, fmt.Errorf("the OTLP protocol %q is none of http/protobuf and grpc", protocol)
	}
}

// Start sets the process's tracer provider, for the service named service unless OTEL_SERVICE_NAME
// names another, and the W3C trace-context propagator. Spans go to NewExporter's exporter, and where it
// answers none they are made and kept nowhere, so a trace id is still minted and carried on. The
// answered func flushes what is held and stops the provider.
func Start(ctx context.Context, service string) (func(context.Context) error, error) {
	exporter, err := NewExporter(ctx)
	if err != nil {
		return nil, err
	}
	res, err := resource.New(ctx,
		resource.WithTelemetrySDK(),
		resource.WithAttributes(semconv.ServiceName(service)),
		// Last, so OTEL_SERVICE_NAME and OTEL_RESOURCE_ATTRIBUTES win.
		resource.WithFromEnv(),
	)
	if err != nil && !errors.Is(err, resource.ErrPartialResource) {
		return nil, fmt.Errorf("read the trace resource: %w", err)
	}
	options := []sdktrace.TracerProviderOption{sdktrace.WithResource(res)}
	if exporter != nil {
		options = append(options, sdktrace.WithBatcher(exporter))
	}
	provider := sdktrace.NewTracerProvider(options...)
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	return provider.Shutdown, nil
}

// exporting reports whether the environment names an endpoint to export spans to.
func exporting() bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("OTEL_SDK_DISABLED")), "true") {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("OTEL_TRACES_EXPORTER")), "none") {
		return false
	}
	return os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") != "" || os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != ""
}

// protocolOf answers the OTLP protocol the environment names for traces.
func protocolOf() string {
	for _, name := range []string{"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "OTEL_EXPORTER_OTLP_PROTOCOL"} {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return value
		}
	}
	return "http/protobuf"
}
