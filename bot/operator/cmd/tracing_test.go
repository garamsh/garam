package main

import (
	"net"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"

	"github.com/garamsh/garam/bot/pkg/tracing"
)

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

	stop, err := tracing.Start(t.Context(), "garam-bot-operator")
	require.NoError(t, err)
	_, span := otel.Tracer("test").Start(t.Context(), "reconcile Bot")
	span.End()
	require.NoError(t, stop(t.Context()))

	assert.Zero(t, accepted.Load(), "no connection is opened for traces")
}
