package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSessionVariables_TakesTheSessionsAddressesAndNothingElse(t *testing.T) {
	environment := map[string]string{
		"DBUS_SESSION_BUS_ADDRESS": "unix:path=/run/user/1000/bus",
		"SSH_AUTH_SOCK":            "/run/user/1000/ssh",
		"DISPLAY":                  "",
		"ANTHROPIC_API_KEY":        "a-key",
		"HOME":                     "/home/a",
	}

	got := sessionVariables(func(name string) (string, bool) {
		value, ok := environment[name]
		return value, ok
	})

	assert.Equal(t, map[string]string{
		"DBUS_SESSION_BUS_ADDRESS": "unix:path=/run/user/1000/bus",
		"SSH_AUTH_SOCK":            "/run/user/1000/ssh",
	}, got)
}
