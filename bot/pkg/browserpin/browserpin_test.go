package browserpin_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/pkg/browserpin"
)

var epoch = time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)

func newKey(t *testing.T) *openpgp.Entity {
	t.Helper()
	key, err := openpgp.NewEntity("packages", "", "packages@example.invalid", &packet.Config{Time: signedAt})
	require.NoError(t, err)
	return key
}

// signedAt is when the test keys and signatures are made: before epoch, which the tests' clock starts at,
// so that the injected clock and not the real one decides what is valid.
func signedAt() time.Time { return epoch.Add(-time.Hour) }

func sign(t *testing.T, key *openpgp.Entity, data []byte) []byte {
	t.Helper()
	var signature bytes.Buffer
	require.NoError(t, openpgp.DetachSign(&signature, key, bytes.NewReader(data), &packet.Config{Time: signedAt}))
	return signature.Bytes()
}

func pinJSON(version, sum string, notAfter time.Time) []byte {
	return []byte(fmt.Sprintf(`{"version":%q,"sha256":%q,"notAfter":%q}`, version, sum, notAfter.Format(time.RFC3339)))
}

const sum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestParse_AdmitsAPinSignedByATrustedKey(t *testing.T) {
	key := newKey(t)
	data := pinJSON("159.0.8154.112", sum, epoch.Add(21*24*time.Hour))

	pin, err := browserpin.Parse(data, sign(t, key, data), openpgp.EntityList{key}, epoch)

	require.NoError(t, err)
	assert.Equal(t, "159.0.8154.112", pin.Version)
	assert.Equal(t, sum, pin.SHA256)
}

func TestParse_RefusesWhatTheSignatureDoesNotCover(t *testing.T) {
	key := newKey(t)
	data := pinJSON("159.0.8154.112", sum, epoch.Add(time.Hour))
	signature := sign(t, key, data)
	tampered := pinJSON("159.0.8154.113", sum, epoch.Add(time.Hour))
	other := newKey(t)

	for name, run := range map[string]func() error{
		"changed content": func() error {
			_, err := browserpin.Parse(tampered, signature, openpgp.EntityList{key}, epoch)
			return err
		},
		"another key": func() error {
			_, err := browserpin.Parse(data, sign(t, other, data), openpgp.EntityList{key}, epoch)
			return err
		},
		"no signature":   func() error { _, err := browserpin.Parse(data, nil, openpgp.EntityList{key}, epoch); return err },
		"no trusted key": func() error { _, err := browserpin.Parse(data, signature, nil, epoch); return err },
	} {
		t.Run(name, func(t *testing.T) { assert.ErrorIs(t, run(), browserpin.ErrSignature) })
	}
}

func TestParse_RefusesAPinThatIsNoPinEvenWhenSigned(t *testing.T) {
	key := newKey(t)
	notAfter := epoch.Add(time.Hour).Format(time.RFC3339)
	for name, body := range map[string]string{
		"a member it does not know": fmt.Sprintf(`{"version":"1.2.3.4","sha256":%q,"notAfter":%q,"url":"https://evil.example"}`, sum, notAfter),
		"a version with a path":     fmt.Sprintf(`{"version":"../1.2.3","sha256":%q,"notAfter":%q}`, sum, notAfter),
		"a short sha256":            fmt.Sprintf(`{"version":"1.2.3.4","sha256":"abcd","notAfter":%q}`, notAfter),
		"an upper-case sha256":      fmt.Sprintf(`{"version":"1.2.3.4","sha256":%q,"notAfter":%q}`, "0123456789ABCDEF0123456789abcdef0123456789abcdef0123456789abcdef", notAfter),
		"no notAfter":               fmt.Sprintf(`{"version":"1.2.3.4","sha256":%q}`, sum),
		"two documents":             fmt.Sprintf(`{"version":"1.2.3.4","sha256":%q,"notAfter":%q}{}`, sum, notAfter),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := browserpin.Parse([]byte(body), sign(t, key, []byte(body)), openpgp.EntityList{key}, epoch)
			assert.ErrorIs(t, err, browserpin.ErrInvalid)
		})
	}
}

func TestParse_RefusesAPinAtItsNotAfter(t *testing.T) {
	key := newKey(t)
	data := pinJSON("1.2.3.4", sum, epoch)

	_, err := browserpin.Parse(data, sign(t, key, data), openpgp.EntityList{key}, epoch)

	assert.ErrorIs(t, err, browserpin.ErrExpired)
	_, err = browserpin.Parse(data, sign(t, key, data), openpgp.EntityList{key}, epoch.Add(-time.Second))
	assert.NoError(t, err, "the control: a second before it, the pin is read")
}

// build is a zip holding the browser at its place, and the files named by extra.
func build(t *testing.T, extra map[string]string) ([]byte, string) {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	header := &zip.FileHeader{Name: browserpin.Binary, Method: zip.Deflate}
	header.SetMode(0o755)
	file, err := writer.CreateHeader(header)
	require.NoError(t, err)
	_, err = file.Write([]byte("#!/bin/sh\n"))
	require.NoError(t, err)
	for name, content := range extra {
		file, err := writer.Create(name)
		require.NoError(t, err)
		_, err = file.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	digest := sha256.Sum256(buffer.Bytes())
	return buffer.Bytes(), hex.EncodeToString(digest[:])
}

type storage struct {
	zips     map[string][]byte
	pin, sig []byte
	builds   atomic.Int32
	pins     atomic.Int32
	// pinStatus and zipStatus, where not zero, are answered instead of the pin and the build.
	pinStatus, zipStatus atomic.Int32
}

func (s *storage) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/browser-pin.json":
		s.pins.Add(1)
		if status := s.pinStatus.Load(); status != 0 {
			http.Error(w, "down", int(status))
			return
		}
		_, _ = w.Write(s.pin)
	case "/browser-pin.json.sig":
		if status := s.pinStatus.Load(); status != 0 {
			http.Error(w, "down", int(status))
			return
		}
		_, _ = w.Write(s.sig)
	default:
		for version, data := range s.zips {
			if r.URL.Path == "/"+version+"/linux64/chrome-headless-shell-linux64.zip" {
				s.builds.Add(1)
				if status := s.zipStatus.Load(); status != 0 {
					http.Error(w, "down", int(status))
					return
				}
				_, _ = w.Write(data)
				return
			}
		}
		http.NotFound(w, r)
	}
}

func TestInstall_UnpacksTheBuildOnceAndLeavesOtherVersionsToPrune(t *testing.T) {
	data, digest := build(t, nil)
	store := &storage{zips: map[string][]byte{"1.2.3.4": data}}
	server := httptest.NewServer(store)
	defer server.Close()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "0.0.0.1"), 0o700))
	pin := browserpin.Pin{Version: "1.2.3.4", SHA256: digest}

	require.NoError(t, browserpin.Install(t.Context(), server.Client(), server.URL, dir, pin))
	require.NoError(t, browserpin.Install(t.Context(), server.Client(), server.URL, dir, pin))

	info, err := os.Stat(browserpin.BinaryPath(dir, "1.2.3.4"))
	require.NoError(t, err)
	assert.NotZero(t, info.Mode().Perm()&0o100, "the browser runs")
	assert.Zero(t, info.Mode().Perm()&0o077, "and no one else reaches it")
	assert.EqualValues(t, 1, store.builds.Load(), "a version unpacked is not fetched again")
	assert.DirExists(t, filepath.Join(dir, "0.0.0.1"), "installing removes no other build")
}

func TestPrune_RemovesOldBuildsExceptOneInUse(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"1.0.0.1", "1.0.0.2", "1.0.0.3", ".unpack-x"} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, name), 0o700))
	}

	require.NoError(t, browserpin.Prune(dir, "1.0.0.3", func(v string) bool { return v == "1.0.0.2" }))

	assert.NoDirExists(t, filepath.Join(dir, "1.0.0.1"))
	assert.DirExists(t, filepath.Join(dir, "1.0.0.2"), "a build a task runs stays")
	assert.DirExists(t, filepath.Join(dir, "1.0.0.3"), "the pinned build stays")
	assert.DirExists(t, filepath.Join(dir, ".unpack-x"), "an install's working folder is not a version")

	require.NoError(t, browserpin.Prune(dir, "1.0.0.3", nil))
	assert.NoDirExists(t, filepath.Join(dir, "1.0.0.2"), "once the task is done it goes")
}

func TestPrune_RemovesNoFolderThatIsNoVersions(t *testing.T) {
	dir := t.TempDir()
	login := filepath.Join(dir, "bots", "0123456789abcdef", "profile", "Cookies")
	for _, file := range []string{login, filepath.Join(dir, "something-else", "kept"), filepath.Join(dir, "1.0.0.1", "old")} {
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
		require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))
	}

	require.NoError(t, browserpin.Prune(dir, "1.0.0.3", nil))

	assert.FileExists(t, login, "a Bot's sign-ins are not a build")
	assert.FileExists(t, filepath.Join(dir, "something-else", "kept"), "what is not known is left")
	assert.NoDirExists(t, filepath.Join(dir, "1.0.0.1"), "an old build goes")
}

func TestInstall_RefusesADownloadWhoseDigestIsNotThePinsAndLeavesNothing(t *testing.T) {
	data, _ := build(t, nil)
	server := httptest.NewServer(&storage{zips: map[string][]byte{"1.2.3.4": data}})
	defer server.Close()
	dir := t.TempDir()

	err := browserpin.Install(t.Context(), server.Client(), server.URL, dir, browserpin.Pin{Version: "1.2.3.4", SHA256: sum})

	assert.ErrorIs(t, err, browserpin.ErrDigest)
	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	assert.Empty(t, entries)
}

func TestInstall_RefusesABuildThatWritesOutsideItsFolderOrMakesALink(t *testing.T) {
	for name, extra := range map[string]map[string]string{
		"a path that climbs out": {"../escape": "x"},
		"an absolute path":       {"/tmp/escape": "x"},
	} {
		t.Run(name, func(t *testing.T) {
			data, digest := build(t, extra)
			server := httptest.NewServer(&storage{zips: map[string][]byte{"1.2.3.4": data}})
			defer server.Close()
			dir := t.TempDir()

			err := browserpin.Install(t.Context(), server.Client(), server.URL, dir, browserpin.Pin{Version: "1.2.3.4", SHA256: digest})

			require.Error(t, err)
			_, statErr := os.Stat(browserpin.BinaryPath(dir, "1.2.3.4"))
			assert.True(t, os.IsNotExist(statErr))
		})
	}

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	link := &zip.FileHeader{Name: "link"}
	link.SetMode(os.ModeSymlink | 0o777)
	file, err := writer.CreateHeader(link)
	require.NoError(t, err)
	_, err = file.Write([]byte("/etc"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	digest := sha256.Sum256(buffer.Bytes())
	server := httptest.NewServer(&storage{zips: map[string][]byte{"1.2.3.4": buffer.Bytes()}})
	defer server.Close()

	err = browserpin.Install(t.Context(), server.Client(), server.URL, t.TempDir(), browserpin.Pin{Version: "1.2.3.4", SHA256: hex.EncodeToString(digest[:])})

	assert.ErrorContains(t, err, "link")
}

func signedStorage(t *testing.T, key *openpgp.Entity, version string, notAfter time.Time) (*storage, *httptest.Server) {
	t.Helper()
	data, digest := build(t, nil)
	pin := pinJSON(version, digest, notAfter)
	store := &storage{zips: map[string][]byte{version: data}, pin: pin, sig: sign(t, key, pin)}
	server := httptest.NewServer(store)
	t.Cleanup(server.Close)
	return store, server
}

func manager(t *testing.T, key *openpgp.Entity, server *httptest.Server, dir string, now *time.Time) *browserpin.Manager {
	t.Helper()
	return browserpin.New(browserpin.Options{
		PinURL: server.URL + "/browser-pin.json", BuildBase: server.URL, Dir: dir, Keys: openpgp.EntityList{key},
		Client: server.Client(), Now: func() time.Time { return *now },
	})
}

func TestManager_HasNoBrowserUntilItReadsAPinAndNoneAfterItsNotAfter(t *testing.T) {
	key := newKey(t)
	_, server := signedStorage(t, key, "1.2.3.4", epoch.Add(21*24*time.Hour))
	dir := t.TempDir()
	now := epoch
	m := manager(t, key, server, dir, &now)

	_, _, err := m.Browser()
	assert.ErrorIs(t, err, browserpin.ErrNoPin, "a PC that has never read a pin has no browser, and says why")

	require.NoError(t, m.Refresh(t.Context()))
	path, version, err := m.Browser()
	assert.NoError(t, err)
	assert.Equal(t, browserpin.BinaryPath(dir, "1.2.3.4"), path)
	assert.Equal(t, "1.2.3.4", version)

	now = epoch.Add(21 * 24 * time.Hour)
	_, _, err = m.Browser()
	assert.ErrorIs(t, err, browserpin.ErrExpired, "past notAfter the browser is off")

	now = epoch
	_, _, err = manager(t, key, server, dir, &now).Browser()
	assert.NoError(t, err, "a restart keeps the pin last read")
	now = epoch.Add(30 * 24 * time.Hour)
	_, _, err = manager(t, key, server, dir, &now).Browser()
	assert.ErrorIs(t, err, browserpin.ErrExpired, "and its notAfter")
}

func TestManager_ARefusedPinChangesNothingAndTheHeldPinStands(t *testing.T) {
	key := newKey(t)
	store, server := signedStorage(t, key, "1.2.3.4", epoch.Add(21*24*time.Hour))
	now := epoch
	m := manager(t, key, server, t.TempDir(), &now)
	require.NoError(t, m.Refresh(t.Context()))

	newer, digest := build(t, map[string]string{"extra": "x"})
	store.zips["1.2.3.5"] = newer
	store.pin = pinJSON("1.2.3.5", digest, epoch.Add(21*24*time.Hour))
	store.sig = sign(t, newKey(t), store.pin)
	assert.ErrorIs(t, m.Refresh(t.Context()), browserpin.ErrSignature)
	_, version, err := m.Browser()
	assert.NoError(t, err)
	assert.Equal(t, "1.2.3.4", version, "a pin signed by no trusted key moves nothing")

	store.sig = sign(t, key, store.pin)
	require.NoError(t, m.Refresh(t.Context()))
	_, version, _ = m.Browser()
	assert.Equal(t, "1.2.3.5", version, "the control: the same pin signed by the key moves it")
}

func TestManager_RunReadsThePinOnlyWhileABrowserTargetIsWanted(t *testing.T) {
	key := newKey(t)
	store, server := signedStorage(t, key, "1.2.3.4", epoch.Add(21*24*time.Hour))
	now := epoch
	m := manager(t, key, server, t.TempDir(), &now)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { m.Run(ctx, func() bool { return false }); close(done) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	<-done
	assert.Zero(t, store.pins.Load(), "no browser target is declared, so no pin is read")

	ctx, cancel = context.WithCancel(t.Context())
	done = make(chan struct{})
	go func() { m.Run(ctx, func() bool { return true }); close(done) }()
	require.Eventually(t, func() bool { _, _, err := m.Browser(); return err == nil }, 5*time.Second, 10*time.Millisecond)
	cancel()
	<-done
	assert.EqualValues(t, 1, store.pins.Load())
}

// held is a Manager that has read a pin of version "1.2.3.4" good until epoch+21d from a store.
func held(t *testing.T, key *openpgp.Entity) (*browserpin.Manager, *storage, string, *time.Time) {
	t.Helper()
	store, server := signedStorage(t, key, "1.2.3.4", epoch.Add(21*24*time.Hour))
	dir := t.TempDir()
	now := epoch
	m := manager(t, key, server, dir, &now)
	require.NoError(t, m.Refresh(t.Context()))
	return m, store, dir, &now
}

func publish(t *testing.T, key *openpgp.Entity, store *storage, version string, notAfter time.Time) {
	t.Helper()
	data, digest := build(t, map[string]string{"v": version})
	store.zips[version] = data
	store.pin = pinJSON(version, digest, notAfter)
	store.sig = sign(t, key, store.pin)
}

func TestManager_RefusesAPinOlderThanTheOneHeld(t *testing.T) {
	for name, c := range map[string]struct {
		hold, offer string
		holdUntil   time.Duration
		offerUntil  time.Duration
	}{
		"an older version":    {"1.2.3.4", "1.2.3.3", 21 * 24 * time.Hour, 28 * 24 * time.Hour},
		"an earlier notAfter": {"1.2.3.4", "1.2.3.5", 21 * 24 * time.Hour, 7 * 24 * time.Hour},
		// A text order would take 1.2.3.9 for newer than 1.2.3.10.
		"an older version by number and not by text": {"1.2.3.10", "1.2.3.9", 21 * 24 * time.Hour, 28 * 24 * time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			key := newKey(t)
			store, server := signedStorage(t, key, c.hold, epoch.Add(c.holdUntil))
			now := epoch
			m := manager(t, key, server, t.TempDir(), &now)
			require.NoError(t, m.Refresh(t.Context()))
			publish(t, key, store, c.offer, epoch.Add(c.offerUntil))
			builds := store.builds.Load()

			err := m.Refresh(t.Context())

			assert.ErrorIs(t, err, browserpin.ErrRollback)
			assert.Equal(t, builds, store.builds.Load(), "the older build is not fetched")
			_, version, berr := m.Browser()
			require.NoError(t, berr)
			assert.Equal(t, c.hold, version)
		})
	}
}

func TestManager_APinIdenticalToTheOneHeldIsIgnored(t *testing.T) {
	key := newKey(t)
	m, store, dir, _ := held(t, key)
	kept, err := os.ReadFile(filepath.Join(dir, "browser-pin.kept"))
	require.NoError(t, err)
	builds := store.builds.Load()

	require.NoError(t, m.Refresh(t.Context()))

	assert.Equal(t, builds, store.builds.Load())
	again, err := os.ReadFile(filepath.Join(dir, "browser-pin.kept"))
	require.NoError(t, err)
	assert.Equal(t, kept, again, "nothing is kept again")
}

func TestManager_ARollbackIsRefusedAcrossARestartAndWhileTheHeldPinIsExpired(t *testing.T) {
	key := newKey(t)
	m, store, dir, now := held(t, key)
	publish(t, key, store, "1.2.3.3", epoch.Add(60*24*time.Hour))
	*now = epoch.Add(22 * 24 * time.Hour)
	_, _, err := m.Browser()
	require.ErrorIs(t, err, browserpin.ErrExpired)

	assert.ErrorIs(t, m.Refresh(t.Context()), browserpin.ErrRollback, "an older pin does not revive an expired one")
	server := httptest.NewServer(store)
	defer server.Close()
	assert.ErrorIs(t, manager(t, key, server, dir, now).Refresh(t.Context()), browserpin.ErrRollback, "and a restart remembers it")
}

func TestManager_ANewerPinMovesTheHeldOne(t *testing.T) {
	key := newKey(t)
	m, store, _, _ := held(t, key)
	publish(t, key, store, "1.2.3.10", epoch.Add(28*24*time.Hour))

	require.NoError(t, m.Refresh(t.Context()))

	_, version, err := m.Browser()
	require.NoError(t, err)
	assert.Equal(t, "1.2.3.10", version, "the control: a newer pin by number is taken")
}

func TestManager_AFailedReadKeepsTheLastGoodPin(t *testing.T) {
	for name, fail := range map[string]func(*storage, *httptest.Server){
		"the pin's server answers 500": func(s *storage, _ *httptest.Server) { s.pinStatus.Store(http.StatusInternalServerError) },
		"the pin's server is gone":     func(_ *storage, server *httptest.Server) { server.Close() },
		"the build's download answers 500": func(s *storage, _ *httptest.Server) {
			s.zipStatus.Store(http.StatusInternalServerError)
		},
	} {
		t.Run(name, func(t *testing.T) {
			key := newKey(t)
			store, server := signedStorage(t, key, "1.2.3.4", epoch.Add(21*24*time.Hour))
			dir := t.TempDir()
			now := epoch
			m := manager(t, key, server, dir, &now)
			require.NoError(t, m.Refresh(t.Context()))
			publish(t, key, store, "1.2.3.5", epoch.Add(28*24*time.Hour))
			fail(store, server)

			assert.Error(t, m.Refresh(t.Context()))

			path, version, err := m.Browser()
			require.NoError(t, err)
			assert.Equal(t, "1.2.3.4", version)
			assert.FileExists(t, path)
			assert.NoDirExists(t, filepath.Join(dir, "1.2.3.5"), "no half of the newer build is left")
			_, restarted, err := manager(t, key, server, dir, &now).Browser()
			require.NoError(t, err)
			assert.Equal(t, "1.2.3.4", restarted, "and a restart holds the same")
		})
	}
}

func TestManager_AnExpiredPinArrivingWhileAGoodOneIsHeldChangesNothing(t *testing.T) {
	key := newKey(t)
	m, store, _, _ := held(t, key)
	publish(t, key, store, "1.2.3.9", epoch.Add(-time.Hour))

	assert.ErrorIs(t, m.Refresh(t.Context()), browserpin.ErrExpired)

	_, version, err := m.Browser()
	require.NoError(t, err)
	assert.Equal(t, "1.2.3.4", version)
}

func TestManager_AKeptPinThatIsTamperedWithOrHasNoSignatureIsNoPinAtRestart(t *testing.T) {
	for name, damage := range map[string]func(t *testing.T, path string){
		"the file is gone": func(t *testing.T, path string) { require.NoError(t, os.Remove(path)) },
		"the pin is edited to a later notAfter": func(t *testing.T, path string) {
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			var k struct{ Pin, Signature []byte }
			require.NoError(t, json.Unmarshal(data, &k))
			k.Pin = pinJSON("1.2.3.4", sum, epoch.Add(900*24*time.Hour))
			out, err := json.Marshal(k)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(path, out, 0o600))
		},
		"the signature is cut off": func(t *testing.T, path string) {
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			var k struct{ Pin, Signature []byte }
			require.NoError(t, json.Unmarshal(data, &k))
			k.Signature = nil
			out, err := json.Marshal(k)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(path, out, 0o600))
		},
		"the file is not a kept pin": func(t *testing.T, path string) { require.NoError(t, os.WriteFile(path, []byte("{"), 0o600)) },
	} {
		t.Run(name, func(t *testing.T) {
			key := newKey(t)
			_, store, dir, now := held(t, key)
			damage(t, filepath.Join(dir, "browser-pin.kept"))
			server := httptest.NewServer(store)
			defer server.Close()

			_, _, err := manager(t, key, server, dir, now).Browser()

			assert.ErrorIs(t, err, browserpin.ErrNoPin)
		})
	}
}

func TestManager_APinKeptAndASignatureOfAnotherKeyIsNoPin(t *testing.T) {
	key := newKey(t)
	_, store, dir, now := held(t, key)
	server := httptest.NewServer(store)
	defer server.Close()

	_, _, err := manager(t, newKey(t), server, dir, now).Browser()

	assert.ErrorIs(t, err, browserpin.ErrNoPin, "the keys of the PC decide, not the file")
}

func TestManager_AKeptPinIsOneFile(t *testing.T) {
	key := newKey(t)
	_, _, dir, _ := held(t, key)

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	assert.ElementsMatch(t, []string{"browser-pin.kept", "1.2.3.4"}, names, "a pin and its signature are never two files that can disagree")
}

func TestManager_BrowserSaysWhyItIsOff(t *testing.T) {
	key := newKey(t)
	m, _, dir, _ := held(t, key)
	require.NoError(t, os.RemoveAll(filepath.Join(dir, "1.2.3.4")))

	_, _, err := m.Browser()

	assert.ErrorIs(t, err, browserpin.ErrNotInstalled)
}

func TestManager_APinNotVerifiedBySignatureIsNotAccepted(t *testing.T) {
	key := newKey(t)
	_, server := signedStorage(t, key, "1.2.3.4", epoch.Add(time.Hour))
	now := epoch
	m := manager(t, newKey(t), server, t.TempDir(), &now)

	assert.ErrorIs(t, m.Refresh(t.Context()), browserpin.ErrSignature)

	_, _, err := m.Browser()
	assert.ErrorIs(t, err, browserpin.ErrNoPin)
}

func TestParse_JudgesTheSigningKeyByTheClockItIsGiven(t *testing.T) {
	key, err := openpgp.NewEntity("packages", "", "packages@example.invalid", &packet.Config{KeyLifetimeSecs: 7200, Time: signedAt})
	require.NoError(t, err)
	data := pinJSON("1.2.3.4", sum, epoch.Add(48*time.Hour))
	var signature bytes.Buffer
	require.NoError(t, openpgp.DetachSign(&signature, key, bytes.NewReader(data), &packet.Config{Time: signedAt}))

	_, err = browserpin.Parse(data, signature.Bytes(), openpgp.EntityList{key}, epoch.Add(time.Minute))
	assert.NoError(t, err, "within the key's life")
	_, err = browserpin.Parse(data, signature.Bytes(), openpgp.EntityList{key}, epoch.Add(2*time.Hour))
	assert.ErrorIs(t, err, browserpin.ErrSignature, "the injected clock, not the real one, says the key has expired")
}
