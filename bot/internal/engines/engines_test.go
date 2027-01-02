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
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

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
	// hold, where it is set, keeps a file's answer after its first byte
	// until it is closed.
	hold  chan struct{}
	url   string
	asked []string
}

func newMaker(t *testing.T) *maker {
	t.Helper()
	m := &maker{files: map[string][]byte{}}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		if m.hold != nil {
			_, _ = w.Write(body[:1])
			w.(http.Flusher).Flush()
			<-m.hold
			body = body[1:]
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

func manager(dir string, list engines.List) *engines.Manager {
	return engines.New(engines.Options{Dir: dir, List: list, Arch: "arm64", Client: trusting()})
}

// trusting is a client that trusts the certificate of every maker here.
var trusting = sync.OnceValue(func() *http.Client {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	return server.Client()
})

// digest is the end of a folder's name that the files of an engine give it.
var digest = regexp.MustCompile(`-[0-9a-f]{12}/`)

// files answers what dir holds, each file with its mode and content, and
// each engine's folder by its version alone.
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
		found = append(found, fmt.Sprintf("%s %o %s", digest.ReplaceAllString(name, "/"), info.Mode().Perm(), body))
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
	sut := manager(dir, list)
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
	if !ok || held.Version != "1.0" || held.Programs["claude"] != filepath.Join(held.Dir, "bin", "tool") {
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
		}, engines.ReasonRefused},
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
			sut := manager(dir, of("1.0", tc.pieces(m, t)...))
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
	sut := manager(dir, m.plain("1.0", "the tool"))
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
	sut := engines.New(engines.Options{Dir: t.TempDir(), List: list, Arch: "riscv64", Client: trusting()})
	if err := sut.Install(t.Context(), "claude-code", nil); !errors.Is(err, engines.ErrNoEngine) {
		t.Fatalf("Install = %v", err)
	}
	if got := sut.Engines(); len(got) != 0 {
		t.Fatalf("Engines = %v", got)
	}
}

// A later release of garam brings the later version of an engine a person
// asked for, and of no other; one that cannot be had leaves the old.
func TestOutdated(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	if got := manager(dir, m.plain("1.0", "old")).Outdated(); len(got) != 0 {
		t.Fatalf("Outdated of nothing = %v", got)
	}
	install(t, manager(dir, m.plain("1.0", "old")))
	if got := manager(dir, m.plain("1.0", "old")).Outdated(); len(got) != 0 {
		t.Fatalf("Outdated of the listed version = %v", got)
	}
	later := m.plain("2.0", "new")
	delete(m.files, "/2.0")
	sut := manager(dir, later)
	if got := sut.Outdated(); !slices.Equal(got, []string{"claude-code"}) {
		t.Fatalf("Outdated = %v", got)
	}
	if err := sut.Install(t.Context(), "claude-code", nil); !errors.Is(err, pinfetch.ErrFetch) {
		t.Fatalf("Install = %v", err)
	}
	if held, ok := sut.Installed("claude-code"); !ok || held.Version != "1.0" {
		t.Fatalf("Installed after a failed update = %+v, %t", held, ok)
	}
	m.files["/2.0"] = []byte("new")
	if held := install(t, sut); held.Version != "2.0" {
		t.Fatalf("Installed after an update = %+v", held)
	}
}

// A folder a program's path was handed out of is left, and no other but the
// one that runs.
func TestPruneKeepsWhatWasHandedOut(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	install(t, manager(dir, m.plain("1.0", "1.0")))
	sut := manager(dir, m.plain("3.0", "3.0"))
	handed, _ := sut.Program("claude")
	install(t, manager(dir, m.plain("2.0", "2.0")))
	install(t, sut)
	if err := sut.Prune(t.Context(), "claude-code", nil); err != nil {
		t.Fatal(err)
	}
	want := []string{"claude-code/1.0/bin/tool 700 1.0", "claude-code/3.0/bin/tool 700 3.0"}
	if got := files(t, dir); !slices.Equal(got, want) {
		t.Fatalf("left %q", got)
	}
	if body, err := os.ReadFile(handed); err != nil || string(body) != "1.0" {
		t.Fatalf("what was handed out holds %q, %v", body, err)
	}
	if got, _ := sut.Program("opencode"); got != "" {
		t.Fatalf("Program of an engine that is not there = %q", got)
	}
}

// Past its Grace, a folder is kept for what a run was given of it and for nothing else.
func TestPruneKeepsWhatARunWasGiven(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	list := m.plain("1.0", "1.0")
	install(t, manager(dir, list))
	sut := engines.New(engines.Options{Dir: dir, List: m.plain("2.0", "2.0"), Arch: "arm64", Client: trusting(), Grace: time.Nanosecond})
	handed, _ := sut.Program("claude")
	install(t, sut)
	if err := sut.Prune(t.Context(), "claude-code", []string{handed}); err != nil {
		t.Fatal(err)
	}
	if got := files(t, dir); len(got) != 2 {
		t.Fatalf("left %q while a run goes on", got)
	}
	if err := sut.Prune(t.Context(), "claude-code", nil); err != nil {
		t.Fatal(err)
	}
	if got := files(t, dir); !slices.Equal(got, []string{"claude-code/2.0/bin/tool 700 2.0"}) {
		t.Fatalf("left %q", got)
	}
}

// A record that names no program is of nothing that runs: the engine is not there, and is fetched again.
func TestARecordWithNoProgramsIsNotInstalled(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	sut := manager(dir, m.plain("1.0", "tool"))
	held := install(t, sut)
	record := filepath.Join(held.Dir, ".engine.json")
	data, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	delete(fields, "programs")
	if data, err = json.Marshal(fields); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if found, ok := sut.Installed("claude-code"); ok {
		t.Fatalf("Installed = %+v", found)
	}
	if again := install(t, sut); again.Programs["claude"] == "" {
		t.Fatalf("Installed again = %+v", again)
	}
}

// A script is answered with the file that runs it, which is no program of
// the engine's, and is not there without it.
func TestAScriptComesWithWhatRunsIt(t *testing.T) {
	m := newMaker(t)
	list := m.plain("1.0", "script")
	list.Engines[0].Platforms["arm64"] = append(list.Engines[0].Platforms["arm64"],
		m.piece("/runner", []byte("runner"), engines.Piece{Unpack: engines.UnpackFile, To: "bin/runner"}))
	list.Engines[0].RunsWith = map[string]string{"claude": "bin/runner"}
	sut := manager(t.TempDir(), list)
	install(t, sut)
	file, runner := sut.Program("claude")
	for path, want := range map[string]string{file: "script", runner: "runner"} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("%q: %v, %v", path, info, err)
		}
		if body, err := os.ReadFile(path); err != nil || string(body) != want {
			t.Fatalf("%q holds %q, %v", path, body, err)
		}
	}
	if err := os.Truncate(runner, 1); err != nil {
		t.Fatal(err)
	}
	if file, runner := sut.Program("claude"); file != "" || runner != "" {
		t.Fatalf("a script whose runner is cut short is there: %q, %q", file, runner)
	}
}

func TestParseRefuses(t *testing.T) {
	m := newMaker(t)
	good := func() engines.Engine { return m.plain("1.0", "tool").Engines[0] }
	for name, change := range map[string]func(*engines.Engine){
		"no terms":                 func(e *engines.Engine) { e.Terms = "" },
		"no maker":                 func(e *engines.Engine) { e.Maker = "" },
		"a name that is a path":    func(e *engines.Engine) { e.Name = "../x" },
		"a version that is a path": func(e *engines.Engine) { e.Version = ".." },
		"a program outside":        func(e *engines.Engine) { e.Programs["claude"] = "../../bin/sh" },
		"a runner outside":         func(e *engines.Engine) { e.RunsWith = map[string]string{"claude": "../node"} },
		"a runner of no program":   func(e *engines.Engine) { e.RunsWith = map[string]string{"other": "node"} },
		"a piece put outside":      func(e *engines.Engine) { e.Platforms["arm64"][0].To = "/usr/bin/claude" },
		"a piece with no digest":   func(e *engines.Engine) { e.Platforms["arm64"][0].Digest = "" },
		"a piece fetched without TLS": func(e *engines.Engine) {
			e.Platforms["arm64"][0].URL = strings.Replace(e.Platforms["arm64"][0].URL, "https://", "http://", 1)
		},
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
				if !slices.ContainsFunc(makersOf(e), func(from string) bool { return strings.HasPrefix(p.URL, from) }) {
					t.Errorf("%s is fetched from %s", e.Name, p.URL)
				}
			}
			for name, path := range e.Programs {
				if !slices.ContainsFunc(e.Platforms[arch], func(p engines.Piece) bool { return p.To == path }) {
					t.Errorf("%s has no file for %s on %s", e.Name, name, arch)
				}
			}
			if e.Name == "codex" && e.Programs["codex-code-mode-host"] == "" {
				t.Error("codex is listed without the program it runs tools in")
			}
			if e.Disk(arch) <= e.Download(arch) {
				t.Errorf("%s: the disk it takes is not more than what is fetched", e.Name)
			}
		}
	}
	if !slices.Equal(names, []string{"claude-code", "codex", "opencode"}) {
		t.Errorf("the list names %v", names)
	}
}

// makersOf are the addresses the files of a listed engine are under.
func makersOf(e engines.Engine) []string {
	switch e.Name {
	case "claude-code":
		return []string{"https://downloads.claude.ai/claude-code-releases/" + e.Version + "/"}
	case "codex":
		return []string{
			"https://github.com/openai/codex/releases/download/rust-v" + e.Version + "/",
			"https://registry.npmjs.org/@agentclientprotocol/codex-acp/-/",
			"https://nodejs.org/dist/",
		}
	case "opencode":
		return []string{"https://github.com/anomalyco/opencode/releases/download/v" + e.Version + "/"}
	}
	return nil
}

func TestAnArchiveIsBoundedAsItIsRead(t *testing.T) {
	m := newMaker(t)
	p := m.piece("/a", tarball(t, member{name: "d/one", body: "four"}, member{name: "d/two", body: "four"}),
		engines.Piece{Unpack: engines.UnpackTarGz, From: "d/", To: "bin/", UnpackedSize: 4})
	err := manager(t.TempDir(), of("1.0", p)).Install(t.Context(), "claude-code", nil)
	if !errors.Is(err, pinfetch.ErrUnverified) || !strings.Contains(err.Error(), "more than 4 bytes") {
		t.Fatalf("Install = %v", err)
	}
}

// A later list that names a program more for the same files finds the folder short of it, so the engine
// is not there and is fetched again.
func TestAFolderWithoutAProgramTheListNamesIsNotInstalled(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	list := m.plain("1.0", "tool")
	install(t, manager(dir, list))

	list.Engines[0].Programs = maps.Clone(list.Engines[0].Programs)
	list.Engines[0].Programs["host"] = "bin/host"
	if found, ok := manager(dir, list).Installed("claude-code"); ok {
		t.Fatalf("Installed = %+v", found)
	}
}

func install(t *testing.T, sut *engines.Manager) engines.Installed {
	t.Helper()
	if err := sut.Install(t.Context(), "claude-code", nil); err != nil {
		t.Fatal(err)
	}
	found, ok := sut.Installed("claude-code")
	if !ok {
		t.Fatal("it is not installed")
	}
	return found
}

// A program cut short, as a power loss leaves one, is not counted and is
// fetched again.
func TestAProgramCutShortIsFetchedAgain(t *testing.T) {
	m := newMaker(t)
	sut := manager(t.TempDir(), m.plain("1.0", "the tool"))
	program := install(t, sut).Programs["claude"]
	if err := os.Truncate(program, 3); err != nil {
		t.Fatal(err)
	}
	if found, ok := sut.Installed("claude-code"); ok {
		t.Fatalf("Installed = %+v", found)
	}
	install(t, sut)
	if body, err := os.ReadFile(program); err != nil || string(body) != "the tool" {
		t.Fatalf("the program holds %q, %v", body, err)
	}
}

// Files that change under one version are fetched into a folder of their
// own, beside the one a Bot may be running.
func TestOtherFilesOfTheSameVersion(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	first := install(t, manager(dir, m.plain("1.0", "first")))
	list := of("1.0", m.piece("/again", []byte("second"), engines.Piece{Unpack: engines.UnpackFile, To: "bin/tool"}))
	sut := manager(dir, list)
	if got := sut.Outdated(); !slices.Equal(got, []string{"claude-code"}) {
		t.Fatalf("Outdated = %v", got)
	}
	second := install(t, sut)
	if second.Version != "1.0" || second.Dir == first.Dir {
		t.Fatalf("Installed = %+v", second)
	}
	for file, want := range map[string]string{first.Programs["claude"]: "first", second.Programs["claude"]: "second"} {
		if body, err := os.ReadFile(file); err != nil || string(body) != want {
			t.Errorf("%s holds %q, %v", file, body, err)
		}
	}
}

// What a killed run left is removed by the next asking.
func TestInstallSweepsWhatAKilledRunLeft(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	sut := manager(dir, m.plain("1.0", "tool"))
	install(t, sut)
	engine := filepath.Join(dir, "claude-code")
	for _, left := range []string{".unpack-1/a", ".download-1", ".old-1/old/a", "kept/a"} {
		file := filepath.Join(engine, left)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	install(t, sut)
	want := []string{"claude-code/1.0/bin/tool 700 tool", "claude-code/kept/a 600 x"}
	if got := files(t, dir); !slices.Equal(got, want) {
		t.Fatalf("the folder holds %q", got)
	}
}

// stalled starts fetching sut's engine from a maker that sends one byte and
// no more, and answers once that byte is there.
func stalled(t *testing.T, m *maker, sut *engines.Manager) {
	t.Helper()
	m.stall = true
	ctx, cancel := context.WithCancel(t.Context())
	started, done := make(chan struct{}), make(chan struct{})
	var once sync.Once
	go func() {
		defer close(done)
		_ = sut.Install(ctx, "claude-code", func(int64) { once.Do(func() { close(started) }) })
	}()
	t.Cleanup(func() { cancel(); <-done })
	<-started
}

// One waiting for an engine another is fetching gives up when asked to.
func TestWaitingForAnEngineCanBeCancelled(t *testing.T) {
	m := newMaker(t)
	sut := manager(t.TempDir(), m.plain("1.0", "the tool"))
	stalled(t, m, sut)
	for name, wait := range map[string]func(context.Context) error{
		"an install": func(ctx context.Context) error { return sut.Install(ctx, "claude-code", nil) },
		"a prune":    func(ctx context.Context) error { return sut.Prune(ctx, "claude-code", nil) },
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		answer := make(chan error, 1)
		go func() { answer <- wait(ctx) }()
		select {
		case err := <-answer:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("%s = %v", name, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s is still waiting", name)
		}
		cancel()
	}
}

// A download that holds one engine holds no other.
func TestEachEngineHasItsOwnLock(t *testing.T) {
	m := newMaker(t)
	list := m.plain("1.0", "the tool")
	other := list.Engines[0]
	other.Name = "opencode"
	list.Engines = append(list.Engines, other)
	sut := manager(t.TempDir(), list)
	stalled(t, m, sut)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	// The maker still stalls, so this one gets its one byte and is
	// cancelled: what it must not do is wait for the other's lock.
	var got int64
	_ = sut.Install(ctx, "opencode", func(n int64) { got = n; cancel() })
	if got == 0 {
		t.Fatal("it waited for the other engine")
	}
}

// cancelledWhen is a context that reads as cancelled once at answers true,
// and that tells nobody waiting on it: what has no more to wait for must
// look for itself.
type cancelledWhen struct {
	context.Context
	at func() bool
}

func (c cancelledWhen) Err() error {
	if c.at() {
		return context.Canceled
	}
	return nil
}

// A download cancelled after its last file is unpacked installs nothing.
func TestCancelledBeforeItIsPutInPlace(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	sut := manager(dir, m.plain("1.0", "the tool"))
	ctx := cancelledWhen{context.Background(), func() bool {
		sealed, _ := filepath.Glob(filepath.Join(dir, "claude-code", ".unpack-*", ".engine.json"))
		return len(sealed) > 0
	}}
	if err := sut.Install(ctx, "claude-code", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("Install = %v", err)
	}
	if left := files(t, dir); len(left) != 0 {
		t.Fatalf("left %q", left)
	}
}

func TestDiskCountsAFileKeptAsItIsTwice(t *testing.T) {
	m := newMaker(t)
	if got := m.plain("1.0", "tool").Engines[0].Disk("arm64"); got != 8 {
		t.Fatalf("Disk = %d", got)
	}
}

// The Manager's client leaves https for no redirect, whatever client it
// was given.
func TestInstallFollowsNoRedirectOffTLS(t *testing.T) {
	m := newMaker(t)
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("tool"))
	}))
	defer plain.Close()
	list := m.plain("1.0", "tool")
	moved := httptest.NewTLSServer(http.RedirectHandler(plain.URL, http.StatusFound))
	defer moved.Close()
	list.Engines[0].Platforms["arm64"][0].URL = moved.URL
	err := manager(t.TempDir(), list).Install(t.Context(), "claude-code", nil)
	if !errors.Is(err, pinfetch.ErrFetch) {
		t.Fatalf("Install = %v", err)
	}
}

// A prune asked for while a later version is being fetched removes the
// earlier one and not the one that has just arrived.
func TestPruneDuringADownloadKeepsWhatArrives(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	install(t, manager(dir, m.plain("1.0", "old")))
	sut := manager(dir, m.plain("2.0", "new"))
	m.hold = make(chan struct{})
	started, fetched, pruned := make(chan struct{}), make(chan error, 1), make(chan error, 1)
	var once sync.Once
	go func() {
		fetched <- sut.Install(t.Context(), "claude-code", func(int64) { once.Do(func() { close(started) }) })
	}()
	<-started
	go func() { pruned <- sut.Prune(t.Context(), "claude-code", nil) }()
	// Nothing tells that the prune has reached the lock: it is given the
	// time to.
	time.Sleep(100 * time.Millisecond)
	close(m.hold)
	if err := errors.Join(<-fetched, <-pruned); err != nil {
		t.Fatal(err)
	}
	want := []string{"claude-code/2.0/bin/tool 700 new"}
	if got := files(t, dir); !slices.Equal(got, want) {
		t.Fatalf("left %q", got)
	}
}

// A record an earlier release wrote, with members this one does not know and
// without some it does, still says what runs; what the list names is then
// fetched beside it.
func TestARecordOfAnotherShapeStillRuns(t *testing.T) {
	m := newMaker(t)
	dir := t.TempDir()
	first := install(t, manager(dir, m.plain("1.0", "old")))
	record := `{"name":"claude-code","version":"1.0","programs":{"claude":"bin/tool"},"more":true,` +
		`"platforms":{"arm64":[{"address":"https://example.test/tool"}]}}`
	if err := os.WriteFile(filepath.Join(first.Dir, ".engine.json"), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	sut := manager(dir, m.plain("2.0", "new"))
	if held, ok := sut.Installed("claude-code"); !ok || held.Version != "1.0" || held.Dir != first.Dir {
		t.Fatalf("Installed = %+v, %t", held, ok)
	}
	if held := install(t, sut); held.Version != "2.0" {
		t.Fatalf("Installed after an update = %+v", held)
	}
}

// An address that was not reached is told from one that answered and
// gave no file.
func TestReason_TellsARefusalFromNoAnswer(t *testing.T) {
	for err, want := range map[error]string{
		pinfetch.ErrFetch:   engines.ReasonNetwork,
		pinfetch.ErrRefused: engines.ReasonRefused,
	} {
		if got := engines.Reason(err); got != want {
			t.Errorf("Reason(%v) = %q, want %q", err, got, want)
		}
	}
}
