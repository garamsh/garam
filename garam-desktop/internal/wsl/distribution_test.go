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
	broken string
	// said is what a broken one's run writes.
	said string
	// keeps leaves the disk file where a distribution is unregistered.
	keeps        bool
	folders      map[string]string
	unregistered []string
}

func newFake() *fake {
	return &fake{distributions: map[string]map[string]file{}, said: "Error code: Wsl/Service/CreateInstance/WSL_E_DISK_CORRUPTED"}
}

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
		if err := os.WriteFile(filepath.Join(args[2], "ext4.vhdx"), []byte("disk"), 0o600); err != nil {
			return nil, err
		}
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
			return nil, &wsl.Error{Args: args, Said: f.said, Err: errors.New("exit 1")}
		}
		// The mark's script: it prints a file of root's with mode 644.
		m, ok := f.distributions[args[1]]["/etc/garam/mark.json"]
		if ok && m.uid == 0 && m.mode == 0o644 {
			if _, whole := f.distributions[args[1]]["/etc/garam/whole"]; whole {
				return append(slices.Clone(m.body), "\nwhole\n"...), nil
			}
			return m.body, nil
		}
		return nil, nil
	case "--unregister":
		delete(f.distributions, args[1])
		if at := f.folders[args[1]]; at != "" && !f.keeps {
			if err := os.Remove(filepath.Join(strings.TrimPrefix(at, `\\?\`), "ext4.vhdx")); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		}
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
	assert.Equal(t, []string{"/etc", "/etc/garam", "/etc/garam/mark.json", "/etc/wsl.conf", "/etc/garam/whole"}, f.order)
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

	losses, err := d.Broken(t.Context(), name)
	require.NoError(t, err)
	assert.Equal(t, []wsl.Loss{wsl.LostWork, wsl.LostSignIns}, losses)
	assert.Empty(t, f.unregistered, "asking removes nothing")
	losses, err = d.RemoveBroken(t.Context(), name)
	require.NoError(t, err)

	assert.Equal(t, []wsl.Loss{wsl.LostWork, wsl.LostSignIns}, losses)
	assert.Equal(t, []string{name}, f.unregistered)
	_, err = d.RemoveBroken(t.Context(), name)
	require.NoError(t, err, "it is gone")
}

func TestRemoveBroken_KeepsOneWhoseFailureMayPass(t *testing.T) {
	for said, broken := range map[string]bool{
		"Error code: Wsl/Service/CreateInstance/CreateVm/HCS/HCS_E_HYPERV_NOT_INSTALLED":             false,
		"Error code: Wsl/Service/CreateInstance/CreateVm/HCS/0x800705aa":                             false,
		"Error code: Wsl/Service/CreateInstance/HCS/HCS_E_SERVICE_NOT_AVAILABLE":                     false,
		"<3>WSL (9) ERROR: CreateProcessCommon:885: execvpe(/bin/sh) failed: Cannot allocate memory": false,
		"": false,
		"<3>WSL (9) ERROR: CreateProcessCommon:885: execvpe(/bin/sh) failed: No such file or directory": true,
	} {
		f := newFake()
		d := distributions(t, f)
		d.Locations = f.locations
		name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
		require.NoError(t, err)
		f.broken, f.said = name, said
		_, err = d.RemoveBroken(t.Context(), name)
		if broken {
			require.NoError(t, err, said)
			continue
		}
		require.ErrorIs(t, err, wsl.ErrNotBroken, said)
		assert.Empty(t, f.unregistered, said)
	}
}

func TestRemoveBroken_RemovesARegistrationWithoutItsDisk(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	d.Locations = f.locations
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	f.broken, f.said = name, "Error code: Wsl/Service/CreateInstance/MountVhd/HCS/ERROR_FILE_NOT_FOUND"
	require.NoError(t, os.RemoveAll(f.folders[name]))

	losses, err := d.RemoveBroken(t.Context(), name)

	require.NoError(t, err)
	assert.Empty(t, losses)
	assert.Equal(t, []string{name}, f.unregistered)
}

func TestRemove_DoesNotSucceedWhereTheDiskStays(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	d.Locations = f.locations
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	f.keeps = true

	require.ErrorIs(t, d.Remove(t.Context(), name), wsl.ErrDiskLeft)

	_, err = d.RemoveBroken(t.Context(), name)
	require.ErrorIs(t, err, wsl.ErrDiskLeft, "the registration is gone and the disk is not")
}

func TestRemoveBroken_KeepsWhereItWasCancelled(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	d.Locations = f.locations
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	f.broken = name
	over, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = d.RemoveBroken(over, name)

	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, f.unregistered)
}

func TestRemoveBroken_KeepsALinkToAnotherPlace(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	d.Locations = f.locations
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	f.broken = name
	elsewhere := t.TempDir()
	require.NoError(t, os.RemoveAll(f.folders[name]))
	if err := os.Symlink(elsewhere, f.folders[name]); err != nil {
		t.Skip("this account makes no links")
	}

	_, err = d.RemoveBroken(t.Context(), name)

	require.ErrorIs(t, err, wsl.ErrNotOurs)
	assert.Empty(t, f.unregistered)
}

func TestRemoveBroken_KeepsWhatItCannotTellIsOurs(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	ours := f.folders[name]
	f.broken = name
	_, err = d.RemoveBroken(t.Context(), name)
	require.Error(t, err, "nothing says where it is")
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
		_, err = d.RemoveBroken(t.Context(), name)
		require.ErrorIs(t, err, wsl.ErrNotOurs, what)
	}
	d.Locations = f.locations
	_, err = d.RemoveBroken(t.Context(), "Ubuntu")
	require.ErrorIs(t, err, wsl.ErrNotOurs)
	// One that starts and has no mark of ours is not broken.
	f.broken = ""
	f.distributions[name] = map[string]file{}
	_, err = d.RemoveBroken(t.Context(), name)
	require.ErrorIs(t, err, wsl.ErrNotOurs)
	assert.Empty(t, f.unregistered)
}

// As where the holder was killed in its first import, whose tar was then
// taken for whole.
func TestImport_MakesAnewOneThatWasNotImportedToTheEnd(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	assert.Equal(t, "/etc/garam/whole", f.order[len(f.order)-1], "what says that it is whole is not the last file")
	delete(f.distributions[name], "/etc/garam/whole")

	made, err := d.Made(t.Context())
	require.NoError(t, err)
	assert.Empty(t, made)

	again, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	assert.Equal(t, name, again)
	assert.Equal(t, []string{name}, f.unregistered)

	delete(f.distributions[name], "/etc/garam/whole")
	require.NoError(t, d.Remove(t.Context(), name), "garam made it either way")
}

func TestImport_LeavesAWholeOneOfItsName(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	_, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)

	_, err = d.Import(t.Context(), snapshot, system(t, "./a"))

	require.ErrorIs(t, err, wsl.ErrExists)
	assert.Empty(t, f.unregistered)
}

func TestMade_FailsWhereTheSetupsIdentityWasLost(t *testing.T) {
	f := newFake()
	d := distributions(t, f)
	d.Locations = f.locations
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(d.Folder, "setup")))

	made, err := d.Made(t.Context())

	require.ErrorIs(t, err, wsl.ErrOtherSetup)
	assert.Empty(t, made)
	assert.Contains(t, f.distributions, name)
}
