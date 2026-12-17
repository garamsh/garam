package egresssocket_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
)

func TestID_IsADNSLabelOfOneLengthForEveryBot(t *testing.T) {
	for _, bot := range []string{"a", "Bot With Spaces", "아주 긴 이름의 봇 이름입니다"} {
		id := egresssocket.ID(bot)
		assert.Len(t, id, 25)
		assert.Regexp(t, `^[a-z][a-z0-9]+$`, id)
	}
	assert.NotEqual(t, egresssocket.ID("a"), egresssocket.ID("b"))
}

func TestPaths_AreInTheSockFolderAndShortEnoughForASocket(t *testing.T) {
	dir := "/home/someone-with-a-long-name/.local/state/garam/egress"
	for _, p := range []string{egresssocket.Proxy(dir, "bot"), egresssocket.LLM(dir, "bot"), egresssocket.Control(dir)} {
		assert.Equal(t, egresssocket.Sockets(dir), filepath.Dir(p))
		assert.LessOrEqual(t, len(p), 103)
	}
}

func TestHosts_AreWrittenReadAndRemoved(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	hosts, err := egresssocket.ReadHosts(dir, "bot")
	require.NoError(t, err)
	assert.Empty(t, hosts)

	require.NoError(t, egresssocket.WriteHosts(dir, "bot", []string{"api.github.com", "*.example.com:8443"}))
	hosts, err = egresssocket.ReadHosts(dir, "bot")
	require.NoError(t, err)
	assert.Equal(t, []string{"api.github.com", "*.example.com:8443"}, hosts)

	require.NoError(t, egresssocket.RemoveHosts(dir, "bot"))
	require.NoError(t, egresssocket.RemoveHosts(dir, "bot"))
	hosts, err = egresssocket.ReadHosts(dir, "bot")
	require.NoError(t, err)
	assert.Empty(t, hosts)
}
