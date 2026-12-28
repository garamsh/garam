package account_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/folders"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/session"
)

var errBroken = errors.New("the keyring went away")

// ring is a secret.Keyring held in memory, standing for the Secret
// Service the tests do not reach: they run with no D-Bus session.
type ring struct {
	available bool
	// failing makes Get, Set and Delete fail, as a keyring that went
	// away does.
	failing bool
	// failingSet makes Set alone fail.
	failingSet bool
	mu         sync.Mutex
	values     map[string]secret.Value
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
	if r.failing {
		return "", errBroken
	}
	value, ok := r.values[ref]
	if !ok {
		return "", secret.ErrValueGone
	}
	return value, nil
}

func (r *ring) Set(_ context.Context, ref string, value secret.Value) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failing || r.failingSet {
		return errBroken
	}
	r.values[ref] = value
	return nil
}

func (r *ring) Delete(_ context.Context, ref string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failing {
		return errBroken
	}
	delete(r.values, ref)
	return nil
}

// sessionEnvironment is the environment of an app whose folders are its
// own on each system, by the variables that system reads (package
// folders), and the credentials file path in it.
func sessionEnvironment(t *testing.T, endpoint string) (func(string) string, string) {
	t.Helper()
	env := map[string]string{"GARAM_ENDPOINT": endpoint}
	for _, name := range []string{"HOME", "LocalAppData", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR"} {
		env[name] = t.TempDir()
	}
	getenv := func(key string) string { return env[key] }
	path, err := folders.Credentials(folders.Env{Getenv: getenv, Home: homeOf(getenv)})
	require.NoError(t, err)
	return getenv, path
}

// homeOf is the home folder the environment names.
func homeOf(getenv func(string) string) func() (string, error) {
	return func() (string, error) { return getenv("HOME"), nil }
}

func fromEnvironment(t *testing.T, getenv func(string) string, keyring secret.Keyring) *account.Client {
	t.Helper()
	client, err := account.FromEnvironment(getenv, homeOf(getenv), keyring)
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
	_, err = again.SignOut(t.Context())
	require.NoError(t, err)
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

func TestFromEnvironment_DoesNotFollowASymlinkWhereItDeletesTheOldFile(t *testing.T) {
	server := httptest.NewServer(newFake())
	t.Cleanup(server.Close)
	getenv, path := sessionEnvironment(t, server.URL)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	target := filepath.Join(t.TempDir(), "precious")
	require.NoError(t, os.WriteFile(target, []byte("keep me"), 0o600))
	require.NoError(t, os.Symlink(target, path))

	fromEnvironment(t, getenv, newRing(true))

	_, err := os.Lstat(path)
	assert.ErrorIs(t, err, os.ErrNotExist, "the link is gone")
	kept, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "keep me", string(kept), "what it pointed at is untouched")
}

func TestFromEnvironment_StartsWhereTheOldFileCannotBeRemoved(t *testing.T) {
	server := httptest.NewServer(newFake())
	t.Cleanup(server.Close)
	getenv, path := sessionEnvironment(t, server.URL)
	// A folder that holds something is removed by no system's remove.
	require.NoError(t, os.MkdirAll(filepath.Join(path, "kept"), 0o700))

	client := fromEnvironment(t, getenv, newRing(true))

	assert.DirExists(t, path, "what stays is logged, and never read")
	assert.False(t, client.SignedIn(t.Context()))
}

func TestRefresh_KeepsTheRotatedTokenInMemoryWhenTheKeyringRefusesItAndTheSessionGoesOn(t *testing.T) {
	f := newFake()
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	keyring := newRing(true)
	s := session.New(account.App, server.URL, filepath.Join(t.TempDir(), "credentials"), server.Client())
	s.Store.Vault = account.NewVault(t.Context(), keyring)
	client := account.New(s)
	signIn(t, client, server)
	issuer := f.signer.get()
	keyring.mu.Lock()
	keyring.failingSet = true
	keyring.mu.Unlock()
	later := time.Now().Add(2 * time.Hour)
	s.Now = func() time.Time { return later }
	issuer.Now = s.Now

	first, err := s.Bearer(t.Context())
	require.NoError(t, err, "the refresh was spent at the issuer and the keyring refused the new token")
	assert.Equal(t, 1, issuer.Refreshes)

	again, err := s.Bearer(t.Context())
	require.NoError(t, err, "the next call reads the rotated token from memory, signed in")
	assert.Equal(t, first, again)
	assert.Equal(t, 1, issuer.Refreshes, "no second spend of a token")

	keyring.mu.Lock()
	keyring.failingSet = false
	keyring.mu.Unlock()
	_, err = s.Bearer(t.Context())
	require.NoError(t, err)
	kept, err := keyring.Get(t.Context(), "desktop-session/credentials")
	require.NoError(t, err)
	assert.Contains(t, string(kept), first, "the keyring takes it back when it answers")
}

func TestNewVault_FallsBackToMemoryWhenTheKeyringDisappearsMidSession(t *testing.T) {
	keyring := newRing(true)
	vault := account.NewVault(t.Context(), keyring)
	require.NoError(t, vault.Set("credentials", []byte("v1")))

	keyring.mu.Lock()
	keyring.failing = true
	keyring.mu.Unlock()
	require.NoError(t, vault.Set("credentials", []byte("v2-rotated")), "a keyring that refuses does not fail the save")
	got, err := vault.Get("credentials")
	require.NoError(t, err)
	assert.Equal(t, "v2-rotated", string(got), "the rotated value is read back from memory")

	keyring.mu.Lock()
	keyring.failing = false
	keyring.mu.Unlock()
	got, err = vault.Get("credentials")
	require.NoError(t, err)
	assert.Equal(t, "v2-rotated", string(got))
	kept, err := keyring.Get(t.Context(), "desktop-session/credentials")
	require.NoError(t, err)
	assert.Equal(t, "v2-rotated", string(kept), "a later call saves it to the keyring again")

	require.NoError(t, vault.Delete("credentials"))
	_, err = vault.Get("credentials")
	assert.ErrorIs(t, err, session.ErrNoValue)
}

func TestNewVault_ReadsNothingFromAKeyringThatCannotBeRead(t *testing.T) {
	keyring := newRing(true)
	vault := account.NewVault(t.Context(), keyring)
	require.NoError(t, vault.Set("credentials", []byte("v1")))
	keyring.mu.Lock()
	keyring.failing = true
	keyring.mu.Unlock()

	_, err := vault.Get("credentials")

	assert.ErrorIs(t, err, session.ErrNoValue, "the session goes on in memory, signed out")
}
