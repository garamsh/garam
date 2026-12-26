package disk_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
)

func TestMenus_KeepsEachListUntilItIsNamedAgain(t *testing.T) {
	path := disk.MenusPath(filepath.Join(t.TempDir(), "cowork.db"))

	_, err := disk.OpenMenus(path).ChangeMenu(t.Context(), document.CoworkMenuPatch{Order: &[]string{"b", "a"}})
	require.NoError(t, err)
	_, err = disk.OpenMenus(path).ChangeMenu(t.Context(), document.CoworkMenuPatch{Hidden: &[]string{"a"}})
	require.NoError(t, err)
	menu, err := disk.OpenMenus(path).Menu(t.Context())

	require.NoError(t, err)
	assert.Equal(t, document.CoworkMenu{Order: []string{"b", "a"}, Hidden: []string{"a"}}, menu)
}
