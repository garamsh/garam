package declaration_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/enginechange"
)

const (
	writingRequest = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	writingTrace   = "4bf92f3577b34da6a3ce929d0e0e4736"
	writingSpan    = "00f067aa0ba902b7"
)

// collected sets the process's tracer provider to one that keeps its spans in memory, and answers them.
func collected(t *testing.T) *tracetest.InMemoryExporter {
	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	previous := otel.GetTracerProvider()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
		_ = provider.Shutdown(t.Context())
	})
	return exporter
}

func TestTraceparent_ParentsTheApplySpanAndIsTheAppliedBotsAnnotation(t *testing.T) {
	spans := collected(t)
	h := newHarness(t)
	h.declareTraced(botMira, writingRequest, bot(watched, "mira"))
	service := h.run(h.config())

	h.settled(service, hasOutcome(botMira, declaration.Applied))

	made, ok := h.objects.get(miraRef)
	require.True(t, ok)
	assert.Equal(t, writingRequest, made.GetAnnotations()[declaration.AnnotationTraceparent],
		"the operator's reconcile continues the declaring request's trace from the Bot")
	var applied []tracetest.SpanStub
	for _, span := range spans.GetSpans() {
		if span.Name == "declaration create" {
			applied = append(applied, span)
		}
	}
	require.Len(t, applied, 1)
	assert.Equal(t, writingTrace, applied[0].SpanContext.TraceID().String(), "the apply is in the declaring request's trace")
	assert.Equal(t, writingSpan, applied[0].Parent.SpanID().String(), "and a child of its span")
	for _, attribute := range applied[0].Attributes {
		assert.Contains(t, []string{"garam.declaration.id", "garam.declaration.generation"}, string(attribute.Key),
			"a span names the declaration and its generation, never its object")
	}
}

func TestTraceparent_AnObjectOfADeclarationWithNoneCarriesNoAnnotation(t *testing.T) {
	collected(t)
	h := newHarness(t)
	forged := bot(watched, "mira")
	forged["metadata"].(map[string]any)["annotations"] = map[string]any{declaration.AnnotationTraceparent: writingRequest}
	h.declare(botMira, forged)
	service := h.run(h.config())

	h.settled(service, hasOutcome(botMira, declaration.Applied))

	made, ok := h.objects.get(miraRef)
	require.True(t, ok)
	assert.NotContains(t, made.GetAnnotations(), declaration.AnnotationTraceparent,
		"the annotation is the connector's: a declaration cannot name the trace the operator continues")
}

func TestApply_TakesNoMarkToChangeAnEngineAtOnceFromADeclaration(t *testing.T) {
	h := newHarness(t)
	forged := bot(watched, "mira")
	forged["metadata"].(map[string]any)["annotations"] = map[string]any{enginechange.AnnotationNow: "1", "team": "a"}
	h.declare(botMira, forged)
	service := h.run(h.config())

	h.settled(service, hasOutcome(botMira, declaration.Applied))

	made, ok := h.objects.get(miraRef)
	require.True(t, ok)
	assert.NotContains(t, made.GetAnnotations(), enginechange.AnnotationNow, "the mark is the cluster's administrator's")
	assert.Equal(t, "a", made.GetAnnotations()["team"], "control: its other annotations are applied")
}
