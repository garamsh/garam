package main

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	"github.com/garamsh/garam/garam-desktop/internal/folders"
)

// With no system brought the holder makes its folders and then has nothing
// to hold. Each is closed to what the folder above allows.
func TestOnWindows_TheHoldersFoldersAreThePersonsAlone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("LocalAppData", filepath.Join(home, "AppData", "Local"))

	_, err := run()

	require.Error(t, err)
	at, err := folders.GaramsLinux(folders.Env{
		Getenv: func(string) string { return filepath.Join(home, "AppData", "Local") },
		Home:   func() (string, error) { return home, nil },
	})
	require.NoError(t, err)
	for _, dir := range []string{at.Disks, at.Systems, at.Programs, at.Bridge, filepath.Dir(at.Log)} {
		sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		require.NoError(t, err, dir)
		control, _, err := sd.Control()
		require.NoError(t, err)
		assert.NotZero(t, control&windows.SE_DACL_PROTECTED, "%s takes what the folder above allows: %s", dir, sd)
	}
}
