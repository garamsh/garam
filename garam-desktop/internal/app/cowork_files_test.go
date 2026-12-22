package app_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/fileserve"
)

const appOrigin = "wails://localhost"

// request sends one request to an address of the port from the app's
// page.
func request(t *testing.T, method, address, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, address, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Origin", appOrigin)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	got, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	return res.StatusCode, string(got)
}

func filesService(t *testing.T, saveTo string) (*app.CoworkFileService, *disk.Store) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "cowork")
	store, err := disk.Open(t.Context(), dir, &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	port, err := fileserve.Listen(appOrigin, time.Now)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, port.Close()) })
	nodes := app.NewCoworkService(store, disk.OpenPins(disk.PinsPath(dir)), func(string, any) {})
	return app.NewCoworkFileService(store, nil, port, nodes,
		func(string) (string, error) { return saveTo, nil }), store
}

func TestCoworkFiles_GoInThroughThePortAndComeBackFromIt(t *testing.T) {
	saved := filepath.Join(t.TempDir(), "saved.html")
	s, store := filesService(t, saved)
	ctx := t.Context()
	const data = "<!doctype html><p>hello</p>"

	up, err := s.Start(ctx, "", document.CoworkUploadStart{Name: "a.html", Size: int64(len(data))})
	require.NoError(t, err)
	address, err := s.PartAddress(ctx, "", up.ID, 0)
	require.NoError(t, err)
	status, body := request(t, http.MethodPut, address, "short")
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Contains(t, body, `"code":"cowork.upload_part"`)
	status, _ = request(t, http.MethodPut, address, data)
	require.Equal(t, http.StatusNoContent, status)
	file, err := s.Finish(ctx, "", up.ID)
	require.NoError(t, err)

	about, err := s.About(ctx, "", file.Page)
	require.NoError(t, err)
	assert.Equal(t, &file, about)
	read, err := s.ReadAddress(ctx, "", file.Page)
	require.NoError(t, err)
	status, body = request(t, http.MethodGet, read, "")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, data, body)
	view, err := s.ViewAddress(ctx, "", file.Page)
	require.NoError(t, err)
	status, body = request(t, http.MethodGet, view, "")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, data, body)
	require.NoError(t, s.Download(ctx, "", file.Page))
	got, err := os.ReadFile(saved)
	require.NoError(t, err)
	assert.Equal(t, data, string(got))

	// Deleted, its addresses end.
	require.NoError(t, store.TrashPage(ctx, "owner", file.Page))
	require.NoError(t, store.PurgePage(ctx, file.Page))
	status, _ = request(t, http.MethodGet, read, "")
	assert.Equal(t, http.StatusNotFound, status)
}

func TestCoworkFiles_APageWithoutAFileIsNone(t *testing.T) {
	s, store := filesService(t, "")
	page, err := store.CreatePage(t.Context(), "owner", "", "")
	require.NoError(t, err)

	about, err := s.About(t.Context(), "", page.ID)

	require.NoError(t, err)
	assert.Nil(t, about)
}
