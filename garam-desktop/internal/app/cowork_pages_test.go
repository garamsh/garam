package app_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
)

func TestCoworkPageService_TellsThePageOfEveryWriteOfThePersonsOwnSpace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cowork")
	store, err := disk.Open(t.Context(), dir, &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	var told []string
	nodes := app.NewCoworkService(store, disk.OpenPins(disk.PinsPath(dir)), func(event string, data any) {
		told = append(told, event)
	})
	s := app.NewCoworkPageService(store, nil, nodes)

	p, err := s.Create(t.Context(), "", "", "")
	require.NoError(t, err)
	title := "Plans"
	p, err = s.Change(t.Context(), "", p.ID, document.CoworkPageEdit{Title: &title, Version: p.Version})
	require.NoError(t, err)
	require.NoError(t, s.Trash(t.Context(), "", p.ID))

	assert.Equal(t, []string{app.CoworkChanged, app.CoworkChanged, app.CoworkChanged}, told)
	assert.Equal(t, app.CoworkNotices{}, s.Notices())
}
