package main

import (
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

func TestLinkMvmd_LinksAPCsProviderFromItsTwoFlagsTogether(t *testing.T) {
	cfg := daemonConfig{}
	cfg.options.Kind, cfg.options.Logger = v1alpha1.PlacePC, slog.New(slog.NewTextHandler(io.Discard, nil))
	var reported []v1alpha1.Provider
	report := func(p v1alpha1.Provider) { reported = append(reported, p) }

	none, err := linkMvmd(t.Context(), cfg, report)
	require.NoError(t, err)
	assert.Nil(t, none, "no flag links no provider")

	half := cfg
	half.mvmdImages = map[string]string{"claude-code": "registry.example/claude-code@sha256:0000"}
	_, err = linkMvmd(t.Context(), half, report)
	require.Error(t, err, "an image without a root disk")

	whole := half
	whole.mvmdRootDiskBytes = 4 << 30
	cluster := whole
	cluster.options.Kind = v1alpha1.PlaceMvmdHost
	_, err = linkMvmd(t.Context(), cluster, report)
	require.Error(t, err, "only a pc has a single-host mvmd its desktop app links")

	linked, err := linkMvmd(t.Context(), whole, report)
	require.NoError(t, err)
	require.NotNil(t, linked)
	t.Cleanup(func() { _ = linked.Close() })
	require.NotEmpty(t, reported)
	assert.Equal(t, "mvmd", reported[len(reported)-1].Name)
	assert.False(t, reported[len(reported)-1].Ready, "it waits for the desktop app's link")
}
