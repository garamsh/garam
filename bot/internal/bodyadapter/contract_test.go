package bodyadapter_test

import (
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	bodyv1 "github.com/garamsh/adam/sdk/go/contract/adam/body/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bodyadapter"
)

// A core of another release of Adam serves no service of this name, as a server with none does.
func TestAdapter_SaysWhatACoreOfAnotherReleaseDoesNotServe(t *testing.T) {
	listener, err := net.Listen("unix", filepath.Join(t.TempDir(), "core"))
	require.NoError(t, err)
	server := grpc.NewServer()
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	connect := func(string) (bodyv1.BodyServiceClient, func() error, error) {
		conn, err := grpc.NewClient("unix://"+listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return nil, nil, err
		}

		return bodyv1.NewBodyServiceClient(conn), conn.Close, nil
	}
	var hung atomic.Bool
	adapter, err := bodyadapter.New(bodyadapter.Config{
		Folder: t.TempDir(), Connect: connect, Spec: &bodyv1.Spec{},
		Hung:        func() { hung.Store(true) },
		StatusEvery: 10 * time.Millisecond, HungAfter: 100 * time.Millisecond, StartWithin: 100 * time.Millisecond,
	})
	require.NoError(t, err)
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
