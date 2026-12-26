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
	for _, p := range []string{egresssocket.Proxy(dir, "bot"), egresssocket.LLM(dir, "bot"), egresssocket.Control(dir), egresssocket.TokenBroker(dir)} {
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

func TestCA_IsWrittenAndRead(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	ca, err := egresssocket.ReadCA(dir, "bot")
	require.NoError(t, err)
	assert.Empty(t, ca)

	require.NoError(t, egresssocket.WriteCA(dir, "bot", "-----BEGIN CERTIFICATE-----\n"))
	ca, err = egresssocket.ReadCA(dir, "bot")
	require.NoError(t, err)
	assert.Equal(t, "-----BEGIN CERTIFICATE-----\n", ca)
	info, err := os.Stat(egresssocket.CAFile(dir, "bot"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestModels_AreWrittenAndRead(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	models, err := egresssocket.ReadModels(dir, "bot")
	require.NoError(t, err)
	assert.Empty(t, models)

	want := []egresssocket.Model{{Provider: "anthropic", Secret: "gabc", Placeholder: "garam-secret-1"}}
	require.NoError(t, egresssocket.WriteModels(dir, "bot", want))
	models, err = egresssocket.ReadModels(dir, "bot")
	require.NoError(t, err)
	assert.Equal(t, want, models)
	assert.Equal(t, egresssocket.Sockets(dir), filepath.Dir(egresssocket.ModelsFile(dir, "bot")))
}

func TestLLMURL_IsTheListenersBaseURLForTheSecret(t *testing.T) {
	assert.Equal(t, "http://egress/llm/gabc/", egresssocket.LLMURL("gabc"))
}

func TestModelsListed_IsWhatWasMarkedLast(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	require.NoError(t, egresssocket.UnmarkModelsListed(dir))
	for _, mark := range []bool{false, true, false} {
		if mark {
			require.NoError(t, egresssocket.MarkModelsListed(dir))
		} else {
			require.NoError(t, egresssocket.UnmarkModelsListed(dir))
		}
		listed, err := egresssocket.ModelsListed(dir)
		require.NoError(t, err)
		require.Equal(t, mark, listed)
	}
}
