package hostworkspace

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/bot/internal/hostnet"
)

const (
	testRoots = "-----BEGIN CERTIFICATE-----\nhost\n-----END CERTIFICATE-----"
	testCA    = "-----BEGIN CERTIFICATE-----\ngateway\n-----END CERTIFICATE-----\n"
)

func TestGatewayTrust_HoldsTheHostsRootsAndTheBotsCAOnceWritten(t *testing.T) {
	gateway, folder := gatewayDir(t), t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(gateway), 0o700))
	trust, err := newGatewayTrust(folder, gateway, "bot-a", []byte(testRoots))
	require.NoError(t, err)
	require.NotNil(t, trust)
	file := filepath.Join(folder, trustBundleName)
	got, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, testRoots, string(got), "no CA is written for the Bot yet")

	require.NoError(t, egresssocket.WriteCA(gateway, "bot-a", testCA))
	require.NoError(t, trust.refresh(gateway, "bot-a"))
	got, err = os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, testRoots+"\n"+testCA, string(got))
	info, err := os.Stat(file)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())
}

func TestGatewayTrust_IsNoneWhereTheHostKeepsNoRoots(t *testing.T) {
	trust, err := newGatewayTrust(t.TempDir(), gatewayDir(t), "bot-a", nil)
	require.NoError(t, err)
	assert.Nil(t, trust)
	assert.Nil(t, hostRoots([]string{filepath.Join(t.TempDir(), "none.pem")}))
}

func TestHostRoots_ReadsTheFirstFileThatExists(t *testing.T) {
	dir := t.TempDir()
	second := filepath.Join(dir, "second.pem")
	require.NoError(t, os.WriteFile(second, []byte(testRoots), 0o600))
	assert.Equal(t, testRoots, string(hostRoots([]string{filepath.Join(dir, "first.pem"), second})))
}

func TestEgressProxy_GivesTheWorkspaceTheBotsCABeforeTheGatewayOpensTLS(t *testing.T) {
	dir, folder := gatewayDir(t), t.TempDir()
	connects := fakeGateway(t, dir, "bot-a", "")
	require.NoError(t, egresssocket.WriteHosts(dir, "bot-a", []string{"api.example.com"}))
	trust, err := newGatewayTrust(folder, dir, "bot-a", []byte(testRoots))
	require.NoError(t, err)
	rules := newEgressRules(nil, false)
	rules.gateway = &gatewayRoute{dir: dir, bot: "bot-a", trust: trust}
	e := &egressProxy{rules: rules, log: slog.New(slog.DiscardHandler)}

	require.NoError(t, egresssocket.WriteCA(dir, "bot-a", testCA))
	conn, err := e.dial(context.Background(), "tcp", "api.example.com:443")
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	assert.Equal(t, "CONNECT api.example.com:443", <-connects)
	got, err := os.ReadFile(filepath.Join(folder, trustBundleName))
	require.NoError(t, err)
	assert.Equal(t, testRoots+"\n"+testCA, string(got))
}

// A program that reads its roots once, as it starts, is the first to need the CA.
func TestEgressProxy_GivesTheWorkspaceTheBotsCAThoughNothingReachedTheGateway(t *testing.T) {
	dir, folder := gatewayDir(t), t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	trust, err := newGatewayTrust(folder, dir, "bot-a", []byte(testRoots))
	require.NoError(t, err)
	rules := newEgressRules(nil, false)
	rules.gateway = &gatewayRoute{dir: dir, bot: "bot-a", trust: trust}
	e, err := startEgress(filepath.Join(gatewayDir(t), "s"), rules, slog.New(slog.DiscardHandler), hostnet.Net{})
	require.NoError(t, err)
	t.Cleanup(e.close)

	require.NoError(t, egresssocket.WriteCA(dir, "bot-a", testCA))
	assert.Eventually(t, func() bool {
		got, err := os.ReadFile(filepath.Join(folder, trustBundleName))
		return err == nil && string(got) == testRoots+"\n"+testCA
	}, 10*trustEvery, trustEvery/20)
}

func TestSandbox_NamesTheTrustedRootsWhereItReachesTheGateway(t *testing.T) {
	s := sandboxSpec{home: homePath, egressDir: "/host/egress", trust: true}
	env := s.environment()
	for _, name := range trustVariables {
		assert.Equal(t, egressMount+"/"+trustBundleName, env[name], name)
	}
	s.trust = false
	env = s.environment()
	for _, name := range trustVariables {
		assert.NotContains(t, env, name)
	}
}
