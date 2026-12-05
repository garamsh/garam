package connector_test

import (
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
