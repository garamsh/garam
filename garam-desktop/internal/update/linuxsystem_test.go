//go:build linux || darwin

package update

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/versions"
	"github.com/garamsh/garam/lib/versions/versionstest"
)

const (
	december = "20261220T000000Z"
	january  = "20270110T000000Z"
)

// linuxes is the storage of garam's Linux and a PC that has none.
type linuxes struct {
	*world
	s       *LinuxSystems
	release string
}

func newLinuxes(t *testing.T) *linuxes {
	t.Helper()
	w := newWorld(t)
	s := &LinuxSystems{u: w.u, folder: filepath.Join(t.TempDir(), "linux"), app: "0.1.6", keys: func() (openpgp.EntityList, error) { return versions.ReadKeys(w.u.keys) }}
	w.u.free = func(string) (uint64, error) { return 1 << 40, nil }
	return &linuxes{w, s, "0.1.0"}
}

// list is one of the system of snapshot, whose files it puts in the storage.
func (w *linuxes) list(number int64, snapshot string) map[string]any {
	var files []map[string]any
	for _, name := range []string{"cmdline", "initrd.img", "system.img", "vmlinuz"} {
		content := []byte(name + " of " + snapshot + "\n")
		at := path.Join(snapshot+"-"+w.release, runtime.GOARCH, "macos", name)
		w.files["/"+at] = content
		sum := sha256.Sum256(content)
		files = append(files, map[string]any{"system": "macos", "name": name, "path": at, "size": len(content), "sha256": hex.EncodeToString(sum[:])})
	}
	files = append(files, map[string]any{"system": "windows", "name": "system.tar.zst", "path": "x", "size": 1, "sha256": "x"})
	return map[string]any{
		"form": 1, "product": "garam-linux-system", "oldestApp": "0.1.6-dev.10", "number": number, "expires": now.Add(24 * time.Hour), "snapshot": snapshot, "oldest": december, "release": w.release,
		"architectures": map[string]any{runtime.GOARCH: map[string]any{"files": files}},
	}
}

func (w *linuxes) publish(list map[string]any, key *openpgp.Entity) {
	w.t.Helper()
	raw, err := json.Marshal(list)
	require.NoError(w.t, err)
	var signature bytes.Buffer
	a, err := armor.Encode(&signature, openpgp.SignatureType, nil)
	require.NoError(w.t, err)
	_, err = a.Write(versionstest.Sign(w.t, key, raw, now.Add(-time.Hour)))
	require.NoError(w.t, err)
	require.NoError(w.t, a.Close())
	published, err := json.Marshal(map[string]any{"signed": raw, "signature": signature.String()})
	require.NoError(w.t, err)
	w.files["/list.json"] = published
}

// has publishes and brings the system of a list.
func (w *linuxes) has(number int64, snapshot string) {
	w.t.Helper()
	w.publish(w.list(number, snapshot), w.key)
	_, err := w.s.Look(w.t.Context())
	require.NoError(w.t, err)
	require.NoError(w.t, w.s.Bring(w.t.Context()))
}

// start is what System says, closed once the test is over.
func (w *linuxes) start() (LinuxSystem, error) {
	got, err := w.s.System()
	w.t.Cleanup(func() { assert.NoError(w.t, got.Close()) })
	return got, err
}

func (w *linuxes) at(snapshot, name string) string {
	return filepath.Join(w.s.folder, snapshot+"-"+w.release, name)
}

func TestLinuxSystems_BringsTheSystemOfTheListAndStartsIt(t *testing.T) {
	w := newLinuxes(t)
	_, err := w.start()
	require.ErrorIs(t, err, ErrNoSystem)
	w.has(1, december)
	got, err := w.start()
	require.NoError(t, err)
	assert.Equal(t, w.at(december, "system.img"), got.System)
	assert.Equal(t, "cmdline of "+december, got.CommandLine)
	assert.Equal(t, december, got.Snapshot)
	// What is written to them since, or put at their places, is not what was
	// checked.
	for name, at := range map[string]string{"vmlinuz": got.Kernel, "initrd.img": got.Initrd} {
		was := w.at(december, name)
		content, err := os.ReadFile(was)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(was, []byte("written into it"), 0o600))
		require.NoError(t, os.Remove(was))
		require.NoError(t, os.WriteFile(was, bytes.ToUpper(content), 0o600))
		read, err := os.ReadFile(at)
		require.NoError(t, err)
		assert.Equal(t, string(content), string(read))
		require.NoError(t, os.WriteFile(was, content, 0o600))
	}

	entries, err := os.ReadDir(w.s.folder)
	require.NoError(t, err)
	assert.Len(t, entries, 4, "the copies have no names: the system, the list, its number and the lock")

	// It is not brought again, and the one before is started until the next
	// is whole.
	w.asked = nil
	require.NoError(t, w.s.Bring(t.Context()))
	assert.Empty(t, w.asked)
	w.publish(w.list(2, january), w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
	got, err = w.start()
	require.NoError(t, err)
	assert.Equal(t, december, got.Snapshot)
	require.NoError(t, w.s.Bring(t.Context()))
	got, err = w.start()
	require.NoError(t, err)
	assert.Equal(t, january, got.Snapshot)
}

func TestLook_KeepsNoListThatIsNotGaramsLatest(t *testing.T) {
	w := newLinuxes(t)
	w.publish(w.list(0, january), w.key)
	_, err := w.s.Look(t.Context())
	require.ErrorIs(t, err, ErrRefused, "a first list with no number")
	w.has(5, january)
	stranger := versionstest.Key(t, now.Add(-240*time.Hour), 0)
	older := w.list(4, december)
	for name, publish := range map[string]func(){
		"of another key":    func() { w.publish(w.list(6, january), stranger) },
		"an older one":      func() { w.publish(older, w.key) },
		"another form":      func() { l := w.list(6, january); l["form"] = 2; w.publish(l, w.key) },
		"of something else": func() { l := w.list(6, january); l["product"] = "garam"; w.publish(l, w.key) },
		"of nothing":        func() { l := w.list(6, january); delete(l, "product"); w.publish(l, w.key) },
		"no oldest app":     func() { l := w.list(6, january); delete(l, "oldestApp"); w.publish(l, w.key) },
		"no number":         func() { l := w.list(0, january); w.publish(l, w.key) },
		"no date":           func() { l := w.list(6, "../.."); w.publish(l, w.key) },
		"no oldest":         func() { l := w.list(6, january); delete(l, "oldest"); w.publish(l, w.key) },
		"no end":            func() { l := w.list(6, january); delete(l, "expires"); w.publish(l, w.key) },
		"no release":        func() { l := w.list(6, january); l["release"] = "0.1.0/.."; w.publish(l, w.key) },
		"no list":           func() { w.files["/list.json"] = []byte("<html>") },
		"with no armor":     func() { w.files["/list.json"] = []byte(`{"signed":"e30=","signature":"x"}`) },
		"changed after it": func() {
			w.publish(w.list(6, january), w.key)
			var sealed map[string]any
			require.NoError(t, json.Unmarshal(w.files["/list.json"], &sealed))
			sealed["signed"] = []byte(`{"form":1}`)
			w.files["/list.json"], _ = json.Marshal(sealed)
		},
	} {
		t.Run(name, func(t *testing.T) {
			publish()
			_, err := w.s.Look(t.Context())
			require.ErrorIs(t, err, ErrRefused)
			got, err := w.start()
			require.NoError(t, err)
			assert.Equal(t, january, got.Snapshot)
		})
	}
	w.publish(w.list(5, january), w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err, "the same again")
}

func TestLook_TakesNoListOfATimeToCome(t *testing.T) {
	w := newLinuxes(t)
	w.publish(w.list(now.Add(25*time.Hour).Unix(), january), w.key)
	_, err := w.s.Look(t.Context())
	require.ErrorIs(t, err, ErrClock)
	w.has(now.Add(23*time.Hour).Unix(), january)
	w.publish(w.list(now.Unix(), january), w.key)
	_, err = w.s.Look(t.Context())
	require.ErrorIs(t, err, ErrRefused)
}

// The number is held by the packages key and not by the subkey that signed.
func TestLook_BeginsAnewByAnotherPackagesKeyAlone(t *testing.T) {
	w := newLinuxes(t)
	w.has(5, january)
	require.NoError(t, os.WriteFile(filepath.Join(w.s.folder, "list.json"), []byte("signed by a subkey that is there no more"), 0o600))
	w.publish(w.list(4, january), w.key)
	_, err := w.s.Look(t.Context())
	require.ErrorIs(t, err, ErrRefused)

	another := versionstest.Key(t, now.Add(-240*time.Hour), 0)
	w.s.u.keys = filepath.Join(t.TempDir(), "keys")
	versionstest.WriteKeys(t, w.s.u.keys, another)
	w.publish(w.list(4, january), another)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
}

// A list that is lower than any taken is refused whichever of the two that say
// it is left, and where neither is, no list is taken.
func TestLook_ForgetsNoNumberThatItTook(t *testing.T) {
	for name, content := range map[string]string{"damaged": "{", "empty": "", "no number": "{}", "of a lower number": ""} {
		t.Run(name, func(t *testing.T) {
			w := newLinuxes(t)
			w.has(5, january)
			number := filepath.Join(w.s.folder, "highest.json")
			if name == "of a lower number" {
				taken, err := os.ReadFile(number) //nolint:gosec // the test's own
				require.NoError(t, err)
				content = strings.Replace(string(taken), "5", "1", 1)
			}
			require.NoError(t, os.WriteFile(number, []byte(content), 0o600))
			w.publish(w.list(4, january), w.key)
			_, err := w.s.Look(t.Context())
			require.ErrorIs(t, err, ErrRefused)

			require.NoError(t, os.WriteFile(number, []byte("{"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(w.s.folder, "list.json"), []byte("{"), 0o600))
			w.publish(w.list(6, january), w.key)
			_, err = w.s.Look(t.Context())
			require.ErrorIs(t, err, ErrChanged)
		})
	}
}

func TestLook_KeepsNoListWhoseNumberItCannotKeep(t *testing.T) {
	w := newLinuxes(t)
	w.has(5, january)
	number := filepath.Join(w.s.folder, "highest.json")
	require.NoError(t, os.Remove(number))
	require.NoError(t, os.MkdirAll(filepath.Join(number, "in the way"), 0o700))
	was, err := os.ReadFile(filepath.Join(w.s.folder, "list.json"))
	require.NoError(t, err)
	w.publish(w.list(6, january), w.key)
	_, err = w.s.Look(t.Context())
	require.Error(t, err)
	held, err := os.ReadFile(filepath.Join(w.s.folder, "list.json"))
	require.NoError(t, err)
	assert.Equal(t, string(was), string(held))
}

// The files are whole, and what says so beside them is not or counts no more.
func TestBring_LeavesNoListBesideASystemThatIsNotTheOneKept(t *testing.T) {
	t.Run("damaged", func(t *testing.T) {
		for _, change := range []func(path string) error{
			func(path string) error { return os.WriteFile(path, []byte("{}"), 0o600) },
			os.Remove,
		} {
			w := newLinuxes(t)
			w.has(1, december)
			require.NoError(t, change(w.at(december, "list.json")))
			_, err := w.start()
			require.ErrorIs(t, err, ErrChanged)
			w.asked = nil
			require.NoError(t, w.s.Bring(t.Context()))
			assert.Empty(t, w.asked)
			_, err = w.start()
			require.NoError(t, err)
		}
	})
	t.Run("signed again by another key", func(t *testing.T) {
		w := newLinuxes(t)
		w.has(1, december)
		another := versionstest.Key(t, now.Add(-240*time.Hour), 0)
		w.s.u.keys = filepath.Join(t.TempDir(), "keys")
		versionstest.WriteKeys(t, w.s.u.keys, another)
		w.publish(w.list(2, december), another)
		_, err := w.s.Look(t.Context())
		require.NoError(t, err)
		_, err = w.start()
		require.ErrorIs(t, err, ErrChanged)
		w.asked = nil
		require.NoError(t, w.s.Bring(t.Context()))
		assert.Empty(t, w.asked)
		_, err = w.start()
		require.NoError(t, err)
	})
}

func TestBring_LeavesTheSystemBeforeAndNoOlder(t *testing.T) {
	w := newLinuxes(t)
	// What no system is named as is the person's, or a later app's.
	others := []string{"mine", december, december + "-", december + "-x y", "x" + december + "-0.1.0"}
	for _, name := range others {
		require.NoError(t, os.MkdirAll(filepath.Join(w.s.folder, name), 0o700))
	}
	require.NoError(t, os.WriteFile(filepath.Join(w.s.folder, december+"-0.0.1"), nil, 0o600))
	elsewhere := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(elsewhere, "kept"), nil, 0o600))
	require.NoError(t, os.Symlink(elsewhere, filepath.Join(w.s.folder, december+"-0.0.2")))
	// The name does not say which is older.
	for i, release := range []string{"0.1.0-dev.9", "0.1.0-dev.10", "0.1.0-dev.11"} {
		w.release = release
		w.has(int64(i+1), december)
	}
	assert.NoDirExists(t, filepath.Join(w.s.folder, december+"-0.1.0-dev.9"))
	assert.DirExists(t, filepath.Join(w.s.folder, december+"-0.1.0-dev.10"))
	assert.DirExists(t, filepath.Join(w.s.folder, december+"-0.1.0-dev.11"))
	for _, name := range others {
		assert.DirExists(t, filepath.Join(w.s.folder, name))
	}
	assert.FileExists(t, filepath.Join(w.s.folder, december+"-0.0.1"))
	assert.FileExists(t, filepath.Join(w.s.folder, december+"-0.0.2", "kept"))
	require.NoError(t, w.s.Bring(t.Context()))
	assert.DirExists(t, filepath.Join(w.s.folder, december+"-0.1.0-dev.10"), "nor does the next look remove it")
}

func TestBring_TakesNoSystemThatNeedsANewerApp(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	newer := w.list(2, january)
	newer["oldestApp"] = "0.1.7-dev.1"
	w.publish(newer, w.key)
	_, err := w.s.Look(t.Context())
	require.NoError(t, err)
	require.ErrorIs(t, w.s.Bring(t.Context()), ErrAppTooOld)
	got, err := w.start()
	require.NoError(t, err)
	assert.Equal(t, december, got.Snapshot)

	w.s.app = "0.1.7"
	require.NoError(t, w.s.Bring(t.Context()))
	w.s.app = "0.1.6"
	got, err = w.start()
	require.NoError(t, err)
	assert.Equal(t, december, got.Snapshot, "one that a newer app brought is left")
	require.NoError(t, os.RemoveAll(filepath.Dir(w.at(december, "x"))))
	_, err = w.start()
	require.ErrorIs(t, err, ErrAppTooOld)
}

func TestBring_TakesNoNewSystemFromAListPastItsDate(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	w.publish(w.list(2, january), w.key)
	_, err := w.s.Look(t.Context())
	require.NoError(t, err)
	w.u.now = func() time.Time { return now.Add(24 * time.Hour) }
	require.ErrorIs(t, w.s.Bring(t.Context()), ErrListExpired)
	got, err := w.start()
	require.NoError(t, err)
	assert.Equal(t, december, got.Snapshot, "one that was taken goes on")
}

func TestBring_LeavesNothingThatIsNotWhole(t *testing.T) {
	w := newLinuxes(t)
	w.publish(w.list(1, december), w.key)
	_, err := w.s.Look(t.Context())
	require.NoError(t, err)
	at := "/" + path.Join(december+"-0.1.0", runtime.GOARCH, "macos", "system.img")
	whole := w.files[at]
	for name, content := range map[string][]byte{"changed": bytes.ToUpper(whole), "longer": append([]byte("x"), whole...)} {
		w.files[at] = content
		require.ErrorIs(t, w.s.Bring(t.Context()), ErrRefused, name)
		_, err = w.start()
		require.ErrorIs(t, err, ErrNoSystem, name)
	}
	entries, err := os.ReadDir(w.s.folder)
	require.NoError(t, err)
	assert.Len(t, entries, 3, "the list, its number and the lock")

	w.files[at] = whole[:4]
	require.ErrorIs(t, w.s.Bring(t.Context()), ErrDownload)
	w.files[at] = whole
	w.asked = nil
	require.NoError(t, w.s.Bring(t.Context()))
	assert.Contains(t, w.asked, at+" bytes=4-", "it goes on from what came")

	w.publish(w.list(2, january), w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
	w.u.free = func(string) (uint64, error) { return 100, nil }
	require.ErrorIs(t, w.s.Bring(t.Context()), ErrSpace)
}

func TestSystem_StartsNoneThatWasChanged(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, w *linuxes){
		"kernel":  func(t *testing.T, w *linuxes) { upper(t, w.at(december, "vmlinuz")) },
		"initrd":  func(t *testing.T, w *linuxes) { upper(t, w.at(december, "initrd.img")) },
		"cmdline": func(t *testing.T, w *linuxes) { upper(t, w.at(december, "cmdline")) },
		"its list": func(t *testing.T, w *linuxes) {
			require.NoError(t, os.WriteFile(w.at(december, "list.json"), []byte("{}"), 0o600))
		},
		"another's list": func(t *testing.T, w *linuxes) {
			w.publish(w.list(1, january), w.key)
			require.NoError(t, os.WriteFile(w.at(december, "list.json"), w.files["/list.json"], 0o600))
		},
		"the list": func(t *testing.T, w *linuxes) {
			require.NoError(t, os.WriteFile(filepath.Join(w.s.folder, "list.json"), []byte("{}"), 0o600))
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newLinuxes(t)
			w.has(1, december)
			_, err := w.start()
			require.NoError(t, err)
			change(t, w)
			_, err = w.start()
			require.ErrorIs(t, err, ErrChanged)
		})
	}
}

func upper(t *testing.T, path string) {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // the test's own
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, bytes.ToUpper(content), 0o600))
}

func TestSystem_StartsNoneThatIsTooOldByANewerList(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	newer := w.list(2, january)
	newer["oldest"] = january
	w.publish(newer, w.key)
	_, err := w.s.Look(t.Context())
	require.NoError(t, err)
	_, err = w.start()
	require.ErrorIs(t, err, ErrTooOld)
	require.NoError(t, w.s.Bring(t.Context()))
	got, err := w.start()
	require.NoError(t, err)
	assert.Equal(t, january, got.Snapshot)
}

func TestBefore_IsTheSystemToGoBackTo(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	first, err := w.start()
	require.NoError(t, err)
	_, err = w.s.Before(first)
	require.ErrorIs(t, err, ErrNoSystem)
	w.has(2, january)
	second, err := w.start()
	require.NoError(t, err)
	before, err := w.s.Before(second)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, before.Close()) })
	assert.Equal(t, december, before.Snapshot)
	upper(t, w.at(december, "vmlinuz"))
	_, err = w.s.Before(second)
	require.ErrorIs(t, err, ErrChanged, "it is checked as any that starts")
}

func TestBefore_IsNoneThatIsTooOldByTheNewestList(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	w.has(2, january)
	newer := w.list(3, january)
	newer["oldest"] = january
	w.publish(newer, w.key)
	_, err := w.s.Look(t.Context())
	require.NoError(t, err)
	got, err := w.start()
	require.NoError(t, err)
	_, err = w.s.Before(got)
	require.ErrorIs(t, err, ErrTooOld)
}

func TestAnswered_LeavesNothingBeforeIt(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	w.release = "0.2.0"
	w.has(2, january)
	got, err := w.start()
	require.NoError(t, err)
	w.release = "0.3.0"
	w.has(3, january)
	require.NoError(t, w.s.Answered(got))
	assert.NoDirExists(t, filepath.Join(w.s.folder, december+"-0.1.0"))
	assert.DirExists(t, filepath.Join(w.s.folder, january+"-0.2.0"))
	assert.DirExists(t, filepath.Join(w.s.folder, january+"-0.3.0"), "one that came since stays")
}

// One that never answered takes the place of none that did.
func TestBring_KeepsTheLastThatAnswered(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	proven, err := w.start()
	require.NoError(t, err)
	require.NoError(t, w.s.Answered(proven))
	for i, release := range []string{"0.2.0", "0.3.0"} {
		w.release = release
		w.has(int64(i+2), january)
	}
	assert.DirExists(t, filepath.Join(w.s.folder, december+"-0.1.0"))
	assert.NoDirExists(t, filepath.Join(w.s.folder, january+"-0.2.0"))
	assert.DirExists(t, filepath.Join(w.s.folder, january+"-0.3.0"))
}

// The text of a release does not order as releases do.
func TestSystem_IsTheNewestByTheListsAndNotByItsName(t *testing.T) {
	w := newLinuxes(t)
	for i, release := range []string{"0.1.0-dev.9", "0.1.0-dev.10"} {
		w.release = release
		w.has(int64(i+1), december)
	}
	got, err := w.start()
	require.NoError(t, err)
	assert.Equal(t, w.at(december, "system.img"), got.System)
}

func TestBring_NamesAListWithoutThisPCsFiles(t *testing.T) {
	w := newLinuxes(t)
	l := w.list(1, december)
	l["architectures"] = map[string]any{"riscv64": map[string]any{}}
	w.publish(l, w.key)
	_, err := w.s.Look(t.Context())
	require.NoError(t, err)
	require.ErrorIs(t, w.s.Bring(t.Context()), ErrRefused)

	l = w.list(2, december)
	files := l["architectures"].(map[string]any)[runtime.GOARCH].(map[string]any)["files"].([]map[string]any)
	files[0]["path"] = strings.Replace(files[0]["path"].(string), december, "elsewhere", 1)
	w.publish(l, w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
	require.ErrorIs(t, w.s.Bring(t.Context()), ErrRefused)
	l = w.list(3, december)
	files = l["architectures"].(map[string]any)[runtime.GOARCH].(map[string]any)["files"].([]map[string]any)
	files[0]["size"] = 4<<10 + 1
	w.publish(l, w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
	require.ErrorIs(t, w.s.Bring(t.Context()), ErrRefused, "a command line that is longer than any")
	assert.NotContains(t, strings.Join(w.asked, "\n"), "vmlinuz")
}

func (w *linuxes) dir(release, snapshot string) string {
	return filepath.Join(w.s.folder, snapshot+"-"+release)
}

// Another that brings a system holds the folder for as long as that takes.
func TestAnswered_KeepsTheMarkWhileAnotherBrings(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	w.release = "0.2.0"
	w.has(2, january)
	got, err := w.start()
	require.NoError(t, err)
	unlock, err := alone(w.s.folder)
	require.NoError(t, err)
	require.ErrorIs(t, w.s.Answered(got), ErrDownload)
	assert.FileExists(t, filepath.Join(w.dir("0.2.0", january), answeredName))
	unlock()
	w.release = "0.3.0"
	w.has(3, january)
	assert.DirExists(t, w.dir("0.2.0", january))
	assert.NoDirExists(t, w.dir("0.1.0", december))
}

// It has not answered yet, and its machine reads it.
func TestBring_RemovesNoSystemThatRuns(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	first, err := w.start()
	require.NoError(t, err)
	require.NoError(t, w.s.Answered(first))
	w.release = "0.2.0"
	w.has(2, january)
	running, err := w.start()
	require.NoError(t, err)
	leave, err := w.s.Runs(running)
	require.NoError(t, err)
	w.release = "0.3.0"
	w.has(3, january)
	assert.DirExists(t, w.dir("0.2.0", january))
	leave()
	w.release = "0.4.0"
	w.has(4, january)
	assert.NoDirExists(t, w.dir("0.2.0", january))
	assert.DirExists(t, w.dir("0.1.0", december))

	_, err = w.s.Runs(running)
	require.ErrorIs(t, err, fs.ErrNotExist, "one that was removed is not run")
}

func TestBring_KeepsNoneToGoBackToThatIsTooOld(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	first, err := w.start()
	require.NoError(t, err)
	require.NoError(t, w.s.Answered(first))
	newer := w.list(2, january)
	newer["oldest"] = january
	w.release = "0.2.0"
	w.publish(newer, w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
	require.NoError(t, w.s.Bring(t.Context()))
	assert.NoDirExists(t, w.dir("0.1.0", december))
}

func TestSystem_GivesWayToTheOneBeforeWhereTheNewestWasChanged(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	w.release = "0.2.0"
	w.has(2, january)
	upper(t, w.at(january, "vmlinuz"))
	got, err := w.start()
	require.NoError(t, err)
	assert.Equal(t, december, got.Snapshot)
	require.ErrorIs(t, got.Passed, ErrChanged)
}

func TestSystem_PassesOverOneThatDidNotStartUntilTheListOrTheAppIsAnother(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	only, err := w.start()
	require.NoError(t, err)
	require.NoError(t, w.s.Failed(only))
	got, err := w.start()
	require.NoError(t, err, "with no other it is tried again")
	assert.Equal(t, december, got.Snapshot)

	require.NoError(t, w.s.Answered(only))
	w.release = "0.2.0"
	w.has(2, january)
	failed, err := w.start()
	require.NoError(t, err)
	require.NoError(t, w.s.Failed(failed))
	starts := func(want, why string) {
		t.Helper()
		got, err := w.start()
		require.NoError(t, err)
		assert.Equal(t, want, got.Snapshot, why)
	}
	starts(december, "it did not start")
	w.s.app = "0.1.7"
	starts(january, "another app")
	w.s.app = "0.1.6"
	starts(december, "the same app")
	w.publish(w.list(3, january), w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
	starts(january, "a newer list")
}

func TestSystem_TriesOneThatDidNotStartAgainWhereTheOneBeforeIsTooOld(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	w.release = "0.2.0"
	w.has(2, january)
	// A later list raises the oldest that may start, and brings nothing yet.
	later := w.list(3, january)
	later["oldest"] = january
	w.publish(later, w.key)
	_, err := w.s.Look(t.Context())
	require.NoError(t, err)
	require.DirExists(t, w.dir("0.1.0", december))
	failed, err := w.start()
	require.NoError(t, err)
	require.NoError(t, w.s.Failed(failed))
	got, err := w.start()
	require.NoError(t, err)
	assert.Equal(t, january, got.Snapshot)
	assert.True(t, got.DidNotStart, "though the list is the one it failed by")
	w.publish(w.list(4, january), w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
	got, err = w.start()
	require.NoError(t, err)
	assert.True(t, got.DidNotStart, "a newer list does not make it another")
}

// tooOldBeside is a PC with a system of december that is too old beside a
// newer one of january.
func tooOldBeside(t *testing.T) *linuxes {
	t.Helper()
	w := newLinuxes(t)
	w.has(1, december)
	w.release = "0.2.0"
	w.has(2, january)
	later := w.list(3, january)
	later["oldest"] = january
	w.publish(later, w.key)
	_, err := w.s.Look(t.Context())
	require.NoError(t, err)
	return w
}

// A disk of the logins is put aside where nothing is there to go back to,
// which one that was changed, or that needs a newer app, does not say.
func TestSystem_SaysNotTooOldBesideAnotherReason(t *testing.T) {
	t.Run("changed", func(t *testing.T) {
		w := tooOldBeside(t)
		upper(t, w.at(january, "vmlinuz"))
		_, err := w.start()
		require.ErrorIs(t, err, ErrChanged)
		require.NotErrorIs(t, err, ErrTooOld)
		assert.ErrorContains(t, err, "the oldest that may start")
	})
	t.Run("needs a newer app", func(t *testing.T) {
		w := newLinuxes(t)
		w.has(1, december)
		w.release = "0.2.0"
		newer := w.list(2, january)
		newer["oldestApp"] = "0.1.6"
		w.publish(newer, w.key)
		_, err := w.s.Look(t.Context())
		require.NoError(t, err)
		require.NoError(t, w.s.Bring(t.Context()))
		later := w.list(3, january)
		later["oldest"] = january
		w.publish(later, w.key)
		_, err = w.s.Look(t.Context())
		require.NoError(t, err)
		// An app that was put back runs the older one alone.
		w.s.app = "0.1.6-dev.11"
		_, err = w.start()
		require.ErrorIs(t, err, ErrAppTooOld)
		require.NotErrorIs(t, err, ErrTooOld)
		assert.ErrorContains(t, err, "the oldest that may start")
	})
}

// A list with a higher number may name an older system than one before it.
func TestSystem_PassesOverTheNewestWhereItIsTooOld(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, january)
	first, err := w.start()
	require.NoError(t, err)
	require.NoError(t, w.s.Answered(first))
	w.release = "0.2.0"
	w.has(2, december)
	later := w.list(3, january)
	later["oldest"] = january
	w.publish(later, w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
	require.DirExists(t, w.dir("0.1.0", january))
	require.DirExists(t, w.dir("0.2.0", december))
	got, err := w.start()
	require.NoError(t, err)
	assert.Equal(t, january, got.Snapshot)
	require.ErrorIs(t, got.Passed, ErrTooOld)
}

func TestSystem_SaysBothWhyTheNewestWasPassedOverAndWhyTheOneBeforeDoesNotStart(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	w.release = "0.2.0"
	w.has(2, january)
	failed, err := w.start()
	require.NoError(t, err)
	require.NoError(t, w.s.Failed(failed))
	// No copy can be made in it, as for a moment on a full disk.
	require.NoError(t, os.Chmod(w.s.folder, 0o500))
	t.Cleanup(func() { _ = os.Chmod(w.s.folder, 0o700) })
	_, err = w.start()
	require.ErrorContains(t, err, "did not start when it was last tried")
	require.ErrorIs(t, err, fs.ErrPermission)
}

// A list that was signed once is not one that may be put back.
func TestSystem_StartsNothingByAListOlderThanOneItTook(t *testing.T) {
	w := newLinuxes(t)
	w.has(1, december)
	old, err := os.ReadFile(filepath.Join(w.s.folder, listName))
	require.NoError(t, err)
	w.release = "0.2.0"
	w.has(2, january)
	require.NoError(t, os.WriteFile(filepath.Join(w.s.folder, listName), old, 0o600))
	_, err = w.start()
	require.ErrorIs(t, err, ErrChanged)
}
