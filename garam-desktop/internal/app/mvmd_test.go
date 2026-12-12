package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	mvmdsqlite "github.com/garamsh/garam/garam-desktop/internal/mvmd/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// pkexecAnswering is pkexec answering code with out, counting its runs.
type pkexecAnswering struct {
	code int
	out  string
	runs int
}

func (p *pkexecAnswering) Run(context.Context, string, ...string) ([]byte, int, error) {
	p.runs++
	return []byte(p.out), p.code, nil
}

// secretsSyncing is the owner's secrets counting how often the gateway
// is brought in step, each time answering err.
type secretsSyncing struct {
	secret.Service
	err   error
	syncs int
}

func (s *secretsSyncing) SyncGateway(context.Context) error {
	s.syncs++
	return s.err
}

// hostService is mvmd's Service over a database of its own, with mvmd
// installed and pkexec answering p.
func hostService(t *testing.T, p *pkexecAnswering) *mvmd.Service {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mvmctl := filepath.Join(t.TempDir(), "mvmctl")
	require.NoError(t, os.WriteFile(mvmctl, nil, 0o755))
	return mvmd.NewService(mvmdsqlite.New(db), p, mvmctl, "alice", time.Now)
}

func TestStartMvmd_AsksOnceAndBringsTheGatewayInStepEveryStart(t *testing.T) {
	p := &pkexecAnswering{code: 126}
	host := hostService(t, p)
	secrets := &secretsSyncing{}

	require.NoError(t, app.StartMvmd(t.Context(), host, secrets))
	require.NoError(t, app.StartMvmd(t.Context(), host, secrets))

	assert.Equal(t, 1, p.runs, "a refusal is asked once")
	assert.Equal(t, 2, secrets.syncs)
}

func TestStartMvmd_AnswersTheGatewaysRefusal(t *testing.T) {
	secrets := &secretsSyncing{err: secret.ErrGateway}

	err := app.StartMvmd(t.Context(), hostService(t, &pkexecAnswering{code: 3, out: `{"state":"no-kvm","missing":[]}`}), secrets)

	require.ErrorIs(t, err, secret.ErrGateway)
}

func TestMvmdService_EnableBringsTheGatewayInStepOnlyWhereMvmdIsReady(t *testing.T) {
	p := &pkexecAnswering{code: 127}
	secrets := &secretsSyncing{}
	s := app.NewMvmdService(hostService(t, p), secrets)

	host, err := s.Enable(t.Context())
	require.NoError(t, err)
	assert.Equal(t, mvmd.StateRefused, host.State)
	assert.Zero(t, secrets.syncs)

	p.code, p.out = 0, `{"state":"ready","machineApi":"https://127.0.0.1:7600","certificate":"/c","key":"/k","ca":"/a","notAfter":"2027-03-11T07:00:00Z"}`
	secrets.err = errors.New("mvmd did not answer")
	host, err = s.Enable(t.Context())
	assert.Equal(t, mvmd.StateReady, host.State)
	require.EqualError(t, err, "mvmd did not answer")
	assert.Equal(t, 1, secrets.syncs)
	read, err := s.Host(t.Context())
	require.NoError(t, err)
	assert.Equal(t, mvmd.StateReady, read.State)
}
