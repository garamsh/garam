package mvmd_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// The link carries the caller's files as read and each bot's bindings
// with its sites as gateway hosts (bot ADR 0086).
func TestLink_CarriesTheCallersFilesAndEachBotsBindings(t *testing.T) {
	s := newSetUp(t)
	host := s.host
	host.Proxy, host.ProxyCA = "127.0.0.1:7643", filepath.Join(filepath.Dir(host.CA), "proxy-ca.crt")
	require.NoError(t, os.WriteFile(host.ProxyCA, []byte("proxy authority"), 0o600))

	link, err := mvmd.Link(host, map[string][]secret.Binding{"ann": {{
		Secret: "github", Gateway: "gabc", Placeholder: "garam-secret-1", Sites: []string{"api.github.com", "Uploads.github.com:8443", "api.github.com"},
	}, {
		Secret: "claude", Gateway: "gdef", Sites: []string{"api.anthropic.com"}, Model: secret.ProviderAnthropic,
	}}})
	require.NoError(t, err)

	read := func(path string) string {
		content, err := os.ReadFile(path)
		require.NoError(t, err)
		return string(content)
	}
	assert.Equal(t, host.MachineAPI, link.MachineAPI)
	assert.Equal(t, "127.0.0.1:7643", link.Proxy)
	assert.Equal(t, read(host.CA), link.CA)
	assert.Equal(t, "proxy authority", link.ProxyCA)
	assert.Equal(t, read(host.Certificate), link.Certificate)
	assert.Equal(t, read(host.Key), link.Key)
	assert.Equal(t, map[string][]v1alpha1.SecretBinding{"ann": {{
		Placeholder: "garam-secret-1", Secret: "gabc", Hosts: []string{"api.github.com:443", "uploads.github.com:8443"},
	}, {
		Secret: "gdef", Hosts: []string{"api.anthropic.com:443"}, Model: v1alpha1.ModelAnthropic,
	}}}, link.Bindings, "a model key's binding names its model API and no placeholder, which the daemon draws")
}

func TestLink_NeedsAHostSetUpWithItsProxy(t *testing.T) {
	s := newSetUp(t)
	_, err := mvmd.Link(s.host, nil)
	require.ErrorIs(t, err, mvmd.ErrNoProxy, "a PC set up before setup answered its proxy")
	_, err = mvmd.Link(mvmd.Host{State: mvmd.StateRefused}, nil)
	require.ErrorIs(t, err, mvmd.ErrNotReady)
}
