package connector_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector"
	"github.com/garamsh/garam/lib/errorx"
)

func defaultEnv(overrides map[string]string) func(string) string {
	env := map[string]string{
		connector.EnvServerURL:       "https://machine.garam.example:8443",
		connector.EnvStateDir:        "/var/lib/garam-default-connector",
		connector.EnvOperator:        "grn:garam/iam/operator/default",
		connector.EnvOperatorKeyFile: "/etc/garam/operator.pem",
		connector.EnvLimitsFile:      "/etc/garam/limits.json",
		connector.EnvManagerRelease:  "garam-system/garam",
	}
	for k, v := range overrides {
		env[k] = v
	}
	return func(k string) string { return env[k] }
}

func TestLoadDefault_TakesTheOperatorsTokenEndpointFromTheServer(t *testing.T) {
	cfg, err := connector.LoadDefault(defaultEnv(nil))

	require.NoError(t, err)
	assert.Equal(t, connector.DefaultConfig{
		ServerURL:        "https://machine.garam.example:8443",
		StateDir:         "/var/lib/garam-default-connector",
		Operator:         "grn:garam/iam/operator/default",
		OperatorKeyFile:  "/etc/garam/operator.pem",
		OperatorTokenURL: "https://machine.garam.example:8443/oauth/token",
		LimitsFile:       "/etc/garam/limits.json",
		ManagerRelease:   "garam-system/garam",
	}, cfg)
}

// No root is shipped with the connector, so it trusts the system's
// roots unless the deployment names its own, for the default endpoint
// too.
func TestLoadDefault_TakesTheRootFileAsGiven(t *testing.T) {
	cfg, err := connector.LoadDefault(defaultEnv(map[string]string{
		connector.EnvServerURL: "https://machine.garam.sh:8443"}))
	require.NoError(t, err)
	assert.Empty(t, cfg.CAFile)

	cfg, err = connector.LoadDefault(defaultEnv(map[string]string{
		connector.EnvCAFile: "/etc/garam/root.crt"}))
	require.NoError(t, err)
	assert.Equal(t, "/etc/garam/root.crt", cfg.CAFile)
}

func TestLoadDefault_TheTokenEndpointOverrideWins(t *testing.T) {
	cfg, err := connector.LoadDefault(defaultEnv(map[string]string{
		connector.EnvOperatorTokenURL: "https://issuer.example/oauth/token"}))

	require.NoError(t, err)
	assert.Equal(t, "https://issuer.example/oauth/token", cfg.OperatorTokenURL)
}

func TestLoadDefault_Refuses(t *testing.T) {
	cases := map[string]map[string]string{
		"no operator":                     {connector.EnvOperator: ""},
		"no key file":                     {connector.EnvOperatorKeyFile: ""},
		"a relative key file":             {connector.EnvOperatorKeyFile: "operator.pem"},
		"a plain http token url":          {connector.EnvOperatorTokenURL: "http://issuer.example/t"},
		"a relative limits file":          {connector.EnvLimitsFile: "limits.json"},
		"a relative state dir":            {connector.EnvStateDir: "state"},
		"a server url with a slash":       {connector.EnvServerURL: "https://machine.garam.example/"},
		"no server url":                   {connector.EnvServerURL: ""},
		"a plain http server url":         {connector.EnvServerURL: "http://machine.garam.example"},
		"credentials in the server url":   {connector.EnvServerURL: "https://u:p@machine.garam.example"},
		"no state dir":                    {connector.EnvStateDir: ""},
		"no manager release":              {connector.EnvManagerRelease: ""},
		"a release with no name":          {connector.EnvManagerRelease: "garam-system"},
		"a release namespace not a label": {connector.EnvManagerRelease: "Garam_System/garam"},
	}
	for name, overrides := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := connector.LoadDefault(defaultEnv(overrides))

			assert.True(t, errorx.IsKind(err, errorx.KindInvalidArgument), "%v", err)
		})
	}
}
