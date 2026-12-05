package connector_test

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector"
	"github.com/garamsh/garam/lib/errorx"
)

func TestLoadHost_Defaults(t *testing.T) {
	env := map[string]string{
		connector.EnvServerURL: "https://machine.garam.example:8443",
		"STATE_DIRECTORY":      "/var/lib/garam-connector",
	}

	cfg, err := connector.LoadHost(func(k string) string { return env[k] })

	require.NoError(t, err)
	assert.Equal(t, connector.HostConfig{
		ServerURL:    "https://machine.garam.example:8443",
		StateDir:     "/var/lib/garam-connector",
		DaemonSocket: "/run/garam-bot-daemon/api.sock",
		Listen:       netip.MustParseAddrPort("127.0.0.1:8445"),
	}, cfg)
}

func TestLoadHost_Refuses(t *testing.T) {
	tests := []struct {
		name, server, state string
	}{
		{"no server", "", "/s"},
		{"plain http", "http://garam.example", "/s"},
		{"trailing slash", "https://garam.example/", "/s"},
		{"credentials in the URL", "https://u:p@garam.example", "/s"},
		{"no state directory", "https://garam.example", ""},
		{"relative state directory", "https://garam.example", "s"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := map[string]string{
				connector.EnvServerURL: tt.server,
				connector.EnvStateDir:  tt.state,
			}

			_, err := connector.LoadHost(func(k string) string { return env[k] })

			assert.True(t, errorx.IsKind(err, errorx.KindInvalidArgument))
		})
	}
}

// Bot tokens are served on loopback alone, at a port the daemon can be
// told.
func TestLoadHost_RefusesListen(t *testing.T) {
	for _, listen := range []string{
		"0.0.0.0:8445", "192.0.2.1:8445", "localhost:8445", "127.0.0.1:0"} {
		env := map[string]string{
			connector.EnvServerURL: "https://garam.example",
			connector.EnvStateDir:  "/s",
			connector.EnvListen:    listen,
		}

		_, err := connector.LoadHost(func(k string) string { return env[k] })

		assert.True(t, errorx.IsKind(err, errorx.KindInvalidArgument), listen)
	}
}
