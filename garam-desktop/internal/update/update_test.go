package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/versions"
	"github.com/garamsh/garam/lib/versions/versionstest"
)

var now = time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)

// entry is one member of an archive.
type entry struct {
	tar.Header
	content string
}

// world is a release storage and a PC on which 1.0.0 runs.
type world struct {
	t     *testing.T
	key   *openpgp.Entity
	pc    PC
	u     *Updater
	files map[string][]byte
	// answer, where set, answers the archive in place of the storage.
	answer http.HandlerFunc
	// answerPackage does the same for a package.
	answerPackage http.HandlerFunc
	asked         []string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	dir := t.TempDir()
	w := &world{t: t, key: versionstest.Key(t, now.Add(-240*time.Hour), 0), files: map[string][]byte{}}
	running := versionstest.Manifest("1.0.0")
	w.pc = PC{Folder: filepath.Join(dir, "versions"), Running: running, SystemPart: 1}
	keys := filepath.Join(dir, "keys.asc")
	versionstest.WriteKeys(t, keys, w.key)
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.asked = append(w.asked, r.URL.Path+" "+r.Header.Get("Range"))
		content, ok := w.files[r.URL.Path]
		switch {
		case !ok:
			http.NotFound(rw, r)
		case w.answer != nil && strings.HasSuffix(r.URL.Path, ".tar.gz"):
			w.answer(rw, r)
		case w.answerPackage != nil && strings.HasSuffix(r.URL.Path, ".deb"):
			w.answerPackage(rw, r)
		default:
			http.ServeContent(rw, r, "", now, bytes.NewReader(content))
		}
	}))
	t.Cleanup(server.Close)
	w.u = New(server.URL, keys)
	w.u.now = func() time.Time { return now }
	return w
}

// says is a program that answers `--version` as version.
func says(version string) string {
	return "#!/bin/sh\necho \"$(basename \"$0\") version " + version + "\"\n"
}

type change struct {
	manifest func(*versions.Manifest)
	entries  func([]entry) []entry
	body     string
	key      *openpgp.Entity
}

const archive = "garam-linux-amd64.tar.gz"

// release publishes a version with one thing changed.
func (w *world) release(version string, c change) {
	w.t.Helper()
	m := versionstest.Manifest(version)
	if c.manifest != nil {
		c.manifest(&m)
	}
	body := c.body
	if body == "" {
		body = says(version)
	}
	m = versionstest.Write(w.t, filepath.Join(w.t.TempDir(), "made"), m, body, nil)
	var entries []entry
	for _, f := range m.Files {
		entries = append(entries, entry{tar.Header{Name: f.Path, Typeflag: tar.TypeReg, Mode: 0o500, Size: f.Size}, body})
	}
	if c.entries != nil {
		entries = c.entries(entries)
	}
	var packed bytes.Buffer
	z := gzip.NewWriter(&packed)
	out := tar.NewWriter(z)
	for _, e := range entries {
		require.NoError(w.t, out.WriteHeader(&e.Header))
		_, err := out.Write([]byte(e.content))
		require.NoError(w.t, err)
	}
	require.NoError(w.t, out.Close())
	require.NoError(w.t, z.Close())
	sum := sha256.Sum256(packed.Bytes())
	if m.Archive == (versions.Archive{}) {
		m.Archive = versions.Archive{Name: archive, Size: int64(packed.Len()), SHA256: hex.EncodeToString(sum[:])}
	}
	if m.Archive.Size == 0 {
		m.Archive.Size = int64(packed.Len())
	}
	raw, err := json.Marshal(m)
	require.NoError(w.t, err)
	key := c.key
	if key == nil {
		key = w.key
	}
	at := "/" + version + "/"
	w.files[at+m.Archive.Name] = packed.Bytes()
	w.files[at+versions.ManifestName] = raw
	w.files[at+versions.SignatureName] = versionstest.Sign(w.t, key, raw, now.Add(-time.Hour))
}

func (w *world) bring(version string) error {
	_, err := w.u.Bring(w.t.Context(), w.pc, version)
	return err
}

// lies are the names in the folder of versions, but for the lock.
func (w *world) lies() []string {
	entries, _ := os.ReadDir(w.pc.Folder)
	names := []string{}
	for _, e := range entries {
		if e.Name() != ".lock" {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestBring_PutsAVersionWholeInItsPlace(t *testing.T) {
	w := newWorld(t)
	w.release("1.1.0", change{manifest: func(m *versions.Manifest) { m.Urgent = "a hole" }})
	got, err := w.u.Bring(t.Context(), w.pc, "1.1.0")
	require.NoError(t, err)
	assert.Equal(t, "1.1.0", got.Version)
	assert.Equal(t, "a hole", got.Urgent)
	assert.Equal(t, []string{"1.1.0"}, w.lies())
	// What the launcher holds it to at each start.
	_, err = versions.CheckFolder(filepath.Join(w.pc.Folder, "1.1.0"), "1.1.0", openpgp.EntityList{w.key})
	require.NoError(t, err)

	asked := len(w.asked)
	require.NoError(t, w.bring("1.1.0"))
	for _, path := range w.asked[asked:] {
		assert.NotContains(t, path, archive, "it is there already")
	}

	gateway := filepath.Join(w.pc.Folder, "1.1.0", versions.Gateway)
	require.NoError(t, os.Remove(gateway))
	require.NoError(t, w.bring("1.1.0"), "a damaged one is brought again")
	assert.FileExists(t, gateway)
}

func TestBring_RefusesAndLeavesWhatRunsAlone(t *testing.T) {
	expired := versionstest.Key(t, now.Add(-48*time.Hour), 47*time.Hour+30*time.Minute)
	other := versionstest.Key(t, now.Add(-48*time.Hour), 0)
	with := func(e ...entry) func([]entry) []entry {
		return func(all []entry) []entry { return append(all, e...) }
	}
	first := func(do func(*entry)) func([]entry) []entry {
		return func(all []entry) []entry { do(&all[0]); return all }
	}
	tests := []struct {
		name    string
		version string
		change  change
		pc      func(*PC)
		want    error
	}{
		{name: "one signed by another key", change: change{key: other}, want: ErrRefused},
		{name: "one signed by a key that expired", change: change{key: expired}, want: ErrKey},
		{name: "another product", change: change{manifest: func(m *versions.Manifest) { m.Product = "mvmd" }}, want: ErrRefused},
		{name: "another system", change: change{manifest: func(m *versions.Manifest) { m.System = "plan9" }}, want: ErrRefused},
		{name: "another architecture", change: change{manifest: func(m *versions.Manifest) { m.Architecture = "mips" }}, want: ErrRefused},
		{name: "another version than its address says", change: change{manifest: func(m *versions.Manifest) { m.Version = "1.2.0" }}, want: ErrRefused},
		{name: "the one that runs", version: "1.0.0", want: ErrRefused},
		{name: "one below", version: "0.9.0", want: ErrRefused},
		{name: "no version", version: "../1.1.0", want: ErrRefused},
		{name: "one that follows a later one", change: change{manifest: func(m *versions.Manifest) { m.Follows = "1.0.1" }}, want: ErrBetween},
		{name: "one whose app's data could not go back", change: change{manifest: func(m *versions.Manifest) { m.Data.App = versions.Form{OldestReader: 2, Writes: 2} }}, want: ErrBetween},
		{name: "one whose daemon's data could not go back", change: change{manifest: func(m *versions.Manifest) { m.Data.Daemon = versions.Form{OldestReader: 2, Writes: 2} }}, want: ErrBetween},
		{name: "one that does not take the runners over", change: change{manifest: func(m *versions.Manifest) { m.RunnerProtocols.Oldest, m.RunnerProtocols.Newest = 2, 3 }}, want: ErrBetween},
		{name: "one of a newer system part", change: change{manifest: func(m *versions.Manifest) { m.SystemPart = 2 }}, want: ErrSystemPart},
		{name: "an archive elsewhere", change: change{manifest: func(m *versions.Manifest) { m.Archive = versions.Archive{Name: "../a", Size: 1} }}, want: ErrRefused},
		{name: "an archive of another hash", change: change{manifest: func(m *versions.Manifest) {
			m.Archive = versions.Archive{Name: archive, SHA256: strings.Repeat("0", 64)}
		}}, want: ErrRefused},
		{name: "a file not listed", change: change{entries: with(entry{tar.Header{Name: "more", Typeflag: tar.TypeReg, Mode: 0o500}, ""})}, want: ErrRefused},
		{name: "an absolute path", change: change{entries: with(entry{tar.Header{Name: "/tmp/sluice", Typeflag: tar.TypeReg, Mode: 0o500}, ""})}, want: ErrRefused},
		{name: "a path out of the folder", change: change{entries: with(entry{tar.Header{Name: "../sluice", Typeflag: tar.TypeReg, Mode: 0o500}, ""})}, want: ErrRefused},
		{name: "a folder", change: change{entries: with(entry{tar.Header{Name: "d/", Typeflag: tar.TypeDir, Mode: 0o700}, ""})}, want: ErrRefused},
		{name: "a file twice", change: change{entries: func(all []entry) []entry { return append(all, all[0]) }}, want: ErrRefused},
		{name: "a file missing", change: change{entries: func(all []entry) []entry { return all[1:] }}, want: ErrRefused},
		{name: "a symbolic link", change: change{entries: first(func(e *entry) {
			e.Typeflag, e.Linkname, e.Size, e.content = tar.TypeSymlink, "/bin/true", 0, ""
		})}, want: ErrRefused},
		{name: "a hard link", change: change{entries: func(all []entry) []entry {
			e := &all[len(all)-1]
			e.Typeflag, e.Linkname, e.Size, e.content = tar.TypeLink, all[0].Name, 0, ""
			return all
		}}, want: ErrRefused},
		{name: "a device", change: change{entries: first(func(e *entry) {
			e.Typeflag, e.Devmajor, e.Devminor, e.Size, e.content = tar.TypeChar, 1, 3, 0, ""
		})}, want: ErrRefused},
		{name: "a file larger than listed", change: change{entries: first(func(e *entry) { e.content += "x"; e.Size++ })}, want: ErrRefused},
		{name: "a file of another mode", change: change{entries: first(func(e *entry) { e.Mode = 0o4755 })}, want: ErrRefused},
		{name: "a changed file", change: change{entries: first(func(e *entry) { e.content = strings.Replace(e.content, "sh", "xx", 1) })}, want: ErrRefused},
		{name: "one that says it is another", change: change{body: says("1.0.0")}, want: ErrRuns},
		{name: "one that says nothing and ends well", change: change{body: "#!/bin/sh\n"}, want: ErrRuns},
		{name: "one that does not start", change: change{body: "#!/no/such/shell\n"}, want: ErrRuns},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			versionstest.WriteKeys(t, w.u.keys, w.key, expired)
			version := tt.version
			if version == "" {
				version = "1.1.0"
			}
			if versions.Valid(version) {
				w.release(version, tt.change)
			}
			runs := filepath.Join(w.pc.Folder, "1.0.0")
			versionstest.Write(t, runs, w.pc.Running, "", w.key)
			err := w.bring(version)
			require.ErrorIs(t, err, tt.want)
			if tt.want == ErrRuns {
				// It lies there checked, and nothing turned it on.
				assert.Equal(t, []string{"1.0.0", "1.1.0"}, w.lies())
			} else {
				assert.Equal(t, []string{"1.0.0"}, w.lies())
			}
			_, err = versions.CheckFolder(runs, "1.0.0", openpgp.EntityList{w.key})
			assert.NoError(t, err)
		})
	}
}

func TestBring_OnAPCWhoseClockIsBehind(t *testing.T) {
	w := newWorld(t)
	w.release("1.1.0", change{})
	w.u.now = func() time.Time { return now.Add(-72 * time.Hour) }
	err := w.bring("1.1.0")
	require.ErrorIs(t, err, ErrClock)
	assert.NotErrorIs(t, err, ErrKey)
	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, "update.clock", code)
}

func TestSay_TellsABarFromAnyOtherFailure(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{versions.App, versions.Daemon} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o600))
	}
	require.ErrorIs(t, runs(t.Context(), dir, "1.1.0"), ErrBarred)
}

func TestBring_OneThatPublishedNoneOrCannotBeReached(t *testing.T) {
	w := newWorld(t)
	require.ErrorIs(t, w.bring("1.1.0"), ErrNone)
	w.u.releases = "http://127.0.0.1:1"
	require.ErrorIs(t, w.bring("1.1.0"), ErrDownload)
}

// cut answers the first bytes of the archive and closes the connection.
func (w *world) cut(after int) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		content := w.files[r.URL.Path]
		rw.Header().Set("Content-Length", strconv.Itoa(len(content)))
		_, _ = rw.Write(content[:after])
	}
}

func TestBring_GoesOnFromWhatADownloadCutShortLeft(t *testing.T) {
	w := newWorld(t)
	w.release("1.1.0", change{})
	w.answer = w.cut(100)
	require.ErrorIs(t, w.bring("1.1.0"), ErrDownload)
	assert.Equal(t, []string{versions.Coming + "1.1.0"}, w.lies())
	w.answer = nil
	require.NoError(t, w.bring("1.1.0"))
	assert.Equal(t, "/1.1.0/"+archive+" bytes=100-", w.asked[len(w.asked)-1])
	assert.Equal(t, []string{"1.1.0"}, w.lies())
}

func TestBring_OfAnArchiveThatChangedMeanwhileBeginsAnew(t *testing.T) {
	for name, answer := range map[string]func(w *world) http.HandlerFunc{
		"the rest is of another": func(w *world) http.HandlerFunc {
			return func(rw http.ResponseWriter, r *http.Request) {
				http.ServeContent(rw, r, "", now, bytes.NewReader(bytes.Repeat([]byte("x"), len(w.files[r.URL.Path]))))
			}
		},
		"the range is of another": func(w *world) http.HandlerFunc {
			return func(rw http.ResponseWriter, r *http.Request) {
				http.ServeContent(rw, r, "", now, bytes.NewReader(append(bytes.Clone(w.files[r.URL.Path]), 'x')))
			}
		},
		"it is shorter": func(*world) http.HandlerFunc {
			return func(rw http.ResponseWriter, r *http.Request) {
				http.ServeContent(rw, r, "", now, bytes.NewReader([]byte("x")))
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.release("1.1.0", change{})
			w.answer = w.cut(100)
			require.ErrorIs(t, w.bring("1.1.0"), ErrDownload)
			w.answer = answer(w)
			require.ErrorIs(t, w.bring("1.1.0"), ErrRefused)
			assert.Empty(t, w.lies())
			w.answer = nil
			require.NoError(t, w.bring("1.1.0"))
		})
	}
}

func TestBring_TakesAServerThatKnowsNoRanges(t *testing.T) {
	w := newWorld(t)
	w.release("1.1.0", change{})
	w.answer = w.cut(100)
	require.ErrorIs(t, w.bring("1.1.0"), ErrDownload)
	w.answer = func(rw http.ResponseWriter, r *http.Request) { _, _ = rw.Write(w.files[r.URL.Path]) }
	require.NoError(t, w.bring("1.1.0"))
}

func TestBring_EndsADownloadThatBringsNothingMore(t *testing.T) {
	w := newWorld(t)
	w.release("1.1.0", change{})
	w.u.stall = 100 * time.Millisecond
	w.answer = func(rw http.ResponseWriter, r *http.Request) {
		_, _ = rw.Write(w.files[r.URL.Path][:100])
		_ = http.NewResponseController(rw).Flush()
		<-r.Context().Done()
	}
	require.ErrorIs(t, w.bring("1.1.0"), ErrDownload)
	assert.Equal(t, []string{versions.Coming + "1.1.0"}, w.lies())
}

func TestBring_EndsARequestThatIsNotAnswered(t *testing.T) {
	w := newWorld(t)
	w.u.stall = 100 * time.Millisecond
	w.release("1.1.0", change{})
	w.answer = func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	done := make(chan error, 1)
	go func() { done <- w.bring("1.1.0") }()
	select {
	case err := <-done:
		require.ErrorIs(t, err, ErrDownload)
	case <-time.After(5 * time.Second):
		t.Fatal("it goes on waiting")
	}
}

func TestBring_ReadsNoMoreOfAnEndlessArchiveThanItsSize(t *testing.T) {
	w := newWorld(t)
	w.release("1.1.0", change{})
	w.answer = func(rw http.ResponseWriter, r *http.Request) {
		for r.Context().Err() == nil {
			if _, err := rw.Write(make([]byte, 1<<16)); err != nil {
				return
			}
		}
	}
	require.ErrorIs(t, w.bring("1.1.0"), ErrRefused)
	assert.Empty(t, w.lies())
}

func TestBring_ForgetsWhatWasBegunOfAnother(t *testing.T) {
	w := newWorld(t)
	w.release("1.1.0", change{})
	w.release("1.2.0", change{})
	w.answer = w.cut(100)
	require.ErrorIs(t, w.bring("1.1.0"), ErrDownload)
	w.answer = nil
	require.NoError(t, w.bring("1.2.0"))
	assert.Equal(t, []string{"1.2.0"}, w.lies())
}

func TestBring_AsksForThreeTimesTheRoomFirst(t *testing.T) {
	w := newWorld(t)
	w.release("1.1.0", change{})
	size := uint64(5 * len(says("1.1.0")))
	w.u.free = func(string) (uint64, error) { return 3*size - 1, nil }
	require.ErrorIs(t, w.bring("1.1.0"), ErrSpace)
	assert.Empty(t, w.lies())
	for _, path := range w.asked {
		assert.NotContains(t, path, archive)
	}
	w.u.free = func(string) (uint64, error) { return 3 * size, nil }
	require.NoError(t, w.bring("1.1.0"))
}

func TestBring_KeepsOthersOutWhileItDownloads(t *testing.T) {
	w := newWorld(t)
	w.release("1.1.0", change{})
	var second error
	w.answer = func(rw http.ResponseWriter, _ *http.Request) {
		_, second = lock(filepath.Join(w.pc.Folder, ".lock"))
		_, _ = rw.Write(w.files["/1.1.0/"+archive])
	}
	require.NoError(t, w.bring("1.1.0"))
	require.Error(t, second)
}

func TestBring_IsOneGaramsAtATime(t *testing.T) {
	w := newWorld(t)
	w.release("1.1.0", change{})
	require.NoError(t, os.MkdirAll(w.pc.Folder, 0o700))
	unlock, err := lock(filepath.Join(w.pc.Folder, ".lock"))
	require.NoError(t, err)
	require.ErrorIs(t, w.bring("1.1.0"), ErrDownload)
	unlock()
	require.NoError(t, w.bring("1.1.0"))
}

// envFull has the test's own program go on inside a small file system
// that it alone sees.
const envFull = "GARAM_TEST_FULL_DISK"

// A disk that fills up while it is written, and a home that runs no
// programs, are mounts of their own in a namespace of the test's.
func TestBring_OnAMountOfItsOwn(t *testing.T) {
	folder := os.Getenv(envFull)
	if folder == "" {
		for _, options := range []string{"size=64k", "noexec"} {
			t.Run(options, func(t *testing.T) {
				dir := t.TempDir()
				//nolint:gosec // the test's own program
				cmd := exec.Command("unshare", "-rm", "sh", "-c", `mount -t tmpfs -o "$1" tmpfs "$2" && exec "$3" -test.run='^TestBring_OnAMountOfItsOwn$' -test.v`, "sh", options, dir, os.Args[0])
				cmd.Env = append(os.Environ(), envFull+"="+dir, "OPTIONS="+options)
				out, err := cmd.CombinedOutput()
				if err != nil && !strings.Contains(string(out), "=== RUN") {
					t.Skipf("no namespace of its own here: %s", out)
				}
				assert.NoError(t, err, "%s", out)
			})
		}
		return
	}
	w := newWorld(t)
	w.pc.Folder = folder
	w.u.free = func(string) (uint64, error) { return 1 << 40, nil }
	if os.Getenv("OPTIONS") == "noexec" {
		w.release("1.1.0", change{})
		require.ErrorIs(t, w.bring("1.1.0"), ErrBarred)
		return
	}
	// Its archive is small and its programs are not.
	w.release("1.1.0", change{body: says("1.1.0") + strings.Repeat("#\n", 16<<10)})
	require.ErrorIs(t, w.bring("1.1.0"), ErrSpace)
	assert.Empty(t, w.lies())
	// And one whose archive alone is larger.
	noise := make([]byte, 0, 200<<10)
	for i := range 3 << 10 {
		noise = fmt.Appendf(noise, "#%x\n", sha256.Sum256([]byte{byte(i), byte(i >> 8)}))
	}
	w.release("1.2.0", change{body: says("1.2.0") + string(noise)})
	require.ErrorIs(t, w.bring("1.2.0"), ErrSpace)
	assert.Empty(t, w.lies())
	w.release("1.3.0", change{})
	require.NoError(t, w.bring("1.3.0"))
}

func TestBring_EndsWithItsContext(t *testing.T) {
	w := newWorld(t)
	w.release("1.1.0", change{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := w.u.Bring(ctx, w.pc, "1.1.0")
	require.ErrorIs(t, err, context.Canceled)
}
