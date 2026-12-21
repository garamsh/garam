package account_test

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// ring is a secret.Keyring held in memory, standing for the Secret
// Service the tests do not reach: they run with no D-Bus session.
type ring struct {
	available bool
	mu        sync.Mutex
	values    map[string]secret.Value
}

func newRing(available bool) *ring {
	return &ring{available: available, values: map[string]secret.Value{}}
}

func (r *ring) Available(context.Context) error {
	if !r.available {
		return secret.ErrNoKeyring
	}
	return nil
}

func (r *ring) Get(_ context.Context, ref string) (secret.Value, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	value, ok := r.values[ref]
	if !ok {
		return "", secret.ErrValueGone
	}
	return value, nil
}

func (r *ring) Set(_ context.Context, ref string, value secret.Value) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.values[ref] = value
	return nil
}

func (r *ring) Delete(_ context.Context, ref string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.values, ref)
	return nil
}

// sessionEnvironment is the environment of an app whose config folder
// is its own, and the credentials file path in it.
func sessionEnvironment(t *testing.T, endpoint string) (func(string) string, string) {
	t.Helper()
	config := t.TempDir()
	env := map[string]string{"GARAM_ENDPOINT": endpoint, "XDG_CONFIG_HOME": config}
	path, err := account.SessionPath(config)
	require.NoError(t, err)
	return func(key string) string { return env[key] }, path
}

func fromEnvironment(t *testing.T, getenv func(string) string, keyring secret.Keyring) *account.Client {
	t.Helper()
	client, err := account.FromEnvironment(getenv, func() (string, error) { return t.TempDir(), nil }, keyring)
	require.NoError(t, err)
	return client
}

func TestFromEnvironment_KeepsTheKeyAndTheTokensInTheKeyringAndInNoFile(t *testing.T) {
	server := httptest.NewServer(newFake())
	t.Cleanup(server.Close)
	getenv, path := sessionEnvironment(t, server.URL)
	keyring := newRing(true)
	client := fromEnvironment(t, getenv, keyring)

	signIn(t, client, server)

	require.True(t, client.SignedIn(t.Context()))
	_, err := os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist, "no credentials file holds the session")
	assertNoFiles(t, filepath.Dir(path))
	require.Len(t, keyring.values, 1)
	for _, kept := range keyring.values {
		assert.Contains(t, string(kept), "refreshToken")
		assert.Contains(t, string(kept), "deviceKey")
	}

	again := fromEnvironment(t, getenv, keyring)
	assert.True(t, again.SignedIn(t.Context()), "the next start finds the session in the keyring")
	require.NoError(t, again.SignOut(t.Context()))
	assert.Empty(t, keyring.values, "signing out forgets the key and the tokens")
}

func TestFromEnvironment_KeepsTheSessionInMemoryAloneWhereNoKeyringAnswers(t *testing.T) {
	server := httptest.NewServer(newFake())
	t.Cleanup(server.Close)
	getenv, path := sessionEnvironment(t, server.URL)
	keyring := newRing(false)
	client := fromEnvironment(t, getenv, keyring)

	signIn(t, client, server)

	assert.True(t, client.SignedIn(t.Context()), "the session lives as long as the process")
	_, err := os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist, "no file holds the session")
	assertNoFiles(t, filepath.Dir(path))
	assert.Empty(t, keyring.values)
	again := fromEnvironment(t, getenv, keyring)
	assert.False(t, again.SignedIn(t.Context()), "the next start signs in again")
}

func TestFromEnvironment_DeletesTheCredentialsFileOfAnEarlierReleaseWithoutReadingIt(t *testing.T) {
	server := httptest.NewServer(newFake())
	t.Cleanup(server.Close)
	getenv, path := sessionEnvironment(t, server.URL)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	old := `{"endpoints":{"` + server.URL + `":{"accessToken":"old-access","refreshToken":"old-refresh"}}}`
	require.NoError(t, os.WriteFile(path, []byte(old), 0o600))
	require.NoError(t, os.WriteFile(path+".lock", nil, 0o600))
	keyring := newRing(true)

	client := fromEnvironment(t, getenv, keyring)

	assert.False(t, client.SignedIn(t.Context()), "the earlier session is not carried over")
	assert.Empty(t, keyring.values, "and is not moved into the keyring")
	for _, left := range []string{path, path + ".lock"} {
		_, err := os.Stat(left)
		assert.ErrorIs(t, err, os.ErrNotExist, strings.TrimPrefix(left, filepath.Dir(path)))
	}
}

// assertNoFiles asserts dir holds nothing of the session, a lock or a
// temporary file among them: it was never made, or it is empty.
func assertNoFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		assert.ErrorIs(t, err, os.ErrNotExist)
		return
	}
	assert.Empty(t, entries)
}
