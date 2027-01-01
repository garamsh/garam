package wsl_test

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

const snapshot = "20270101T000000Z"

type file struct {
	body []byte
	mode int64
	uid  int
}

// fake is a wsl.exe that holds its distributions in memory.
type fake struct {
	distributions map[string]map[string]file
	// order is the names of the entries of the last import.
	order []string
	// cut fails an import after it was registered.
	cut bool
	// broken is a distribution that no longer starts.
	broken       string
	folders      map[string]string
	unregistered []string
}

func newFake() *fake { return &fake{distributions: map[string]map[string]file{}} }

func (f *fake) Run(_ context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	switch args[0] {
	case "--list":
		if len(f.distributions) == 0 {
			return nil, &wsl.Error{Args: args, Said: "Error code: Wsl/WSL_E_DEFAULT_DISTRO_NOT_FOUND", Err: errors.New("exit 1")}
		}
		var out strings.Builder
		for name := range f.distributions {
			out.WriteString(name + "\r\n")
		}
		return []byte(out.String()), nil
	case "--import":
		if f.folders == nil {
			f.folders = map[string]string{}
		}
		f.folders[args[1]] = args[2]
		files := map[string]file{}
		f.order = nil
		in := tar.NewReader(stdin)
		for {
			h, err := in.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, err
			}
			body, err := io.ReadAll(in)
			if err != nil {
				return nil, err
			}
			name := path.Clean("/" + h.Name)
			f.order = append(f.order, name)
			files[name] = file{body: body, mode: h.Mode, uid: h.Uid}
		}
		f.distributions[args[1]] = files
		if f.cut {
			return nil, errors.New("cut")
		}
		return nil, nil
	case "--distribution":
		if args[1] == f.broken {
			return nil, &wsl.Error{Args: args, Said: "the disk is damaged", Err: errors.New("exit 1")}
		}
		// The mark's script: it prints a file of root's with mode 644.
		m, ok := f.distributions[args[1]]["/etc/garam/mark.json"]
		if ok && m.uid == 0 && m.mode == 0o644 {
			return m.body, nil
		}
		return nil, nil
	case "--unregister":
		delete(f.distributions, args[1])
		f.unregistered = append(f.unregistered, args[1])
		return nil, nil
	}
	return nil, errors.New("unknown")
}

func system(t *testing.T, names ...string) io.Reader {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, name := range names {
		require.NoError(t, w.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644, Size: 1}))
		_, err := w.Write([]byte("x"))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return &b
}

func distributions(t *testing.T, f *fake) wsl.Distributions {
	return wsl.Distributions{WSL: f, Folder: filepath.Join(t.TempDir(), "linux")}
}

func TestImport_MarksTheDistributionBeforeAnythingElseOfIt(t *testing.T) {
	f := newFake()
	d := distributions(t, f)

	name, err := d.Import(t.Context(), snapshot, system(t, "./etc/wsl.conf"))

	require.NoError(t, err)
	assert.Equal(t, "garam-linux-"+snapshot, name)
	assert.Equal(t, []string{"/etc", "/etc/garam", "/etc/garam/mark.json", "/etc/wsl.conf"}, f.order)
	assert.Contains(t, string(f.distributions[name]["/etc/garam/mark.json"].body), `"build":"release"`)
	made, err := d.Made(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{name}, made)
}

func TestImport_RefusesASystemWithAMarkOfItsOwn(t *testing.T) {
	for _, name := range []string{"./etc/garam/mark.json", "etc//garam/other", "./etc/x/../garam"} {
		f := newFake()

		_, err := distributions(t, f).Import(t.Context(), snapshot, system(t, name))

		require.Error(t, err, name)
		assert.Empty(t, f.distributions, name)
	}
}

func TestImport_RemovesOneThatWasNotMadeWhole(t *testing.T) {
	f := newFake()
	f.cut = true
	d := distributions(t, f)

	_, err := d.Import(t.Context(), snapshot, system(t, "./a"))

	require.Error(t, err)
	assert.Empty(t, f.distributions)
	left, err := os.ReadDir(d.Folder)
	require.NoError(t, err)
	require.Len(t, left, 1)
	assert.Equal(t, "setup", left[0].Name())
}

func TestImport_LeavesADistributionOfTheNameAsItIs(t *testing.T) {
	f := newFake()
	f.distributions["garam-linux-"+snapshot] = map[string]file{}

	_, err := distributions(t, f).Import(t.Context(), snapshot, system(t, "./a"))

	require.ErrorIs(t, err, wsl.ErrExists)
	assert.Empty(t, f.unregistered)
}

func TestRemove_TouchesNoDistributionThatLacksTheMarkOfThisBuildAndSetup(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	made := f.distributions[name]["/etc/garam/mark.json"]
	other := d
	other.Folder = filepath.Join(t.TempDir(), "linux")
	development := d
	development.Development = true

	written := made
	written.mode = 0o666
	theirs := made
	theirs.uid = 1000
	for what, mark := range map[string]*file{"no mark": nil, "a mark others write": &written, "a mark of the account's": &theirs, "nonsense": {body: []byte("garam"), mode: 0o644}} {
		f.distributions[name] = map[string]file{}
		if mark != nil {
			f.distributions[name]["/etc/garam/mark.json"] = *mark
		}
		require.ErrorIs(t, d.Remove(t.Context(), name), wsl.ErrNotOurs, what)
	}
	f.distributions[name] = map[string]file{"/etc/garam/mark.json": made}
	require.ErrorIs(t, other.Remove(t.Context(), name), wsl.ErrNotOurs, "another setup's")
	require.ErrorIs(t, development.Remove(t.Context(), name), wsl.ErrNotOurs, "a release's, by a development build")
	// A development build's name with this mark is not a release's to remove.
	f.distributions["garam-linux-dev-"+snapshot] = f.distributions[name]
	require.ErrorIs(t, d.Remove(t.Context(), "garam-linux-dev-"+snapshot), wsl.ErrNotOurs)
	f.distributions["Ubuntu"] = f.distributions[name]
	require.ErrorIs(t, d.Remove(t.Context(), "Ubuntu"), wsl.ErrNotOurs)
	assert.Empty(t, f.unregistered)

	require.NoError(t, d.Remove(t.Context(), name))
	assert.True(t, slices.Equal([]string{name}, f.unregistered))
}

func TestImport_KeepsTheSetupsIdentity(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	first, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	second, err := d.Import(t.Context(), "20270201T000000Z", system(t, "./a"))
	require.NoError(t, err)

	made, err := d.Made(t.Context())

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{first, second}, made)
}

func TestError_SaysWhatWSLSaid(t *testing.T) {
	units := utf16.Encode([]rune("virtualization is off"))
	b := make([]byte, 2*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(b[2*i:], u)
	}
	assert.Equal(t, "virtualization is off", wsl.Text(b))
	assert.Equal(t, "plain", wsl.Text([]byte("plain")))
}

func (f *fake) locations(name string) ([]string, error) { return []string{f.folders[name]}, nil }

func TestRemove_LeavesNoEmptyFolderOfADisk(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	kept := filepath.Join(d.Folder, name+"-1")
	require.NoError(t, os.MkdirAll(filepath.Join(kept, "something"), 0o700))
	other := filepath.Join(d.Folder, "garam-linux-20270201T000000Z-2")
	require.NoError(t, os.Mkdir(other, 0o700))

	require.NoError(t, d.Remove(t.Context(), name))

	assert.NoDirExists(t, f.folders[name])
	assert.DirExists(t, kept, "it holds something")
	assert.DirExists(t, other, "another's")
}

func TestRemoveBroken_RemovesOneOfOursThatDoesNotStart(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	d.Locations = f.locations
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	f.broken = name
	require.Error(t, d.Remove(t.Context(), name), "the ordinary removal cannot read its mark")
	// As Windows may record it.
	f.folders[name] = `\\?\` + f.folders[name]

	require.NoError(t, d.RemoveBroken(t.Context(), name))

	assert.Equal(t, []string{name}, f.unregistered)
	require.NoError(t, d.RemoveBroken(t.Context(), name), "it is gone")
}

func TestRemoveBroken_KeepsWhatItCannotTellIsOurs(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	ours := f.folders[name]
	f.broken = name
	require.Error(t, d.RemoveBroken(t.Context(), name), "nothing says where it is")
	for what, at := range map[string][]string{
		"nowhere":            nil,
		"elsewhere":          {filepath.Join(t.TempDir(), name+"-1")},
		"registered twice":   {ours, ours},
		"under a folder":     {filepath.Join(ours, name+"-1")},
		"the folder itself":  {d.Folder},
		"another's folder":   {filepath.Join(d.Folder, "Ubuntu")},
		"with no digits":     {filepath.Join(d.Folder, name+"-")},
		"of another version": {filepath.Join(d.Folder, "garam-linux-20270201T000000Z-1")},
	} {
		d.Locations = func(string) ([]string, error) { return at, nil }
		require.ErrorIs(t, d.RemoveBroken(t.Context(), name), wsl.ErrNotOurs, what)
	}
	d.Locations = f.locations
	require.ErrorIs(t, d.RemoveBroken(t.Context(), "Ubuntu"), wsl.ErrNotOurs)
	// One that starts and has no mark of ours is not broken.
	f.broken = ""
	f.distributions[name] = map[string]file{}
	require.ErrorIs(t, d.RemoveBroken(t.Context(), name), wsl.ErrNotOurs)
	assert.Empty(t, f.unregistered)
}
