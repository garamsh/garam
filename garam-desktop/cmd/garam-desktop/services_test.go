package main

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

func env(value string) func(string) string {
	return func(name string) string {
		if name == tokenServicesEnv {
			return value
		}
		return ""
	}
}

func TestTokenServices_ReadsTheServicesByName(t *testing.T) {
	got, err := tokenServices(env(`{"garam":{"audience":"codehub","scope":["a","b"],"hosts":["api.garam.example"],"header":{"name":"Authorization","scheme":"DPoP"}}}`))

	require.NoError(t, err)
	assert.Equal(t, map[string]tokenbroker.Service{"garam": {Audience: "codehub", Scope: []string{"a", "b"},
		Hosts: []string{"api.garam.example"}, Header: tokenbroker.Header{Name: "Authorization", Scheme: "DPoP"}}}, got)
	none, err := tokenServices(env(""))
	require.NoError(t, err)
	assert.Empty(t, none, "no setting exchanges nothing")
}

func TestTokenServices_RefusesWhatTheExchangeOrTheGatewayWouldRefuse(t *testing.T) {
	const header = `"header":{"name":"Authorization","scheme":"DPoP"}`
	const rest = `"audience":"x","hosts":["h.example"],` + header
	for name, raw := range map[string]string{
		"not an object":                        `[]`,
		"a field it does not know":             `{"a":{"token":"x"}}`,
		"no audience":                          `{"a":{"scope":["s"],"hosts":["h.example"],` + header + `}}`,
		"no scope":                             `{"a":{"audience":"x","hosts":["h.example"],` + header + `}}`,
		"a scope of space":                     `{"a":{"audience":"x","scope":["s t"],"hosts":["h.example"],` + header + `}}`,
		"no host":                              `{"a":{"audience":"x","scope":["s"],` + header + `}}`,
		"a host it refuses":                    `{"a":{"audience":"x","scope":["s"],"hosts":["not a host"],` + header + `}}`,
		"no header":                            `{"a":{"audience":"x","scope":["s"],"hosts":["h.example"]}}`,
		"an empty scope name":                  `{"a":{"scope":["s",""],` + rest + `}}`,
		"a scope name twice":                   `{"a":{"scope":["s","t","s"],` + rest + `}}`,
		"trailing JSON":                        `{"a":{"scope":["s"],` + rest + `}} {}`,
		"trailing garbage":                     `{"a":{"scope":["s"],` + rest + `}}x`,
		"a service named twice":                `{"a":{"scope":["s"],` + rest + `},"a":{"scope":["t"],` + rest + `}}`,
		"no header scheme":                     `{"a":{"scope":["s"],"audience":"x","hosts":["h.example"],"header":{"name":"Authorization"}}}`,
		"a Bearer header scheme":               `{"a":{"scope":["s"],"audience":"x","hosts":["h.example"],"header":{"name":"Authorization","scheme":"Bearer"}}}`,
		"a field it does not know in a header": `{"a":{"scope":["s"],"audience":"x","hosts":["h.example"],"header":{"name":"A","scheme":"DPoP","x":1}}}`,
	} {
		_, err := tokenServices(env(raw))
		assert.Error(t, err, name)
	}
}

func TestTokenServices_RefusesAScopeOfOver32Names(t *testing.T) {
	scope := make([]string, 33)
	for i := range scope {
		scope[i] = "a" + strconv.Itoa(i)
	}
	raw, err := json.Marshal(map[string]any{"a": map[string]any{"audience": "x", "scope": scope, "hosts": []string{"h.example"},
		"header": map[string]string{"name": "Authorization", "scheme": "DPoP"}}})
	require.NoError(t, err)

	_, err = tokenServices(env(string(raw)))

	assert.Error(t, err)
}
