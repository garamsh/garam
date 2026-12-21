package session_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// vaultSession is a session of native kept in vault, and the issuer it
// signs in at, signed in already.
func vaultSession(t *testing.T, vault session.Vault) (*session.Session, *issuertest.Issuer) {
	t.Helper()
	issuer := issuertest.New()
	s, srv := nativeSession(t, issuer)
	s.Store = session.Store{Path: s.Store.Path, Vault: vault}
	a, err := s.Authorize(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), a.URL)
	require.NoError(t, err)
	require.NoError(t, s.Complete(bounded(t), a))
	return s, issuer
}

func TestComplete_ProvesTheCodeWithTheDeviceKeyAndNamesTheDevice(t *testing.T) {
	s, issuer := vaultSession(t, session.NewMemoryVault())
	s.Device = "work-laptop"

	require.Len(t, issuer.Proofs, 1)
	proof := issuer.Proofs[0]
	assert.Equal(t, "dpop+jwt", proof.Type)
	assert.Equal(t, "ES256", proof.Alg)
	assert.Equal(t, http.MethodPost, proof.Method)
	assert.Equal(t, s.APIBase()+"/oauth/token", proof.URL, "htu is the token endpoint without query or fragment")
	assert.NotEmpty(t, proof.JTI)
	assert.WithinDuration(t, time.Now(), time.Unix(proof.IssuedAt, 0), time.Minute)
	assert.Equal(t, issuer.NonceNow(), proof.Nonce)
	pub, ok := proof.JWK.Key.(*ecdsa.PublicKey)
	require.True(t, ok, "the proof carries the device's public key")
	assert.Equal(t, "P-256", pub.Curve.Params().Name)
	require.Len(t, issuer.DeviceNames, 1)
	host, _ := os.Hostname()
	assert.Equal(t, host, issuer.DeviceNames[0], "the code redemption names the device by the host")
}

func TestComplete_NamesTheDeviceAsTheAppSaysAndCutsItToWhatTheIssuerTakes(t *testing.T) {
	issuer := issuertest.New()
	s, srv := nativeSession(t, issuer)
	s.Device = strings.Repeat("é", 80)
	a, err := s.Authorize(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), a.URL)
	require.NoError(t, err)
	require.NoError(t, s.Complete(bounded(t), a))

	require.Len(t, issuer.DeviceNames, 1)
	assert.LessOrEqual(t, len(issuer.DeviceNames[0]), 100)
	assert.True(t, strings.HasPrefix(s.Device, issuer.DeviceNames[0]))
}

func TestPost_SendsOnceMoreWithTheNonceTheIssuerNamesAndNoMore(t *testing.T) {
	s, issuer := vaultSession(t, session.NewMemoryVault())
	require.Equal(t, 1, issuer.NonceRefusals, "the first request carried no nonce and was sent again with the issuer's")

	issuer.RotateNonce()
	s.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	issuer.Now = s.Now
	bearer, err := s.Bearer(t.Context())

	require.NoError(t, err)
	assert.Equal(t, "access-2", bearer)
	assert.Equal(t, 2, issuer.NonceRefusals, "a lapsed nonce is refused once and the one retry succeeds")
	require.Len(t, issuer.Proofs, 2)
	assert.Equal(t, issuer.NonceNow(), issuer.Proofs[1].Nonce)
	assert.NotEqual(t, issuer.Proofs[0].JTI, issuer.Proofs[1].JTI, "each send is a proof of its own")
	assert.Equal(t, issuer.Proofs[0].Thumbprint, issuer.Proofs[1].Thumbprint, "a refresh is proved by the key the session opened with")
}

func TestPost_DoesNotRetryAnIssuerThatKeepsRefusingTheNonce(t *testing.T) {
	issuer := issuertest.New()
	issuer.AlwaysRefuseNonce = true
	s, srv := nativeSession(t, issuer)
	a, err := s.Authorize(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), a.URL)
	require.NoError(t, err)

	err = s.Complete(bounded(t), a)

	require.Error(t, err)
	assert.Equal(t, 2, issuer.NonceRefusals, "one send and one retry, not a loop")
}

func TestBearer_AnotherKeysRefreshIsRefusedAndASessionWithoutAKeyIsSignedOut(t *testing.T) {
	vault := session.NewMemoryVault()
	s, issuer := vaultSession(t, vault)
	s.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	issuer.Now = s.Now
	require.NoError(t, s.Store.Update(func(f *session.File) (bool, error) {
		other, err := x509.MarshalPKCS8PrivateKey(mustKey(t))
		require.NoError(t, err)
		f.Endpoints[s.Endpoint].DeviceKey = other
		return true, nil
	}))

	_, err := s.Bearer(t.Context())
	assert.True(t, errorx.IsKind(err, errorx.KindUnauthenticated), "a refresh token another key proves is refused: %v", err)

	require.NoError(t, s.Store.Update(func(f *session.File) (bool, error) {
		f.Endpoints[s.Endpoint].DeviceKey = nil
		return true, nil
	}))
	_, err = s.Bearer(t.Context())
	assert.True(t, errorx.IsKind(err, errorx.KindUnauthenticated), "a session of before keys signs in again: %v", err)
}

func TestVaultStore_KeepsTheSessionAndItsKeyInTheVaultAndWritesNoFile(t *testing.T) {
	vault := session.NewMemoryVault()
	s, _ := vaultSession(t, vault)

	_, err := os.Stat(s.Store.Path)
	assert.ErrorIs(t, err, os.ErrNotExist, "no credentials file is written")
	_, err = os.Stat(s.Store.Path + ".lock")
	assert.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(strings.TrimSuffix(s.Store.Path, "credentials"))
	assert.NoError(t, err)
	entries, err := os.ReadDir(strings.TrimSuffix(s.Store.Path, "credentials"))
	require.NoError(t, err)
	assert.Empty(t, entries, "the credentials folder holds nothing")

	raw, err := vault.Get("credentials")
	require.NoError(t, err)
	assert.Contains(t, string(raw), "refreshToken")
	assert.Contains(t, string(raw), "deviceKey")

	signedOut, err := s.Logout(t.Context())
	require.NoError(t, err)
	assert.True(t, signedOut)
	_, err = vault.Get("credentials")
	assert.ErrorIs(t, err, session.ErrNoValue, "signing out forgets the session and the key")
}

func mustKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	return key
}

func TestDeviceKey_IsNeverPrintedWhateverTheVerb(t *testing.T) {
	vault := session.NewMemoryVault()
	s, _ := vaultSession(t, vault)
	var entry *session.Entry
	require.NoError(t, s.Store.Update(func(f *session.File) (bool, error) {
		entry = f.Endpoints[s.Endpoint]
		return false, nil
	}))
	require.NotEmpty(t, entry.DeviceKey)
	raw := entry.DeviceKey
	secret := base64.StdEncoding.EncodeToString(raw)

	for _, printed := range []string{
		fmt.Sprintf("%v", entry), fmt.Sprintf("%+v", entry), fmt.Sprintf("%#v", entry), fmt.Sprintf("%s", entry.DeviceKey),
		fmt.Sprintf("%x", entry.DeviceKey), fmt.Sprintf("%v", entry.DeviceKey), fmt.Sprint(*entry), fmt.Sprintf("%d", entry.DeviceKey),
	} {
		assert.NotContains(t, printed, secret)
		assert.NotContains(t, printed, fmt.Sprintf("%x", []byte(raw)))
	}
	assert.Contains(t, fmt.Sprintf("%+v", entry), "[redacted device key]")
	held, err := vault.Get("credentials")
	require.NoError(t, err)
	assert.Contains(t, string(held), secret, "the vault still holds the key")
}

func TestUpdate_TwoProcessesRefreshingAtOnceSpendTheRefreshTokenOnce(t *testing.T) {
	vault := session.NewMemoryVault()
	first, issuer := vaultSession(t, vault)
	lock := filepath.Join(t.TempDir(), "session.lock")
	first.Store.LockPath = lock
	// A second process: its own session over the same vault and lock.
	second := session.New(native, first.Endpoint, first.Store.Path, first.HTTP)
	second.Store = session.Store{Path: first.Store.Path, Vault: vault, LockPath: lock}
	later := time.Now().Add(2 * time.Hour)
	for _, s := range []*session.Session{first, second} {
		s.Now = func() time.Time { return later }
	}
	issuer.Now = first.Now

	var wg sync.WaitGroup
	bearers := make([]string, 2)
	errs := make([]error, 2)
	for i, s := range []*session.Session{first, second} {
		wg.Go(func() { bearers[i], errs[i] = s.Bearer(t.Context()) })
	}
	wg.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	assert.Equal(t, 1, issuer.Refreshes, "the refresh token is spent once")
	assert.Equal(t, bearers[0], bearers[1], "the one that waited read what the other kept")
}
