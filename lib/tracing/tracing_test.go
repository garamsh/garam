package tracing_test

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/garamsh/garam/lib/tracing"
)

// collector is a test OTLP/HTTP collector: it keeps the spans each export carries, by their service.
type collector struct {
	server *httptest.Server
	mu     sync.Mutex
	spans  map[string][]string
	calls  int
}

func startCollector(t *testing.T) *collector {
	t.Helper()
	c := &collector{spans: map[string][]string{}}
	c.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		var request collectortrace.ExportTraceServiceRequest
		if err != nil || r.URL.Path != "/v1/traces" || proto.Unmarshal(body, &request) != nil {
			http.Error(w, "not an OTLP trace export", http.StatusBadRequest)
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		c.calls++
		for _, resourceSpans := range request.ResourceSpans {
			service := ""
			for _, attr := range resourceSpans.Resource.Attributes {
				if attr.Key == "service.name" {
					service = attr.Value.GetStringValue()
				}
			}
			for _, scope := range resourceSpans.ScopeSpans {
				for _, span := range scope.Spans {
					c.spans[service] = append(c.spans[service], span.Name)
				}
			}
		}
		w.Header().Set("Content-Type", "application/x-protobuf")
		_, _ = w.Write(nil)
	}))
	t.Cleanup(c.server.Close)
	return c
}

func (c *collector) seen() (map[string][]string, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.spans, c.calls
}

// clearEnvironment unsets every variable that could name an endpoint, for the test.
func clearEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_PROTOCOL",
		"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "OTEL_TRACES_EXPORTER", "OTEL_SDK_DISABLED", "OTEL_SERVICE_NAME",
		"OTEL_RESOURCE_ATTRIBUTES",
	} {
		t.Setenv(name, "")
	}
}

// spanOnce starts the process's tracing for service, ends one span and stops it again.
func spanOnce(t *testing.T, service string) {
	t.Helper()
	stop, err := tracing.Start(t.Context(), service)
	require.NoError(t, err)
	_, span := otel.Tracer("test").Start(t.Context(), "work")
	span.End()
	require.NoError(t, stop(t.Context()))
}

func TestStart_ExportsToTheEndpointTheEnvironmentNames(t *testing.T) {
	clearEnvironment(t)
	c := startCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", c.server.URL)

	spanOnce(t, "garam-connector")

	spans, _ := c.seen()
	assert.Equal(t, map[string][]string{"garam-connector": {"work"}}, spans)
}

func TestStart_NamesTheServiceTheEnvironmentNames(t *testing.T) {
	clearEnvironment(t)
	c := startCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", c.server.URL+"/v1/traces")
	t.Setenv("OTEL_SERVICE_NAME", "garam-connector-canary")

	spanOnce(t, "garam-connector")

	spans, _ := c.seen()
	assert.Equal(t, map[string][]string{"garam-connector-canary": {"work"}}, spans)
}

func TestStart_ExportsNothingWhereTheEnvironmentTurnsTracesOff(t *testing.T) {
	for name, value := range map[string]string{"OTEL_TRACES_EXPORTER": "none", "OTEL_SDK_DISABLED": "true"} {
		t.Run(name, func(t *testing.T) {
			clearEnvironment(t)
			c := startCollector(t)
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", c.server.URL)
			t.Setenv(name, value)

			spanOnce(t, "garam-connector")

			_, calls := c.seen()
			assert.Zero(t, calls, "an export reached the collector")
		})
	}
}

// The OTLP/HTTP exporter's default endpoint, which it dials where it is built with no endpoint named.
const defaultEndpoint = "127.0.0.1:4318"

func TestStart_OpensNoConnectionWhereTheEnvironmentNamesNoEndpoint(t *testing.T) {
	clearEnvironment(t)
	listener, err := net.Listen("tcp", defaultEndpoint)
	require.NoError(t, err, "the test listens where an exporter built with no endpoint would dial")
	accepted := make(chan struct{}, 1)
	go func() {
		if conn, err := listener.Accept(); err == nil {
			_ = conn.Close()
			accepted <- struct{}{}
		}
	}()
	t.Cleanup(func() { _ = listener.Close() })

	exporter, err := tracing.NewExporter(t.Context())
	require.NoError(t, err)
	assert.Nil(t, exporter)
	spanOnce(t, "garam-connector")

	select {
	case <-accepted:
		t.Fatal("a connection was opened with no endpoint named")
	case <-time.After(200 * time.Millisecond):
	}
}

func TestNewExporter_RefusesAProtocolItDoesNotSpeak(t *testing.T) {
	clearEnvironment(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "http/json")

	_, err := tracing.NewExporter(t.Context())
	assert.ErrorContains(t, err, "http/json")
}
