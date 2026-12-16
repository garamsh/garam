package main

import (
	"context"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetDeveloperMode_OnWritesTheFileAndRestartsTheDaemon(t *testing.T) {
	file := filepath.Join(t.TempDir(), "developer-mode")
	restarted := 0
	require.NoError(t, setDeveloperMode(context.Background(), true, file, func(context.Context) error {
		restarted++
		_, err := os.Stat(file)
		require.NoError(t, err, "the file is there before the daemon starts again")
		return nil
	}))
	assert.Equal(t, 1, restarted)
}

func TestSetDeveloperMode_OffRemovesTheFileAndNeedsNoneToStartWith(t *testing.T) {
	file := filepath.Join(t.TempDir(), "developer-mode")
	require.NoError(t, os.WriteFile(file, nil, 0o644))
	restarted := 0
	restart := func(context.Context) error { restarted++; return nil }
	require.NoError(t, setDeveloperMode(context.Background(), false, file, restart))
	assert.NoFileExists(t, file)
	require.NoError(t, setDeveloperMode(context.Background(), false, file, restart))
	assert.Equal(t, 2, restarted, "a repeat restarts the daemon too")
}

func TestSetDeveloperMode_AnswersWhyItCouldNotWriteOrRestart(t *testing.T) {
	err := setDeveloperMode(context.Background(), true, filepath.Join(t.TempDir(), "missing", "developer-mode"),
		func(context.Context) error { t.Fatal("no restart after a failed write"); return nil })
	assert.ErrorContains(t, err, "set developer mode")

	file := filepath.Join(t.TempDir(), "developer-mode")
	err = setDeveloperMode(context.Background(), true, file, func(context.Context) error { return errors.New("unit failed") })
	assert.ErrorContains(t, err, "unit failed")
}

func TestUserUnitRestart_RestartsTheUserUnitOfThePersonWhoAsked(t *testing.T) {
	self, err := user.Current()
	require.NoError(t, err)
	env := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	args, err := userUnitRestart(env(map[string]string{"PKEXEC_UID": self.Uid, "SUDO_UID": "0"}))
	require.NoError(t, err)
	assert.Equal(t, []string{"--user", "--machine=" + self.Username + "@", "restart", "garam-bot-daemon.service"}, args,
		"pkexec's caller comes before sudo's")

	args, err = userUnitRestart(env(map[string]string{"SUDO_UID": self.Uid}))
	require.NoError(t, err)
	assert.Contains(t, args, "--machine="+self.Username+"@")

	_, err = userUnitRestart(env(nil))
	assert.ErrorContains(t, err, "systemctl --user restart", "with nobody named, it says what to run instead")
}
