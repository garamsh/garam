package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func lookupIn(environment map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := environment[name]
		return value, ok
	}
}

func TestPersonsSession_ReadsTheManagersVariablesAndTheDaemonsOwnWhereItCannot(t *testing.T) {
	own := lookupIn(map[string]string{
		"DBUS_SESSION_BUS_ADDRESS": "unix:path=/run/own",
		"DISPLAY":                  "",
		"ANTHROPIC_API_KEY":        "a-key",
		"HOME":                     "/home/a",
	})
	said, failed := "", errors.New("no bus")
	session := personsSession(func() (string, error) { return said, failed }, own)

	assert.Equal(t, map[string]string{"DBUS_SESSION_BUS_ADDRESS": "unix:path=/run/own"}, session())

	said, failed = "ANTHROPIC_API_KEY=a-key\nSSH_AUTH_SOCK=$'/run/a \\'b\\' \\\\ \\xc3\\xa9'\nWAYLAND_DISPLAY=wayland-0\nDISPLAY=\n", nil

	assert.Equal(t, map[string]string{"SSH_AUTH_SOCK": "/run/a 'b' \\ é", "WAYLAND_DISPLAY": "wayland-0"}, session(),
		"read again at each asking")
}

func TestPersonsOwn_ReadsTheSessionOfThePersonsServiceManager(t *testing.T) {
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "systemctl"), []byte("#!/bin/sh\n[ \"$*\" = '--user show-environment' ] && echo SSH_AUTH_SOCK=/run/the-agent\n"), 0o700))
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SSH_AUTH_SOCK", "/run/the-daemons")

	cfg := personsOwn(aPersonsOwnService(), os.Getuid())

	require.NotNil(t, cfg.sandbox.personSession)
	assert.Equal(t, map[string]string{"SSH_AUTH_SOCK": "/run/the-agent"}, cfg.sandbox.personSession())
	given := hostSandboxConfig(cfg, "pc", false)
	require.NotNil(t, given.PersonSession, "the provider is given it")
	assert.Equal(t, cfg.sandbox.personSession(), given.PersonSession())
	assert.Equal(t, cfg.sandbox.personHome, given.PersonHome)

	shared := aPersonsOwnService()
	shared.socketGroup = 1
	assert.Nil(t, personsOwn(shared, os.Getuid()).sandbox.personSession, "a daemon that shares its socket has no person's session")
}
