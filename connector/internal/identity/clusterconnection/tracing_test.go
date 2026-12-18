package clusterconnection_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func TestBoundedCallsCarryTheTraceAndTheLongPollDoesNot(t *testing.T) {
	previous := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(previous) })
	provider := sdktrace.NewTracerProvider()
	t.Cleanup(func() { _ = provider.Shutdown(t.Context()) })
	ctx, span := provider.Tracer("test").Start(t.Context(), "request")
	defer span.End()

	seen := map[string]string{}
	client := operatorClient(t, func(w http.ResponseWriter, r *http.Request) {
		seen[r.URL.Path] = r.Header.Get("Traceparent")
		_, _ = w.Write([]byte(`{"instances":[],"cursor":"c","more":false,"changes":[]}`))
	})

	_, err := client.Instances(ctx, "operator-token", "", 50)
	require.NoError(t, err)
	_, err = client.Declarations(ctx, "operator-token", "", time.Second)
	require.NoError(t, err)

	assert.Contains(t, seen["/default-cluster/instances"],
		span.SpanContext().TraceID().String(),
		"a bounded call is not in the trace of its context")
	assert.Empty(t, seen["/cluster-connection/v1alpha1/clusters/self/declarations"],
		"a long poll carries a trace")
}
