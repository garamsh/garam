package engines_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/garamsh/garam/bot/internal/engines"
	"github.com/garamsh/garam/bot/pkg/pinfetch"
)

func sha(body []byte) string {
	sum := sha256.Sum256(body)
	return "sha256:" + hex.EncodeToString(sum[:])
}

type member struct {
	name, body, link string
	mode             int64
}

func tarball(t *testing.T, members ...member) []byte {
	t.Helper()
	var out bytes.Buffer
	compressed := gzip.NewWriter(&out)
	archive := tar.NewWriter(compressed)
	for _, m := range members {
		header := &tar.Header{Name: m.name, Mode: m.mode, Size: int64(len(m.body)), Typeflag: tar.TypeReg}
		if strings.HasSuffix(m.name, "/") {
			header.Typeflag = tar.TypeDir
		}
		if m.link != "" {
			header.Typeflag, header.Linkname, header.Size = tar.TypeSymlink, m.link, 0
		}
		if err := archive.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write([]byte(m.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(archive.Close(), compressed.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func zstded(t *testing.T, body string) []byte {
	t.Helper()
	encoder, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	return encoder.EncodeAll([]byte(body), nil)
}

// maker serves files by path, as the makers' addresses do.
type maker struct {
	files map[string][]byte
	// stall holds a file's answer after its first byte until the caller
	// goes away.
	stall bool
	url   string
	asked []string
}

func newMaker(t *testing.T) *maker {
	t.Helper()
	m := &maker{files: map[string][]byte{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.asked = append(m.asked, r.URL.Path)
		body, ok := m.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if m.stall {
			_, _ = w.Write(body[:1])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	m.url = server.URL
	return m
}

func (m *maker) piece(path string, body []byte, p engines.Piece) engines.Piece {
	m.files[path] = body
	p.URL, p.Size, p.Digest = m.url+path, int64(len(body)), sha(body)
	return p
}

// of makes a list of one engine of version with pieces, whose program is
// "tool".
func of(version string, pieces ...engines.Piece) engines.List {
	return engines.List{Engines: []engines.Engine{{
		Name: "claude-code", Version: version, Maker: "A maker", License: "MIT", Terms: "https://example.test/terms",
		Programs:  map[string]string{"claude": "bin/tool"},
		Platforms: map[string][]engines.Piece{"arm64": pieces},
	}}}
}

func (m *maker) plain(version, body string) engines.List {
	return of(version, m.piece("/"+version, []byte(body), engines.Piece{Unpack: engines.UnpackFile, To: "bin/tool"}))
}

func manager(dir string, list engines.List, inUse func(string, string) bool) *engines.Manager {
	return engines.New(engines.Options{Dir: dir, List: list, Arch: "arm64", InUse: inUse})
}

// files answers what dir holds, each file with its mode and content.
func files(t *testing.T, dir string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if filepath.Base(name) == ".engine.json" {
			return err
		}
		found = append(found, fmt.Sprintf("%s %o %s", name, info.Mode().Perm(), body))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// An engine of several pieces of each kind is put together in one folder.
func TestInstallPutsEveryPieceInPlace(t *testing.T) {
	m := newMaker(t)
	archive := tarball(t,
		member{name: "pkg/", mode: 0o755},
		member{name: "pkg/run", body: "runs", mode: 0o755},
		member{name: "pkg/lib/data", body: "data", mode: 0o644},
		member{name: "skipped", body: "no", mode: 0o644},
		member{name: "skipped-link", link: "/etc/passwd"},
	)
	list := of("1.0",
		m.piece("/tool.zst", zstded(t, "the tool"), engines.Piece{
			Unpack: engines.UnpackZstd, To: "bin/tool", UnpackedSize: 8, UnpackedDigest: sha([]byte("the tool")),
		}),
		m.piece("/pkg.tgz", archive, engines.Piece{Unpack: engines.UnpackTarGz, From: "pkg/", To: "modules/pkg/", UnpackedSize: 8}),
		m.piece("/notes", []byte("notes"), engines.Piece{Unpack: engines.UnpackFile, To: "notes"}),
	)
	dir := t.TempDir()
	var told []int64
	sut := manager(dir, list, nil)
	if err := sut.Install(t.Context(), "claude-code", func(n int64) { told = append(told, n) }); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"claude-code/1.0/bin/tool 700 the tool",
		"claude-code/1.0/modules/pkg/lib/data 600 data",
		"claude-code/1.0/modules/pkg/run 700 runs",
		"claude-code/1.0/notes 600 notes",
	}
	if got := files(t, dir); !slices.Equal(got, want) {
		t.Fatalf("the folder holds %q", got)
	}
	total := list.Engines[0].Download("arm64")
	if len(told) == 0 || told[len(told)-1] != total || !slices.IsSorted(told) {
		t.Fatalf("told %v of %d", told, total)
	}
	held, ok := sut.Installed("claude-code")
	if !ok || held.Version != "1.0" || held.Programs["claude"] != filepath.Join(dir, "claude-code", "1.0", "bin", "tool") {
		t.Fatalf("Installed = %+v, %t", held, ok)
	}
	// A version that is there is not fetched again.
	asked := len(m.asked)
	if err := sut.Install(t.Context(), "claude-code", nil); err != nil || len(m.asked) != asked {
		t.Fatalf("Install again = %v, after %d requests", err, len(m.asked)-asked)
	}
}

// Nothing of a file that is not the one the list names is left to run.
func TestInstallRefuses(t *testing.T) {
	tool := member{name: "tool", body: "tool", mode: 0o755}
	archived := func(m *maker, t *testing.T, size int64, members ...member) engines.Piece {
		return m.piece("/a", tarball(t, members...), engines.Piece{
			Unpack: engines.UnpackTarGz, From: "tool", To: "bin/tool", UnpackedSize: size,
		})
	}
	packed := func(m *maker, t *testing.T, size int64, digest string) engines.Piece {
		return m.piece("/z", zstded(t, "tool"), engines.Piece{
			Unpack: engines.UnpackZstd, To: "bin/tool", UnpackedSize: size, UnpackedDigest: digest,
		})
	}
	plain := func(m *maker) engines.Piece {
		return m.piece("/f", []byte("tool"), engines.Piece{Unpack: engines.UnpackFile, To: "bin/tool"})
	}
	for name, tc := range map[string]struct {
		pieces func(*maker, *testing.T) []engines.Piece
		want   string
	}{
		"another file than listed": {func(m *maker, _ *testing.T) []engines.Piece {
			p := plain(m)
			m.files["/f"] = []byte("evil")
			return []engines.Piece{p}
		}, engines.ReasonUnverified},
		"a shorter file than listed": {func(m *maker, t *testing.T) []engines.Piece {
			p := packed(m, t, 4, sha([]byte("tool")))
			p.Size++
			return []engines.Piece{p}
		}, engines.ReasonUnverified},
		"an address that answers no file": {func(m *maker, _ *testing.T) []engines.Piece {
			p := plain(m)
			delete(m.files, "/f")
			return []engines.Piece{p}
		}, engines.ReasonNetwork},
		"one bad piece of several": {func(m *maker, _ *testing.T) []engines.Piece {
			p := m.piece("/second", []byte("more"), engines.Piece{Unpack: engines.UnpackFile, To: "more"})
			m.files["/second"] = []byte("evil")
			return []engines.Piece{plain(m), p}
		}, engines.ReasonUnverified},
		"a decompressed file that is another": {func(m *maker, t *testing.T) []engines.Piece {
			return []engines.Piece{packed(m, t, 4, sha([]byte("evil")))}
		}, engines.ReasonUnverified},
		"a decompressed file that is larger": {func(m *maker, t *testing.T) []engines.Piece {
			return []engines.Piece{packed(m, t, 3, sha([]byte("tool")))}
		}, engines.ReasonUnverified},
		"an archive that unpacks to more": {func(m *maker, t *testing.T) []engines.Piece {
			return []engines.Piece{archived(m, t, 3, tool)}
		}, engines.ReasonUnverified},
		"an archive without the member": {func(m *maker, t *testing.T) []engines.Piece {
			return []engines.Piece{archived(m, t, 4, member{name: "other", body: "tool"})}
		}, engines.ReasonUnverified},
		"a link for the program": {func(m *maker, t *testing.T) []engines.Piece {
			return []engines.Piece{archived(m, t, 4, member{name: "tool", link: "/bin/sh"})}
		}, engines.ReasonUnverified},
		"an archive that unpacks to less": {func(m *maker, t *testing.T) []engines.Piece {
			return []engines.Piece{archived(m, t, 5, tool)}
		}, engines.ReasonUnverified},
		"a link beside the files of a folder": {func(m *maker, t *testing.T) []engines.Piece {
			p := m.piece("/a", tarball(t, member{name: "d/tool", body: "tool", mode: 0o755},
				member{name: "d/link", link: "/etc/passwd"}),
				engines.Piece{Unpack: engines.UnpackTarGz, From: "d/", To: "bin/", UnpackedSize: 4})
			return []engines.Piece{p}
		}, engines.ReasonUnverified},
		"a name that leaves the folder": {func(m *maker, t *testing.T) []engines.Piece {
			return []engines.Piece{archived(m, t, 4, tool, member{name: "../out", body: "x"})}
		}, engines.ReasonUnverified},
		"the member twice": {func(m *maker, t *testing.T) []engines.Piece {
			return []engines.Piece{archived(m, t, 8, tool, tool)}
		}, engines.ReasonFailed},
		"no program among the files": {func(m *maker, _ *testing.T) []engines.Piece {
			return []engines.Piece{m.piece("/f", []byte("tool"), engines.Piece{Unpack: engines.UnpackFile, To: "else"})}
		}, engines.ReasonUnverified},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMaker(t)
			dir := t.TempDir()
			sut := manager(dir, of("1.0", tc.pieces(m, t)...), nil)
			err := sut.Install(t.Context(), "claude-code", nil)
			if err == nil || engines.Reason(err) != tc.want {
				t.Fatalf("Install = %v, want the reason %s", err, tc.want)
			}
			if _, ok := sut.Installed("claude-code"); ok {
				t.Fatal("it is installed")
			}
			if left := files(t, dir); len(left) != 0 {
				t.Fatalf("left %q", left)
			}
		})
	}
}

func TestReasonOfAFullDisk(t *testing.T) {
	for _, err := range []error{syscall.ENOSPC, syscall.EDQUOT} {
		if got := engines.Reason(fmt.Errorf("write: %w", err)); got != engines.ReasonNoSpace {
			t.Errorf("Reason(%v) = %s", err, got)
		}
	}
}

func TestInstallStopsWhenCancelled(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	sut := manager(dir, m.plain("1.0", "the tool"), nil)
	m.stall = true
	ctx, cancel := context.WithCancel(t.Context())
	err := sut.Install(ctx, "claude-code", func(int64) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Install = %v", err)
	}
	if left := files(t, dir); len(left) != 0 {
		t.Fatalf("left %q", left)
	}
}

func TestLookupKnowsTheArchitecture(t *testing.T) {
	m := newMaker(t)
	list := m.plain("1.0", "tool")
	sut := engines.New(engines.Options{Dir: t.TempDir(), List: list, Arch: "riscv64"})
	if err := sut.Install(t.Context(), "claude-code", nil); !errors.Is(err, engines.ErrNoEngine) {
		t.Fatalf("Install = %v", err)
	}
	if got := sut.Engines(); len(got) != 0 {
		t.Fatalf("Engines = %v", got)
	}
}

// A later release of garam brings the later version of an engine a person
// asked for, and of no other; one that cannot be had leaves the old.
func TestUpdate(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	if err := manager(dir, m.plain("1.0", "old"), nil).Update(t.Context()); err != nil || len(m.asked) != 0 {
		t.Fatalf("Update of nothing = %v after %v", err, m.asked)
	}
	if err := manager(dir, m.plain("1.0", "old"), nil).Install(t.Context(), "claude-code", nil); err != nil {
		t.Fatal(err)
	}
	later := m.plain("2.0", "new")
	delete(m.files, "/2.0")
	sut := manager(dir, later, nil)
	if err := sut.Update(t.Context()); !errors.Is(err, pinfetch.ErrFetch) {
		t.Fatalf("Update = %v", err)
	}
	if held, ok := sut.Installed("claude-code"); !ok || held.Version != "1.0" {
		t.Fatalf("Installed after a failed update = %+v, %t", held, ok)
	}
	m.files["/2.0"] = []byte("new")
	if err := sut.Update(t.Context()); err != nil {
		t.Fatal(err)
	}
	if held, ok := sut.Installed("claude-code"); !ok || held.Version != "2.0" {
		t.Fatalf("Installed after an update = %+v, %t", held, ok)
	}
}

func TestPruneKeepsWhatRuns(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	for _, version := range []string{"1.0", "2.0", "3.0"} {
		if err := manager(dir, m.plain(version, version), nil).Install(t.Context(), "claude-code", nil); err != nil {
			t.Fatal(err)
		}
	}
	sut := manager(dir, m.plain("3.0", "3.0"), func(engine, version string) bool {
		return engine == "claude-code" && version == "1.0"
	})
	if err := sut.Prune(); err != nil {
		t.Fatal(err)
	}
	want := []string{"claude-code/1.0/bin/tool 700 1.0", "claude-code/3.0/bin/tool 700 3.0"}
	if got := files(t, dir); !slices.Equal(got, want) {
		t.Fatalf("left %q", got)
	}
}

func TestParseRefuses(t *testing.T) {
	m := newMaker(t)
	good := func() engines.Engine { return m.plain("1.0", "tool").Engines[0] }
	for name, change := range map[string]func(*engines.Engine){
		"no terms":                  func(e *engines.Engine) { e.Terms = "" },
		"no maker":                  func(e *engines.Engine) { e.Maker = "" },
		"a name that is a path":     func(e *engines.Engine) { e.Name = "../x" },
		"a version that is a path":  func(e *engines.Engine) { e.Version = ".." },
		"a program outside":         func(e *engines.Engine) { e.Programs["claude"] = "../../bin/sh" },
		"a piece put outside":       func(e *engines.Engine) { e.Platforms["arm64"][0].To = "/usr/bin/claude" },
		"a piece with no digest":    func(e *engines.Engine) { e.Platforms["arm64"][0].Digest = "" },
		"a piece with no size":      func(e *engines.Engine) { e.Platforms["arm64"][0].Size = 0 },
		"an unknown way to unpack":  func(e *engines.Engine) { e.Platforms["arm64"][0].Unpack = "sh" },
		"zstd with no digest of it": func(e *engines.Engine) { e.Platforms["arm64"][0].Unpack = engines.UnpackZstd },
		"an archive with no member": func(e *engines.Engine) { e.Platforms["arm64"][0].Unpack = engines.UnpackTarGz },
	} {
		e := good()
		change(&e)
		data, err := json.Marshal(engines.List{Engines: []engines.Engine{e}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := engines.Parse(data); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for name, data := range map[string]string{
		"an unknown field": `{"engines":[],"more":1}`,
		"two documents":    `{"engines":[]}{}`,
	} {
		if _, err := engines.Parse([]byte(data)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The list this program is built with is one it accepts, names both
// architectures of a Mac's Linux for each engine, and fetches each file
// from its maker over TLS.
func TestEmbedded(t *testing.T) {
	list, err := engines.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range list.Engines {
		names = append(names, e.Name)
		for _, arch := range []string{"arm64", "amd64"} {
			if len(e.Platforms[arch]) == 0 {
				t.Errorf("%s has no file for %s", e.Name, arch)
			}
			for _, p := range e.Platforms[arch] {
				if !strings.HasPrefix(p.URL, "https://downloads.claude.ai/claude-code-releases/"+e.Version+"/") &&
					!strings.HasPrefix(p.URL, "https://github.com/anomalyco/opencode/releases/download/v"+e.Version+"/") {
					t.Errorf("%s is fetched from %s", e.Name, p.URL)
				}
			}
			if e.Disk(arch) <= e.Download(arch) {
				t.Errorf("%s: the disk it takes is not more than what is fetched", e.Name)
			}
		}
	}
	if !slices.Equal(names, []string{"claude-code", "opencode"}) {
		t.Errorf("the list names %v", names)
	}
}

func TestAnArchiveIsBoundedAsItIsRead(t *testing.T) {
	m := newMaker(t)
	p := m.piece("/a", tarball(t, member{name: "d/one", body: "four"}, member{name: "d/two", body: "four"}),
		engines.Piece{Unpack: engines.UnpackTarGz, From: "d/", To: "bin/", UnpackedSize: 4})
	err := manager(t.TempDir(), of("1.0", p), nil).Install(t.Context(), "claude-code", nil)
	if !errors.Is(err, pinfetch.ErrUnverified) || !strings.Contains(err.Error(), "more than 4 bytes") {
		t.Fatalf("Install = %v", err)
	}
}
