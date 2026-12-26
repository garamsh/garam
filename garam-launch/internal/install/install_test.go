package install_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-launch/internal/install"
	"github.com/garamsh/garam/lib/versions"
	"github.com/garamsh/garam/lib/versions/versionstest"
)

var now = time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)

// pc is a PC on which a .deb of 1.0.0 is installed.
type pc struct {
	t      *testing.T
	places install.Places
	key    *openpgp.Entity
	// knows is the program that says it installed garam, and says what
	// the package says of itself.
	knows, says string
	// installs is the version a package manager leaves installed.
	installs string
	// during is called while a package manager installs.
	during func()
	// ran are the installs, and copied what each was given.
	ran    []string
	copied []byte
}

func newPC(t *testing.T) *pc {
	t.Helper()
	dir := t.TempDir()
	p := &pc{
		t: t, key: versionstest.Key(t, now.Add(-time.Hour), 0),
		knows: "dpkg-query", says: "name = garam\narch = amd64\n", installs: "1.1.0",
		places: install.Places{Package: filepath.Join(dir, "garam"), Keys: filepath.Join(dir, "keys"), Conf: filepath.Join(dir, "conf"), Copies: filepath.Join(dir, "lib")},
	}
	versionstest.WriteKeys(t, p.places.Keys, p.key)
	require.NoError(t, os.Mkdir(p.places.Copies, 0o700))
	versionstest.Write(t, p.places.Package, versionstest.Manifest("1.0.0"), "", nil)
	return p
}

func (p *pc) run(_ context.Context, program string, args ...string) ([]byte, error) {
	assert.Equal(p.t, "/usr/bin", filepath.Dir(program))
	program = filepath.Base(program)
	switch program {
	case "dpkg-query", "rpm", "pacman":
		if program == p.knows && strings.HasPrefix(args[0], "--show") {
			return []byte("installed"), nil
		}
		if program == p.knows && args[len(args)-1] == "garam" {
			return []byte("garam\n"), nil
		}
		if program == "rpm" && args[len(args)-2] == "--package" {
			return []byte(p.says), nil
		}
		if program != "pacman" || args[0] != "--upgrade" {
			return nil, errors.New("not installed")
		}
	case "dpkg-deb", "bsdtar":
		return []byte(p.says), nil
	}
	path := args[len(args)-1]
	if p.during != nil {
		p.during()
	}
	p.ran = append(p.ran, program+" "+filepath.Base(path))
	info, err := os.Stat(filepath.Dir(path))
	require.NoError(p.t, err)
	assert.Equal(p.t, os.FileMode(0o700), info.Mode().Perm())
	p.copied, err = os.ReadFile(path) //nolint:gosec // the test's own
	require.NoError(p.t, err)
	if p.installs == "" {
		return nil, errors.New("the lock is held")
	}
	require.NoError(p.t, os.RemoveAll(p.places.Package))
	versionstest.Write(p.t, p.places.Package, versionstest.Manifest(p.installs), "", nil)
	return nil, nil
}

func (p *pc) install(from io.Reader) (string, error) {
	return install.New(p.places, p.run, func() time.Time { return now }).Install(p.t.Context(), from)
}

// left are the copies that are there still.
func (p *pc) left() []string {
	found, err := filepath.Glob(filepath.Join(p.places.Copies, "install-*"))
	require.NoError(p.t, err)
	return found
}

const content = "a package"

// release is a packages.json of the version, with content for each
// format.
func release(version string) versions.Packages {
	sum := sha256.Sum256([]byte(content))
	r := versions.Packages{Product: "garam", System: "linux", Architecture: "amd64", Version: version}
	for _, format := range []string{versions.Deb, versions.RPM, versions.Arch} {
		r.Packages = append(r.Packages, versions.Package{
			Format:  format,
			Archive: versions.Archive{Name: "garam." + format, Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:])},
		})
	}
	return r
}

func (p *pc) hand(r versions.Packages, key *openpgp.Entity, content string) io.Reader {
	p.t.Helper()
	raw, err := json.Marshal(r)
	require.NoError(p.t, err)
	var out bytes.Buffer
	require.NoError(p.t, versions.Handed{Statement: raw, Signatures: versionstest.Sign(p.t, key, raw, now.Add(-time.Minute))}.Write(&out))
	out.WriteString(content)
	return &out
}

func TestInstall_HandsACopyToTheManagerThatInstalledGaram(t *testing.T) {
	for knows, want := range map[string]string{"dpkg-query": "apt-get garam.deb", "rpm": "dnf garam.rpm", "pacman": "pacman garam.arch"} {
		t.Run(knows, func(t *testing.T) {
			p := newPC(t)
			p.knows = knows
			switch knows {
			case "rpm":
				p.says = "name = garam\narch = x86_64\n"
			case "pacman":
				p.says = "# made by nfpm\npkgname = garam\npkgbase = garam\narch = x86_64\ndepend = git\n"
			}
			require.NoError(t, os.Mkdir(filepath.Join(p.places.Copies, "install-left"), 0o700))
			got, err := p.install(p.hand(release("1.1.0"), p.key, content))
			require.NoError(t, err)
			assert.Equal(t, "1.1.0", got)
			assert.Equal(t, []string{want}, p.ran)
			assert.Equal(t, content, string(p.copied))
			assert.Empty(t, p.left())
		})
	}
}

func TestInstall_Refuses(t *testing.T) {
	of := func(change func(*versions.Packages)) func(*pc) io.Reader {
		return func(p *pc) io.Reader {
			r := release("1.1.0")
			change(&r)
			return p.hand(r, p.key, content)
		}
	}
	good := of(func(*versions.Packages) {})
	tests := []struct {
		name string
		from func(*pc) io.Reader
		pc   func(*pc)
		want error
	}{
		{name: "a PC with updates in the app off", from: good, want: install.ErrOff, pc: func(p *pc) {
			require.NoError(p.t, os.WriteFile(p.places.Conf, []byte("in-app-updates = off\n"), 0o600))
		}},
		{name: "a PC whose garam no package manager installed", from: good, want: install.ErrNoManager, pc: func(p *pc) { p.knows = "" }},
		{name: "another key", want: versions.ErrSignature, from: func(p *pc) io.Reader {
			return p.hand(release("1.1.0"), versionstest.Key(p.t, now.Add(-time.Hour), 0), content)
		}},
		{name: "the update.json of a version", want: versions.ErrPackages, from: func(p *pc) io.Reader {
			raw, err := json.Marshal(versionstest.Manifest("1.1.0"))
			require.NoError(p.t, err)
			var out bytes.Buffer
			require.NoError(p.t, versions.Handed{Statement: raw, Signatures: versionstest.Sign(p.t, p.key, raw, now)}.Write(&out))
			return &out
		}},
		{name: "an older version", want: install.ErrNotNewer, from: of(func(r *versions.Packages) { r.Version = "0.9.0" })},
		{name: "the version installed", want: install.ErrNotNewer, from: of(func(r *versions.Packages) { r.Version = "1.0.0" })},
		{name: "another architecture", want: versions.ErrPackages, from: of(func(r *versions.Packages) { r.Architecture = "arm64" })},
		{name: "another product", want: versions.ErrPackages, from: of(func(r *versions.Packages) { r.Product = "other" })},
		{name: "a name with a path", want: versions.ErrPackages, from: of(func(r *versions.Packages) { r.Packages[0].Name = "../garam.deb" })},
		{name: "a release without this format", want: versions.ErrPackages, from: of(func(r *versions.Packages) { r.Packages = r.Packages[1:] })},
		{name: "a changed package", want: install.ErrPackage, from: func(p *pc) io.Reader { return p.hand(release("1.1.0"), p.key, "b package") }},
		{name: "a package cut short", want: install.ErrPackage, from: func(p *pc) io.Reader { return p.hand(release("1.1.0"), p.key, "a pack") }},
		{name: "a package with more after it", want: install.ErrPackage, from: func(p *pc) io.Reader { return p.hand(release("1.1.0"), p.key, content+"!") }},
		{name: "a package of another name", from: good, want: install.ErrPackage, pc: func(p *pc) { p.says = "name = other\narch = amd64\n" }},
		{name: "a package for another architecture", from: good, want: install.ErrPackage, pc: func(p *pc) { p.says = "name = garam\narch = arm64\n" }},
		{name: "a package that names itself twice", from: good, want: install.ErrPackage, pc: func(p *pc) { p.says = "name = garam\nname = other\narch = amd64\n" }},
		{name: "nothing handed", want: versions.ErrPackages, from: func(*pc) io.Reader { return strings.NewReader("") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newPC(t)
			if tt.pc != nil {
				tt.pc(p)
			}
			_, err := p.install(tt.from(p))
			require.ErrorIs(t, err, tt.want)
			assert.Empty(t, p.ran)
			assert.Empty(t, p.left())
		})
	}
}

func TestInstall_CopiesIntoNoFolderThatOthersWrite(t *testing.T) {
	p := newPC(t)
	require.NoError(t, os.Chmod(p.places.Copies, 0o777)) //nolint:gosec // what is refused
	_, err := p.install(p.hand(release("1.1.0"), p.key, content))
	require.ErrorContains(t, err, "others can write")
	assert.Empty(t, p.ran)
}

// Two people can press the button at once.
func TestInstall_WaitsForAnother(t *testing.T) {
	p := newPC(t)
	older := p.hand(release("1.0.5"), p.key, content)
	second := make(chan error, 1)
	p.during = func() {
		p.during = nil
		go func() {
			_, err := p.install(older)
			second <- err
		}()
		select {
		case err := <-second:
			t.Errorf("the second did not wait: %v", err)
		case <-time.After(100 * time.Millisecond):
		}
	}
	_, err := p.install(p.hand(release("1.1.0"), p.key, content))
	require.NoError(t, err)
	require.ErrorIs(t, <-second, install.ErrNotNewer)
	assert.Equal(t, []string{"apt-get garam.deb"}, p.ran)
}

// An app that hands a package and never ends it holds nobody else up.
func TestInstall_WaitsForAPackageOnlySoLong(t *testing.T) {
	t.Cleanup(install.CopyWithin(100 * time.Millisecond))
	p := newPC(t)
	hangs, app := io.Pipe()
	t.Cleanup(func() { _ = app.Close() })
	_, err := p.install(io.MultiReader(p.hand(release("1.1.0"), p.key, content[:3]), hangs))
	require.ErrorIs(t, err, install.ErrPackage)
	assert.Empty(t, p.ran)
	_, err = p.install(p.hand(release("1.1.0"), p.key, content))
	require.NoError(t, err)
}

func TestInstall_SaysWhereThePackageManagerInstalledNothing(t *testing.T) {
	p := newPC(t)
	p.installs = ""
	_, err := p.install(p.hand(release("1.1.0"), p.key, content))
	require.ErrorContains(t, err, "the lock is held")
	p.installs = "1.0.0"
	_, err = p.install(p.hand(release("1.1.0"), p.key, content))
	require.ErrorContains(t, err, "left 1.0.0 installed")
}
