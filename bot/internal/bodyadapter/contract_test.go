package bodyadapter_test

import (
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	bodyv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/body/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bodyadapter"
)

// A core of another release of Adam serves no service of this name, as a server with none does.
func TestAdapter_SaysWhatACoreOfAnotherReleaseDoesNotServe(t *testing.T) {
	dir, err := os.MkdirTemp("", "adam-") // A socket's path has no room for t.TempDir's.
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	socket := filepath.Join(dir, "body.sock")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	server := grpc.NewServer()
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("unix://"+socket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	var hung atomic.Bool
	adapter := bodyadapter.New(bodyadapter.Config{
		Body: bodyv1.NewBodyServiceClient(conn), Spec: &bodyv1.Spec{}, StateFile: filepath.Join(dir, "adapter.json"),
		Hung:        func() { hung.Store(true) },
		StatusEvery: 10 * time.Millisecond, HungAfter: 100 * time.Millisecond, StartWithin: 100 * time.Millisecond,
	})
	go adapter.Watch(t.Context())
	session, err := adapter.Start(v1alpha1.SessionSpec{})
	require.NoError(t, err)

	outcome, reason := session.Run(t.Context(), v1alpha1.TaskRequest{ID: "one"}, func(v1alpha1.Event) {})

	assert.Equal(t, v1alpha1.OutcomeFailed, outcome)
	assert.Contains(t, reason, "does not serve Configure of adam.body.v1beta1.BodyService")
	assert.Contains(t, reason, "unknown service")
	assert.Contains(t, reason, "different releases of Adam")
	assert.Never(t, hung.Load, 300*time.Millisecond, 10*time.Millisecond, "a core that answers is not hung")
}
