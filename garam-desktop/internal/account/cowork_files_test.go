package account_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// filesAPI is an organization's files: one file page, and one upload.
type filesAPI struct {
	signIn shopAPI
	data   []byte
	// denied says the person lost access.
	denied bool
	ranges []string
	parts  map[string][]byte
	draft  string
}

func (a *filesAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	w.Header().Set("Content-Type", "application/json")
	page := orgPage("p", "", "notes.bin")
	page["kind"], page["file"] = "file", map[string]any{"name": "보고서.bin", "mediaType": "video/mp4", "bytes": len(a.data)}
	upload := map[string]any{"id": "u1", "size": 5, "partSize": cowork.PieceSize, "parts": nil, "expiresAt": placedAt}
	problem := func(status int, body map[string]any) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(status)
		body["type"], body["title"], body["kind"], body["status"] = "about:blank", "no", "no", status
		_ = json.NewEncoder(w).Encode(body)
	}
	switch {
	case strings.HasPrefix(path, "/v1/auth/") || issuertest.Handles(path):
		a.signIn.ServeHTTP(w, r)
	case a.denied:
		problem(http.StatusForbidden, map[string]any{"detail": "not yours", "reason": "cowork.no_access"})
	case path == "/v1/orgs/acme/cowork/pages/p":
		_ = json.NewEncoder(w).Encode(page)
	case path == "/v1/orgs/acme/cowork/nodes/p/file":
		a.ranges = append(a.ranges, r.URL.Query().Get("version")+" "+r.Header.Get("Range"))
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(a.data))
	case path == "/v1/orgs/acme/cowork/usage":
		_ = json.NewEncoder(w).Encode(map[string]any{"bytes": 0, "limit": 0, "files": map[string]any{
			"available": true, "fileLimit": 500, "limit": 100, "used": 30, "reserved": 20, "returning": 10,
			"returnsAt": "2026-12-23T00:00:00Z",
		}})
	case path == "/v1/orgs/acme/cowork/uploads" && r.Method == http.MethodPost:
		draft, _ := io.ReadAll(r.Body)
		a.draft = string(draft)
		if strings.Contains(a.draft, `"big"`) {
			problem(http.StatusTooManyRequests, map[string]any{
				"detail": "no room", "reason": "cowork.files_full", "left": 5, "returning": 9,
			})
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(upload)
	case path == "/v1/orgs/acme/cowork/uploads/u1" && r.Method == http.MethodGet:
		_ = json.NewEncoder(w).Encode(upload)
	case path == "/v1/orgs/acme/cowork/uploads/u1/parts/0":
		data, _ := io.ReadAll(r.Body)
		a.parts = map[string][]byte{"0": data}
		w.WriteHeader(http.StatusNoContent)
	case path == "/v1/orgs/acme/cowork/uploads/u1/parts/1":
		w.Header().Set("Retry-After", "2")
		problem(http.StatusTooManyRequests, map[string]any{"detail": "too many", "reason": "cowork.pieces_held"})
	case path == "/v1/orgs/acme/cowork/uploads/u1/parts/2":
		w.Header().Set("Retry-After", "3")
		problem(http.StatusServiceUnavailable, map[string]any{"detail": "full"})
	case path == "/v1/orgs/acme/cowork/uploads/u1/finish":
		_ = json.NewEncoder(w).Encode(page)
	case path == "/v1/orgs/acme/cowork/uploads/u1" && r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	default:
		problem(http.StatusNotFound, map[string]any{"detail": "no " + r.Method + " " + path})
	}
}

func (a *filesAPI) files(t *testing.T) *account.OrgFiles {
	t.Helper()
	srv := httptest.NewServer(a)
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	client := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	signIn(t, client, srv)
	return client.OrgFiles("acme")
}

func TestOrgFiles_AreReadARangeAtATimeOfOneVersion(t *testing.T) {
	data := make([]byte, cowork.PieceSize+10)
	for i := range data {
		data[i] = byte(i % 251)
	}
	api := &filesAPI{data: data}
	f := api.files(t)

	content, err := f.PageFile(t.Context(), "p")
	require.NoError(t, err)
	assert.Equal(t, document.CoworkFile{Page: "p", Name: "보고서.bin", Type: "video/mp4", Size: int64(len(data)), Version: 3}, content.File)
	r, err := content.Open(t.Context())
	require.NoError(t, err)
	got, err := io.ReadAll(r)
	require.NoError(t, err)
	assert.Equal(t, data, got)
	assert.Equal(t, []string{
		fmt.Sprintf("3 bytes=0-%d", cowork.PieceSize-1),
		fmt.Sprintf("3 bytes=%d-%d", cowork.PieceSize, len(data)-1),
	}, api.ranges)

	_, err = r.Seek(-4, io.SeekEnd)
	require.NoError(t, err)
	tail, err := io.ReadAll(r)
	require.NoError(t, err)
	assert.Equal(t, data[len(data)-4:], tail)

	api.denied = true
	_, err = content.Open(t.Context())
	assert.True(t, errorx.IsKind(err, errorx.KindPermissionDenied), "%v", err)
}

func TestOrgFiles_TheRoomIsWhatNothingHolds(t *testing.T) {
	room, err := (&filesAPI{}).files(t).FileRoom(t.Context())

	require.NoError(t, err)
	assert.Equal(t, document.CoworkFileRoom{
		Usable: true, FileLimit: 500, Left: 40, Returning: 10,
		ReturnsAt: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC).UnixMilli(),
	}, room)
}

func TestOrgFiles_AnUploadGoesThroughTheSession(t *testing.T) {
	api := &filesAPI{data: []byte("12345")}
	f := api.files(t)

	up, err := f.StartUpload(t.Context(), document.CoworkUploadStart{Name: "a", Size: 5, Page: "p", Version: 3})
	require.NoError(t, err)
	assert.Equal(t, document.CoworkUpload{ID: "u1", Size: 5, PartSize: cowork.PieceSize, Parts: []int{}}, up)
	assert.JSONEq(t, `{"name":"a","size":5,"page":"p","version":3}`, api.draft)
	require.NoError(t, f.PutPart(t.Context(), "u1", 0, strings.NewReader("12345")))
	assert.Equal(t, "12345", string(api.parts["0"]))
	_, err = f.GetUpload(t.Context(), "u1")
	require.NoError(t, err)
	file, err := f.FinishUpload(t.Context(), "", "u1")
	require.NoError(t, err)
	assert.Equal(t, "보고서.bin", file.Name)
	require.NoError(t, f.CancelUpload(t.Context(), "u1"))
}

func TestOrgFiles_ARefusalKeepsItsCodeAndNumbers(t *testing.T) {
	_, err := (&filesAPI{}).files(t).StartUpload(t.Context(), document.CoworkUploadStart{Name: "big", Size: 9})

	code, params, ok := errorx.CodeOf(err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, "cowork.files_full", code)
	assert.Equal(t, map[string]string{"left": "5", "returning": "9"}, params)
}

func TestOrgFiles_APartAskedForLaterSaysWhen(t *testing.T) {
	files := (&filesAPI{}).files(t)
	for part, wait := range map[int]string{1: "2000", 2: "3000"} {
		err := files.PutPart(t.Context(), "u1", part, strings.NewReader("x"))

		code, params, ok := errorx.CodeOf(err)
		require.True(t, ok, "%v", err)
		assert.Equal(t, "cowork.pieces_held", code)
		assert.Equal(t, wait, params["retryAfter"])
	}
}
