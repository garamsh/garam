//go:build linux || darwin

package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/versions"
	"github.com/garamsh/garam/lib/versions/versionstest"
)

const rootHash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// releases are the programs on the release storage and a Mac that has
// none.
type releases struct {
	*world
	folder string
}

func newReleases(t *testing.T) *releases {
	t.Helper()
	w := newWorld(t)
	w.u.free = func(string) (uint64, error) { return 1 << 40, nil }
	return &releases{w, filepath.Join(t.TempDir(), "programs")}
}

// of is the programs as the app of version holds them.
func (r *releases) of(version string) *LinuxPrograms {
	return &LinuxPrograms{u: r.u, folder: r.folder, app: version, keys: func() (openpgp.EntityList, error) { return versions.ReadKeys(r.u.keys) }}
}

// image is what the image of a version holds.
func image(version string) []byte { return []byte(strings.Repeat(version+" ", 2048)) }

// publish puts the image of version and its list, signed by key, in the
// storage.
func (r *releases) publish(version string, key *openpgp.Entity) {
	r.t.Helper()
	content := image(version)
	sum := sha256.Sum256(content)
	name := versions.ProgramsImage(version, runtime.GOARCH)
	list, err := json.Marshal(versions.Programs{
		Product: "garam-linux-programs", Architecture: runtime.GOARCH, Version: version,
		Image:    versions.Archive{Name: name, Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:])},
		RootHash: rootHash, HashOffset: 4096,
	})
	require.NoError(r.t, err)
	r.files["/"+version+"/"+name] = content
	listName, signed := versions.ProgramsList(runtime.GOARCH)
	r.files["/"+version+"/"+listName] = list
	r.files["/"+version+"/"+signed] = versionstest.Sign(r.t, key, list, now)
}

// has publishes and brings the image of version.
func (r *releases) has(version string) *LinuxPrograms {
	r.t.Helper()
	r.publish(version, r.key)
	p := r.of(version)
	require.NoError(r.t, p.Look(r.t.Context()))
	require.NoError(r.t, p.Bring(r.t.Context()))
	return p
}

func (r *releases) here() []string {
	r.t.Helper()
	entries, err := os.ReadDir(r.folder)
	require.NoError(r.t, err)
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	return dirs
}

func TestLinuxPrograms_BringsTheImageOfTheAppsReleaseAndOpensItByItsRootHash(t *testing.T) {
	r := newReleases(t)
	r.publish("0.1.6", r.key)
	p := r.of("0.1.6")
	_, err := p.Image("s")
	require.ErrorIs(t, err, ErrNoPrograms)
	require.NoError(t, p.Look(t.Context()))
	got, total, err := p.Progress()
	require.NoError(t, err)
	assert.Equal(t, int64(0), got)
	assert.Equal(t, int64(len(image("0.1.6"))), total)

	require.NoError(t, p.Bring(t.Context()))

	got, total, err = p.Progress()
	require.NoError(t, err)
	assert.Equal(t, total, got)
	img, err := p.Image("s")
	require.NoError(t, err)
	assert.Equal(t, "0.1.6", img.Version)
	assert.Equal(t, "garam.programs="+rootHash+" garam.programsoffset=4096", img.Words)
	whole := sha256.Sum256(image("0.1.6"))
	assert.Equal(t, hex.EncodeToString(whole[:]), img.Sum)
	content, err := os.ReadFile(img.Path)
	require.NoError(t, err)
	assert.Equal(t, image("0.1.6"), content)
	// A release's files are never replaced, so nothing more is asked.
	asked := len(r.asked)
	require.NoError(t, p.Look(t.Context()))
	require.NoError(t, p.Bring(t.Context()))
	assert.Len(t, r.asked, asked)
}

func TestLinuxPrograms_KeepsNothingThatGaramDidNotRelease(t *testing.T) {
	for name, publish := range map[string]func(r *releases){
		"of another key": func(r *releases) { r.publish("0.1.6", versionstest.Key(r.t, now.Add(-240*3600e9), 0)) },
		"a list of another release": func(r *releases) {
			r.publish("0.1.5", r.key)
			list, signed := versions.ProgramsList(runtime.GOARCH)
			for _, name := range []string{list, signed} {
				r.files["/0.1.6/"+name] = r.files["/0.1.5/"+name]
			}
		},
		"another image": func(r *releases) {
			r.publish("0.1.6", r.key)
			name := "/0.1.6/" + versions.ProgramsImage("0.1.6", runtime.GOARCH)
			r.files[name] = append([]byte("x"), r.files[name][1:]...)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReleases(t)
			publish(r)
			p := r.of("0.1.6")
			err := p.Look(t.Context())
			if err == nil {
				err = p.Bring(t.Context())
			}
			require.ErrorIs(t, err, ErrRefused)
			_, err = p.Image("s")
			require.ErrorIs(t, err, ErrNoPrograms)
		})
	}
}

// The file is a program of the person's to change, and is read again
// before each start.
func TestLinuxPrograms_StartsNoImageThatWasChanged(t *testing.T) {
	r := newReleases(t)
	p := r.has("0.1.6")
	img, err := p.Image("s")
	require.NoError(t, err)
	content := image("0.1.6")
	content[0] = 'x'
	require.NoError(t, os.WriteFile(img.Path, content, 0o600))
	_, err = p.Image("s")
	require.ErrorIs(t, err, ErrChanged)

	require.NoError(t, p.Look(t.Context()))
	require.NoError(t, p.Bring(t.Context()))
	_, err = p.Image("s")
	require.NoError(t, err)
}

func TestLinuxPrograms_GoesBackToTheImageThatAnsweredLastAndNoOther(t *testing.T) {
	r := newReleases(t)
	before := r.has("0.1.5")
	answered, err := before.Image("s")
	require.NoError(t, err)
	require.NoError(t, before.Answered(answered))

	// A newer app that has not brought its own yet starts the one before.
	app := r.of("0.1.6")
	img, err := app.Image("s")
	require.NoError(t, err)
	assert.Equal(t, "0.1.5", img.Version)
	require.Error(t, img.Passed)
	_, err = app.Before(img)
	require.ErrorIs(t, err, ErrNoPrograms)

	app = r.has("0.1.6")
	img, err = app.Image("s")
	require.NoError(t, err)
	assert.Equal(t, "0.1.6", img.Version)
	require.NoError(t, img.Passed)
	old, err := app.Before(img)
	require.NoError(t, err)
	assert.Equal(t, "0.1.5", old.Version)

	// An older release put where the last one was is not taken for it.
	r.has("0.1.4")
	require.DirExists(t, filepath.Join(r.folder, "0.1.5"))
	require.NoError(t, os.RemoveAll(filepath.Join(r.folder, "0.1.5")))
	require.NoError(t, os.Rename(filepath.Join(r.folder, "0.1.4"), filepath.Join(r.folder, "0.1.5")))
	_, err = app.Before(img)
	require.ErrorIs(t, err, ErrChanged)
}

func TestLinuxPrograms_PassesOverAnImageThatDidNotStartWithThatSystem(t *testing.T) {
	r := newReleases(t)
	before := r.has("0.1.5")
	answered, err := before.Image("s")
	require.NoError(t, err)
	require.NoError(t, before.Answered(answered))
	app := r.has("0.1.6")
	img, err := app.Image("s")
	require.NoError(t, err)

	require.NoError(t, app.Failed(img, "s"))

	got, err := app.Image("s")
	require.NoError(t, err)
	assert.Equal(t, "0.1.5", got.Version)
	require.Error(t, got.Passed)
	got, err = app.Image("another")
	require.NoError(t, err)
	assert.Equal(t, "0.1.6", got.Version)
}

func TestLinuxPrograms_KeepsTheImageBeforeUntilTheNewOneAnswered(t *testing.T) {
	r := newReleases(t)
	first := r.has("0.1.4")
	img, err := first.Image("s")
	require.NoError(t, err)
	require.NoError(t, first.Answered(img))
	app := r.has("0.1.5")
	assert.Equal(t, []string{"0.1.4", "0.1.5"}, r.here())

	img, err = app.Image("s")
	require.NoError(t, err)
	require.NoError(t, app.Answered(img))
	assert.Equal(t, []string{"0.1.5"}, r.here())

	// What runs is not removed, nor what a newer app brought meanwhile.
	release, err := app.Runs(img)
	require.NoError(t, err)
	next := r.has("0.1.6")
	require.NoError(t, app.Answered(img))
	assert.Equal(t, []string{"0.1.5", "0.1.6"}, r.here())
	newest, err := next.Image("s")
	require.NoError(t, err)
	require.NoError(t, next.Answered(newest))
	assert.Equal(t, []string{"0.1.5", "0.1.6"}, r.here())
	release()
	require.NoError(t, next.Answered(newest))
	assert.Equal(t, []string{"0.1.6"}, r.here())
}

func TestLinuxPrograms_AsksForRoomBeforeItDownloads(t *testing.T) {
	r := newReleases(t)
	r.publish("0.1.6", r.key)
	p := r.of("0.1.6")
	require.NoError(t, p.Look(t.Context()))
	r.u.free = func(string) (uint64, error) { return uint64(len(image("0.1.6"))), nil }
	require.ErrorIs(t, p.Bring(t.Context()), ErrSpace)
}

// One set-up brings both, and a system starts only where there is an
// image.
func TestLinux_BringsTheSystemAndTheProgramsTogether(t *testing.T) {
	w := newLinuxes(t)
	r := &releases{w.world, filepath.Join(t.TempDir(), "programs")}
	both := Linux{Systems: w.s, Programs: r.of("0.1.6")}
	w.publish(w.list(1, december), w.key)
	r.publish("0.1.6", w.key)

	_, err := both.Look(t.Context())
	require.NoError(t, err)
	_, want, err := w.s.Progress()
	require.NoError(t, err)
	_, total, err := both.Progress()
	require.NoError(t, err)
	assert.Equal(t, want+int64(len(image("0.1.6"))), total)
	require.NoError(t, w.s.Bring(t.Context()))
	_, err = both.System()
	require.ErrorIs(t, err, ErrNoPrograms)

	require.NoError(t, both.Bring(t.Context()))
	got, err := both.System()
	require.NoError(t, err)
	require.NoError(t, got.Close())

	// A newer app's image comes though no new system may be taken.
	both.Programs = r.of("0.1.7")
	r.publish("0.1.7", w.key)
	require.NoError(t, both.Programs.Look(t.Context()))
	w.u.now = func() time.Time { return now.Add(48 * time.Hour) }
	require.ErrorIs(t, both.Bring(t.Context()), ErrListExpired)
	img, err := both.Programs.Image("s")
	require.NoError(t, err)
	assert.Equal(t, "0.1.7", img.Version)
}

// The file that says which image answered last is not signed.
func TestLinuxPrograms_GoesBackToNoImageOlderThanTheOldestOrNewerThanTheApp(t *testing.T) {
	r := newReleases(t)
	app := r.has("0.1.6")
	for _, last := range []string{"0.1.5", "0.1.7"} {
		r.has(last)
		require.NoError(t, os.WriteFile(filepath.Join(r.folder, lastName), []byte(last+"\n"), 0o600))
		require.DirExists(t, filepath.Join(r.folder, last))
		app.oldest = "0.1.6"
		_, err := app.Before(LinuxImage{Version: "0.1.6"})
		require.ErrorIs(t, err, ErrNoPrograms, last)
	}
	assert.Equal(t, oldestPrograms, NewLinuxPrograms("", nil, r.folder, "0.2.0").oldest)
}

// A list that does not come holds back neither the other nor what is
// here of it.
func TestLinux_LooksForBothAndSaysWhereOneCame(t *testing.T) {
	w := newLinuxes(t)
	r := &releases{w.world, filepath.Join(t.TempDir(), "programs")}
	both := Linux{Systems: w.s, Programs: r.of("0.1.6")}
	r.publish("0.1.6", w.key)

	// No list of a system is published.
	_, err := both.Look(t.Context())
	require.ErrorIs(t, err, ErrPartly)
	require.Error(t, both.Bring(t.Context()))
	_, total, err := both.Progress()
	require.NoError(t, err)
	assert.Equal(t, int64(len(image("0.1.6"))), total)
	assert.DirExists(t, filepath.Join(r.folder, "0.1.6"))

	both.Programs = r.of("0.1.7")
	_, err = both.Look(t.Context())
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrPartly)
}
