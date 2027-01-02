package folders

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// at is an absolute path on the system the test runs on.
func at(t *testing.T, elem ...string) string {
	t.Helper()
	return filepath.Join(append([]string{filepath.VolumeName(t.TempDir()) + string(filepath.Separator)}, elem...)...)
}

func env(home string, vars map[string]string) Env {
	return Env{Getenv: func(k string) string { return vars[k] }, Home: func() (string, error) { return home, nil }}
}

type paths struct{ data, credentials, lock string }

func pathsOn(t *testing.T, goos string, e Env) paths {
	t.Helper()
	d, err := data(goos, e)
	require.NoError(t, err)
	c, err := credentials(goos, e)
	require.NoError(t, err)
	l, err := sessionLock(goos, e)
	require.NoError(t, err)
	return paths{d, c, l}
}

// These are where every release before this one kept its files on Linux.
// A change here moves a person's data.
func TestLinux_KeepsEveryPathItHad(t *testing.T) {
	home := at(t, "home", "a")
	for name, c := range map[string]struct {
		vars map[string]string
		want paths
	}{
		"with no variable": {nil, paths{
			filepath.Join(home, ".local", "share", "garam", "desktop"),
			filepath.Join(home, ".config", "garam", "desktop", "credentials"),
			filepath.Join(home, ".config", "garam", "desktop", "session.lock"),
		}},
		"with the XDG variables": {map[string]string{
			"XDG_DATA_HOME": at(t, "d"), "XDG_CONFIG_HOME": at(t, "c"), "XDG_RUNTIME_DIR": at(t, "r"),
			"LocalAppData": at(t, "ignored"),
		}, paths{
			at(t, "d", "garam", "desktop"),
			at(t, "c", "garam", "desktop", "credentials"),
			at(t, "r", "garam-desktop-session.lock"),
		}},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, pathsOn(t, "linux", env(home, c.vars)))
		})
	}
}

func TestLinux_RelativeXDGDataIsIgnored(t *testing.T) {
	home := at(t, "home", "a")

	got, err := data("linux", env(home, map[string]string{"XDG_DATA_HOME": "relative"}))

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".local", "share", "garam", "desktop"), got)
}

func TestMacOS_KeepsUnderTheLibraryAndReadsNoXDG(t *testing.T) {
	home := at(t, "Users", "a")
	xdg := map[string]string{"XDG_DATA_HOME": at(t, "d"), "XDG_CONFIG_HOME": at(t, "c"), "XDG_RUNTIME_DIR": at(t, "r")}

	got := pathsOn(t, "darwin", env(home, xdg))

	support := filepath.Join(home, "Library", "Application Support", "garam")
	assert.Equal(t, paths{
		filepath.Join(support, "desktop"),
		filepath.Join(support, "config", "credentials"),
		filepath.Join(home, "Library", "Caches", "garam", "run", "garam-desktop-session.lock"),
	}, got)
}

func TestWindows_KeepsUnderLocalAppDataAndReadsNoXDG(t *testing.T) {
	local := at(t, "Users", "a", "AppData", "Local")
	vars := map[string]string{"LocalAppData": local, "XDG_DATA_HOME": at(t, "d"), "XDG_CONFIG_HOME": at(t, "c"), "XDG_RUNTIME_DIR": at(t, "r")}

	got := pathsOn(t, "windows", env(at(t, "home"), vars))

	assert.Equal(t, paths{
		filepath.Join(local, "garam", "desktop"),
		filepath.Join(local, "garam", "config", "credentials"),
		filepath.Join(local, "garam", "run", "garam-desktop-session.lock"),
	}, got)
}

func TestWindows_WithNoLocalAppDataThereIsNoFolder(t *testing.T) {
	_, err := data("windows", env(at(t, "home"), nil))

	assert.Error(t, err)
}

func TestLinux_WithNoHomeThereIsNoFolder(t *testing.T) {
	none := Env{Getenv: func(string) string { return "" }, Home: func() (string, error) { return "", errors.New("no home") }}

	_, err := data("linux", none)

	assert.Error(t, err)
}

// The Linux's folders are the person's alone, and the bridge's is short
// enough for a socket: macOS holds a path to 104 bytes.
func TestGaramsLinux_LiesInTheHomeOfAMac(t *testing.T) {
	// A name longer than most.
	home := at(t, "Users", "abcdefghijklmnopqrstuvwxyz012345")
	l, err := garamsLinux("darwin", env(home, nil))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "Library", "Application Support", "garam", "desktop", "linux"), l.Disks)
	assert.Equal(t, filepath.Join(l.Disks, "systems"), l.Systems)
	assert.Equal(t, filepath.Join(l.Disks, "programs"), l.Programs)
	// The longest name of a socket, and the number it is made beside by.
	under, err := filepath.Rel(home, l.Bridge)
	require.NoError(t, err)
	assert.Less(t, len(filepath.Join("/Users", filepath.Base(home), under, "token-broker.999999")), 104)
	assert.NotContains(t, l.Bridge, "Caches")
	assert.Equal(t, filepath.Join(home, "Library", "Logs", "garam", "linux-holder.log"), l.Log)
	_, err = garamsLinux("linux", env(home, nil))
	require.ErrorIs(t, err, errors.ErrUnsupported)
}

func TestGaramsLinux_KeepsTheDisksOfAWindowsPCOutsideTheAppsData(t *testing.T) {
	home := at(t, "Users", "someone")
	local := filepath.Join(home, "AppData", "Local")

	l, err := garamsLinux("windows", env(home, map[string]string{"LocalAppData": local}))

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".garam", "linux"), l.Disks)
	for _, dir := range []string{l.Systems, l.Programs, l.Bridge, l.Log} {
		under, err := filepath.Rel(filepath.Join(local, "garam"), dir)
		require.NoError(t, err)
		assert.True(t, filepath.IsLocal(under), dir)
	}
	assert.NotEqual(t, l.Systems, l.Programs)
	_, err = garamsLinux("windows", env(home, nil))
	require.Error(t, err)
}

func TestGaramsLinux_OfAWindowsPCHasNoDisksUnderAHomeThatIsNoWholePath(t *testing.T) {
	_, err := garamsLinux("windows", env("home", map[string]string{"LocalAppData": at(t, "local")}))

	assert.Error(t, err)
}
