package app_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	mvmdsqlite "github.com/garamsh/garam/garam-desktop/internal/mvmd/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// linker is the daemon's side of the link: what it says of mvmd, and
// every link it was handed.
type linker struct {
	status place.KindStatus
	handed []v1alpha1.MvmdLink
}

func (l *linker) LinkMvmd(_ context.Context, link v1alpha1.MvmdLink) error {
	l.handed = append(l.handed, link)
	l.status.Ready = true
	return nil
}

func (l *linker) KindStatuses(context.Context) ([]place.KindStatus, error) {
	return []place.KindStatus{l.status}, nil
}

// boundSecrets is the hub's secrets as far as the link reads them.
type boundSecrets struct {
	secret.Service
	bindings map[string][]secret.Binding
	syncs    int
}

func (b *boundSecrets) SyncGateway(context.Context) error { b.syncs++; return nil }

func (b *boundSecrets) Bindings(context.Context) (map[string][]secret.Binding, error) {
	return b.bindings, nil
}

// readyHost is a PC set up for garam whose caller certificate is not
// due for renewal, with its files.
func readyHost(t *testing.T) *mvmd.Service {
	t.Helper()
	dir := t.TempDir()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	notAfter := time.Now().Add(80 * 24 * time.Hour)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "garam"}, NotAfter: notAfter}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	host := mvmd.Host{
		State: mvmd.StateReady, MachineAPI: "https://127.0.0.1:7600", NotAfter: notAfter, Proxy: "127.0.0.1:7643",
		Certificate: filepath.Join(dir, "tls.crt"), Key: filepath.Join(dir, "tls.key"),
		CA: filepath.Join(dir, "ca.crt"), ProxyCA: filepath.Join(dir, "proxy-ca.crt"),
	}
	for path, block := range map[string]*pem.Block{
		host.Certificate: {Type: "CERTIFICATE", Bytes: der}, host.Key: {Type: "PRIVATE KEY", Bytes: keyDER},
		host.CA: {Type: "CERTIFICATE", Bytes: der}, host.ProxyCA: {Type: "CERTIFICATE", Bytes: der},
	} {
		require.NoError(t, os.WriteFile(path, pem.EncodeToMemory(block), 0o600))
	}
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repository := mvmdsqlite.New(db)
	require.NoError(t, repository.Put(t.Context(), host))
	return mvmd.NewService(repository, nil, "/nonexistent/mvmctl", "alice", time.Now)
}

// The hub hands the link where the daemon holds none, again where a
// bot's bindings change or the daemon restarted, and not while the
// daemon holds the one it would hand (bot ADR 0086, LINK-2).
func TestMvmdLink_HandsTheLinkWhereTheDaemonLacksIt(t *testing.T) {
	daemon := &linker{status: place.KindStatus{Kind: place.KindMvmd, Message: "waiting for the desktop app"}}
	secrets := &boundSecrets{bindings: map[string][]secret.Binding{}}
	link := app.NewMvmdLink(readyHost(t), secrets, daemon, slog.New(slog.NewTextHandler(io.Discard, nil)))

	require.NoError(t, link.Step(t.Context()))
	require.Len(t, daemon.handed, 1, "at the start")
	assert.Equal(t, "127.0.0.1:7643", daemon.handed[0].Proxy)
	assert.Contains(t, daemon.handed[0].Key, "PRIVATE KEY")
	assert.Equal(t, 1, secrets.syncs, "the gateway is brought in step before the bindings are read")

	require.NoError(t, link.Step(t.Context()))
	assert.Len(t, daemon.handed, 1, "not again while the daemon holds it")

	secrets.bindings = map[string][]secret.Binding{"ann": {{Secret: "github", Gateway: "gabc", Placeholder: "garam-secret-1", Sites: []string{"api.github.com"}}}}
	require.NoError(t, link.Step(t.Context()))
	require.Len(t, daemon.handed, 2, "a bot's bindings changed")
	assert.Equal(t, []v1alpha1.SecretBinding{{Placeholder: "garam-secret-1", Secret: "gabc", Hosts: []string{"api.github.com:443"}}},
		daemon.handed[1].Bindings["ann"])

	daemon.status.Ready = false
	require.NoError(t, link.Step(t.Context()))
	assert.Len(t, daemon.handed, 3, "the daemon restarted and holds none")
}

func TestMvmdLink_HandsNothingToADaemonThatLinksNoMvmd(t *testing.T) {
	daemon := &linker{status: place.KindStatus{Kind: place.KindMvmd, Message: place.NotLinkedMessage}}
	secrets := &boundSecrets{}
	link := app.NewMvmdLink(readyHost(t), secrets, daemon, slog.New(slog.NewTextHandler(io.Discard, nil)))

	require.NoError(t, link.Step(t.Context()))
	assert.Empty(t, daemon.handed)
	assert.Zero(t, secrets.syncs)
}
