package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

func TestCoworkPageService_TellsThePageOfEveryWriteOfThePersonsOwnSpace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cowork")
	store, err := disk.Open(t.Context(), dir, &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	var told []string
	nodes := app.NewCoworkService(store, disk.OpenPins(disk.PinsPath(dir)), func(event string, data any) {
		told = append(told, event)
	})
	s := app.NewCoworkPageService(store, nil, nodes, nil, &marks{})

	p, err := s.Create(t.Context(), "", "", "")
	require.NoError(t, err)
	title := "Plans"
	p, err = s.Change(t.Context(), "", p.ID, document.CoworkPageEdit{Title: &title, Version: p.Version})
	require.NoError(t, err)
	require.NoError(t, s.Trash(t.Context(), "", p.ID))

	assert.Equal(t, []string{app.CoworkChanged, app.CoworkChanged, app.CoworkChanged}, told)
	assert.Equal(t, app.CoworkNotices{}, s.Notices())
}

// A PC whose keyring is locked at start says so and takes no writing;
// unlocked, it lists what the disk held, without a restart.
func TestCoworkPageService_ALockedCoworkSaysSoAndUnlockOpensWhatTheDiskHeld(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cowork")
	ring := &pagetest.Keyring{}
	before, err := disk.Open(t.Context(), dir, ring, time.Now)
	require.NoError(t, err)
	kept, err := before.CreatePage(t.Context(), "owner", "", "")
	require.NoError(t, err)

	ring.Shut = true
	store, err := disk.Open(t.Context(), dir, ring, time.Now)
	require.NoError(t, err)
	var told []string
	nodes := app.NewCoworkService(store, disk.OpenPins(disk.PinsPath(dir)), func(event string, data any) {
		told = append(told, event)
	})
	moved := 0
	s := app.WithUnlocked(app.NewCoworkPageService(store, nil, nodes, nil, &marks{}), func(context.Context) error {
		moved++
		return nil
	})
	assert.Equal(t, app.CoworkNotices{Locked: page.CodeLocked}, s.Notices())
	_, err = s.Create(t.Context(), "", "", "")
	assert.ErrorIs(t, err, page.ErrLocked)
	assert.ErrorIs(t, s.Unlock(t.Context()), page.ErrLocked)
	assert.Empty(t, told)
	assert.Zero(t, moved)

	ring.Shut = false
	require.NoError(t, s.Unlock(t.Context()))
	assert.Equal(t, app.CoworkNotices{}, s.Notices())
	pages, err := s.Pages(t.Context(), "", false)
	require.NoError(t, err)
	var ids []string
	for _, p := range pages.Pages {
		ids = append(ids, p.ID)
	}
	assert.Contains(t, ids, kept.ID)
	assert.True(t, pages.Folders, "this PC's pages keep folders")
	assert.Equal(t, []string{app.CoworkChanged}, told)
	assert.Equal(t, 1, moved)
}

func TestCoworkPageService_ATemplateCarriesThePagesMark(t *testing.T) {
	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "cowork")
	store, err := disk.Open(ctx, dir, &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	nodes := app.NewCoworkService(store, disk.OpenPins(disk.PinsPath(dir)), func(string, any) {})
	kept := marks{}
	s := app.NewCoworkPageService(store, nil, nodes, nil, kept)
	p, err := s.Create(ctx, "", "", "")
	require.NoError(t, err)

	plain, err := s.SaveTemplate(ctx, "", p.ID)
	require.NoError(t, err)
	assert.Zero(t, kept[plain.ID])

	kept[p.ID] = message.MarkOutside
	template, err := s.SaveTemplate(ctx, "", p.ID)
	require.NoError(t, err)
	assert.Equal(t, message.MarkOutside, kept[template.ID])
	made, err := s.StartTemplate(ctx, "", template.ID, "", "")
	require.NoError(t, err)
	assert.Equal(t, message.MarkOutside, kept[made.ID])
}

func TestCoworkPageService_APageBroughtBackIsGivenItsTask(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cowork")
	store, err := disk.Open(t.Context(), dir, &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	nodes := app.NewCoworkService(store, disk.OpenPins(disk.PinsPath(dir)), func(string, any) {})
	moved := 0
	s := app.WithRestored(app.NewCoworkPageService(store, nil, nodes, nil, &marks{}), func(context.Context) error {
		moved++
		return nil
	})
	p, err := s.Create(t.Context(), "", "", "")
	require.NoError(t, err)
	require.Error(t, s.Restore(t.Context(), "", p.ID))
	require.Zero(t, moved)
	require.NoError(t, s.Trash(t.Context(), "", p.ID))

	require.NoError(t, s.Restore(t.Context(), "", p.ID))

	assert.Equal(t, 1, moved)
}
