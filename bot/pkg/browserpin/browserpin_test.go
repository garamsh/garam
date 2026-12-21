package browserpin_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/pkg/browserpin"
)

var epoch = time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)

func newKey(t *testing.T) *openpgp.Entity {
	t.Helper()
	key, err := openpgp.NewEntity("packages", "", "packages@example.invalid", nil)
	require.NoError(t, err)
	return key
}

func sign(t *testing.T, key *openpgp.Entity, data []byte) []byte {
	t.Helper()
	var signature bytes.Buffer
	require.NoError(t, openpgp.DetachSign(&signature, key, bytes.NewReader(data), nil))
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
}

func (s *storage) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/browser-pin.json":
		s.pins.Add(1)
		_, _ = w.Write(s.pin)
	case "/browser-pin.json.sig":
		_, _ = w.Write(s.sig)
	default:
		for version, data := range s.zips {
			if r.URL.Path == "/"+version+"/linux64/chrome-headless-shell-linux64.zip" {
				s.builds.Add(1)
				_, _ = w.Write(data)
				return
			}
		}
		http.NotFound(w, r)
	}
}

func TestInstall_UnpacksTheBuildOnceAndKeepsOnlyThatVersion(t *testing.T) {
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
	_, err = os.Stat(filepath.Join(dir, "0.0.0.1"))
	assert.True(t, os.IsNotExist(err), "the older build is removed")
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

	_, _, ok := m.Browser()
	assert.False(t, ok, "a PC that has never read a pin has no browser")

	require.NoError(t, m.Refresh(t.Context()))
	path, version, ok := m.Browser()
	assert.True(t, ok)
	assert.Equal(t, browserpin.BinaryPath(dir, "1.2.3.4"), path)
	assert.Equal(t, "1.2.3.4", version)

	now = epoch.Add(21 * 24 * time.Hour)
	_, _, ok = m.Browser()
	assert.False(t, ok, "past notAfter the browser is off")

	now = epoch
	_, _, ok = manager(t, key, server, dir, &now).Browser()
	assert.True(t, ok, "a restart keeps the pin last read")
	now = epoch.Add(30 * 24 * time.Hour)
	_, _, ok = manager(t, key, server, dir, &now).Browser()
	assert.False(t, ok, "and its notAfter")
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
	_, version, ok := m.Browser()
	assert.True(t, ok)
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
	require.Eventually(t, func() bool { _, _, ok := m.Browser(); return ok }, 5*time.Second, 10*time.Millisecond)
	cancel()
	<-done
	assert.EqualValues(t, 1, store.pins.Load())
}
