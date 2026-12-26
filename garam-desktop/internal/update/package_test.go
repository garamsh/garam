package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/versions"
	"github.com/garamsh/garam/lib/versions/versionstest"
)

const packed = "the package's bytes"

// packages publishes 1.1.0 as a .deb, with one thing changed.
func (w *world) packages(change func(*versions.Packages), key *openpgp.Entity) {
	w.t.Helper()
	sum := sha256.Sum256([]byte(packed))
	p := versions.Packages{Product: "garam", System: "linux", Architecture: "amd64", Version: "1.1.0", Packages: []versions.Package{
		{Format: versions.Deb, Archive: versions.Archive{Name: "garam.deb", Size: int64(len(packed)), SHA256: hex.EncodeToString(sum[:])}},
	}}
	if change != nil {
		change(&p)
	}
	raw, err := json.Marshal(p)
	require.NoError(w.t, err)
	if key == nil {
		key = w.key
	}
	w.files["/1.1.0/garam.deb"] = []byte(packed)
	w.files["/1.1.0/"+versions.PackagesName] = raw
	w.files["/1.1.0/"+versions.PackagesSignatureName] = versionstest.Sign(w.t, key, raw, now.Add(-time.Hour))
}

// root has the PC run a helper of a .deb's, and a pkexec that ends as
// told once it ran what it was given.
func (w *world) root(pkexec string) (took string) {
	w.t.Helper()
	dir := w.t.TempDir()
	took = filepath.Join(dir, "took")
	program := func(name, body string) {
		require.NoError(w.t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o700)) //nolint:gosec // a program
	}
	program("helper", `case $1 in format) echo deb ;; install) cat >"`+took+`" ;; esac`)
	program("pkcheck", `[ "$*" = "--action-id sh.garam.update --process $PPID" ] && exit 2; exit 1`)
	if pkexec != "" {
		program("pkexec", pkexec)
	}
	w.t.Setenv("PATH", dir+":/usr/bin:/bin")
	if pkexec == "" {
		w.t.Setenv("PATH", dir)
	}
	w.u.helper = filepath.Join(dir, "helper")
	return took
}

func TestInstallPackage_HandsRootWhatTheReleaseSigned(t *testing.T) {
	w := newWorld(t)
	took := w.root(`exec "$@"`)
	w.packages(nil, nil)
	require.NoError(t, w.u.BringPackage(t.Context(), w.pc, "1.1.0"))
	asked := len(w.asked)
	require.NoError(t, w.u.BringPackage(t.Context(), w.pc, "1.1.0"))
	assert.Len(t, w.asked, asked+2, "the package itself is downloaded once")
	require.NoError(t, w.u.InstallPackage(t.Context(), w.pc, "1.1.0"))
	assert.Empty(t, w.lies())

	f, err := os.Open(took) //nolint:gosec // the test's own
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	h, rest, err := versions.ReadHanded(f)
	require.NoError(t, err)
	assert.Equal(t, w.files["/1.1.0/packages.json"], h.Statement)
	assert.Equal(t, w.files["/1.1.0/packages.json.sig"], h.Signatures)
	content := make([]byte, 100)
	n, _ := rest.Read(content)
	assert.Equal(t, packed, string(content[:n]))
}

func TestInstallPackage_KeepsThePackageWhereNobodyGaveThePassword(t *testing.T) {
	w := newWorld(t)
	w.root("exit 126")
	w.packages(nil, nil)
	require.ErrorIs(t, w.u.InstallPackage(t.Context(), w.pc, "1.1.0"), ErrInstall)
	require.NoError(t, w.u.BringPackage(t.Context(), w.pc, "1.1.0"))
	require.ErrorIs(t, w.u.InstallPackage(t.Context(), w.pc, "1.1.0"), ErrPassword)
	assert.Equal(t, []string{".new-1.1.0"}, w.lies())
	w.root("echo refused >&2; exit 1")
	err := w.u.InstallPackage(t.Context(), w.pc, "1.1.0")
	require.ErrorIs(t, err, ErrInstall)
	require.ErrorContains(t, err, "refused")
	// It lies there for the next press, and one that was changed does not.
	asked := len(w.asked)
	require.NoError(t, w.u.BringPackage(t.Context(), w.pc, "1.1.0"))
	assert.Len(t, w.asked, asked+2)
	path := filepath.Join(w.pc.Folder, ".new-1.1.0", handed)
	raw, err := os.ReadFile(path) //nolint:gosec // the test's own
	require.NoError(t, err)
	raw[len(raw)-1]++
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	require.NoError(t, w.u.BringPackage(t.Context(), w.pc, "1.1.0"))
	assert.Len(t, w.asked, asked+5)
	require.ErrorIs(t, w.u.InstallPackage(t.Context(), w.pc, "../1.1.0"), ErrRefused)
}

func TestBringPackage_Refuses(t *testing.T) {
	tests := []struct {
		name   string
		change func(*versions.Packages)
		other  bool
		pkexec string
		want   error
	}{
		{name: "a PC without pkexec", want: ErrSystemPart},
		{name: "a release with no package of the format", pkexec: "exit 0", want: ErrSystemPart, change: func(p *versions.Packages) { p.Packages[0].Format = versions.RPM }},
		{name: "another key", pkexec: "exit 0", other: true, want: ErrRefused},
		{name: "another version", pkexec: "exit 0", want: ErrRefused, change: func(p *versions.Packages) { p.Version = "1.2.0" }},
		{name: "a changed package", pkexec: "exit 0", want: ErrRefused, change: func(p *versions.Packages) { p.Packages[0].SHA256 = hex.EncodeToString(make([]byte, 32)) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.root(tt.pkexec)
			var key *openpgp.Entity
			if tt.other {
				key = versionstest.Key(t, now.Add(-240*time.Hour), 0)
			}
			w.packages(tt.change, key)
			require.ErrorIs(t, w.u.BringPackage(t.Context(), w.pc, "1.1.0"), tt.want)
			assert.Empty(t, w.lies())
		})
	}
	w := newWorld(t)
	w.root("exit 0")
	require.ErrorIs(t, w.u.BringPackage(t.Context(), w.pc, "1.1.0"), ErrNone)
}

// A session that polkit gives no way to install from is told of the
// package instead, before anything is downloaded.
func TestBringPackage_AsksPolkitFirst(t *testing.T) {
	for exit, want := range map[string]error{"0": nil, "1": ErrSystemPart, "2": nil, "127": nil} {
		w := newWorld(t)
		w.root("exit 0")
		w.packages(nil, nil)
		pkcheck := filepath.Join(filepath.Dir(w.u.helper), "pkcheck")
		require.NoError(t, os.WriteFile(pkcheck, []byte("#!/bin/sh\nexit "+exit), 0o700)) //nolint:gosec // a program
		err := w.u.BringPackage(t.Context(), w.pc, "1.1.0")
		if want == nil {
			require.NoError(t, err, exit)
			continue
		}
		require.ErrorIs(t, err, want)
		assert.Empty(t, w.asked)
	}
}

func TestBringPackage_GoesOnWithADownloadThatWasCut(t *testing.T) {
	w := newWorld(t)
	w.root("exit 0")
	w.packages(nil, nil)
	whole := w.files["/1.1.0/garam.deb"]
	w.answerPackage = func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Length", "19")
		_, _ = rw.Write(whole[:7])
	}
	require.ErrorIs(t, w.u.BringPackage(t.Context(), w.pc, "1.1.0"), ErrDownload)
	w.answerPackage = nil
	require.NoError(t, w.u.BringPackage(t.Context(), w.pc, "1.1.0"))
	assert.Equal(t, "/1.1.0/garam.deb bytes=7-", w.asked[len(w.asked)-1])
}
