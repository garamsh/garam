package main

import (
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/garamsh/garam/bot/pkg/tracing"
)

const (
	reportsPath      = "/cluster-connection/v1alpha1/clusters/self/reports"
	declarationsPath = "/cluster-connection/v1alpha1/clusters/self/declarations"
)

func TestGaramClient_TracesBoundedCallsAndNotTheDeclarationsPoll(t *testing.T) {
	spans := tracetest.NewInMemoryExporter()
	previousProvider, previousPropagator := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans))
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		otel.SetTextMapPropagator(previousPropagator)
	})
	var mu sync.Mutex
	sent := map[string]string{}
	garam := serve(t, 0, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		sent[r.URL.Path] = r.Header.Get("traceparent")
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	client, err := garamClient(rootOf(t, garam))
	require.NoError(t, err)
	ctx, parent := provider.Tracer("test").Start(t.Context(), "parent")
	defer parent.End()

	for _, path := range []string{reportsPath, declarationsPath} {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, garam.URL+path, nil)
		require.NoError(t, err)
		response, err := client.Do(request)
		require.NoError(t, err)
		_ = response.Body.Close()
	}

	mu.Lock()
	defer mu.Unlock()
	assert.Contains(t, sent[reportsPath], parent.SpanContext().TraceID().String(), "a bounded call carries the trace on")
	assert.Empty(t, sent[declarationsPath], "the declarations long poll is not traced (ADR-0339 decision 4)")
	require.Len(t, spans.GetSpans(), 1)
	span := spans.GetSpans()[0]
	assert.Equal(t, "garam POST", span.Name, "a span is named by its method alone")
	assert.Equal(t, parent.SpanContext().TraceID(), span.SpanContext.TraceID())
}

func TestTracing_OpensNoConnectionWhereTheEnvironmentNamesNoAddress(t *testing.T) {
	for _, name := range []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_SDK_DISABLED", "OTEL_TRACES_EXPORTER",
	} {
		t.Setenv(name, "")
	}
	// The exporter's own default addresses, where a process that opened a connection by default would go.
	var accepted atomic.Int32
	var listening sync.WaitGroup
	listeners := make([]net.Listener, 0, 2)
	for _, address := range []string{"127.0.0.1:4317", "127.0.0.1:4318"} {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			t.Skipf("%s is taken: %v", address, err)
		}
		listeners = append(listeners, listener)
		listening.Go(func() {
			for {
				connection, err := listener.Accept()
				if err != nil {
					return
				}
				accepted.Add(1)
				_ = connection.Close()
			}
		})
	}
	t.Cleanup(func() {
		for _, listener := range listeners {
			_ = listener.Close()
		}
		listening.Wait()
	})
	garam := serve(t, 0, ok)
	client, err := garamClient(rootOf(t, garam))
	require.NoError(t, err)

	stop, err := tracing.Start(t.Context(), "garam-connector")
	require.NoError(t, err)
	response, err := client.Post(garam.URL+reportsPath, "application/json", nil)
	require.NoError(t, err)
	_ = response.Body.Close()
	require.NoError(t, stop(t.Context()))

	assert.Zero(t, accepted.Load(), "no connection is opened for traces")
}
