package place_test

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// filing is the reference daemon with the routes of a worker's files,
// which it has none of: each is answered with status and answer.
type filing struct {
	asked  []string
	status int
	answer string
}

func serveFiling(t *testing.T) *filing {
	t.Helper()
	dir, err := os.MkdirTemp("", "place-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	f := &filing{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/objects/Bot/fix/") {
			daemon.Handler().ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		f.asked = append(f.asked, r.Method+" "+r.URL.Path+" "+string(body))
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte(f.answer))
	})
	server := &http.Server{Handler: handler, ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	return f
}

func TestWorkFiles_AreAskedOfTheWorker(t *testing.T) {
	daemon := serveFiling(t)
	client := place.New(nil)
	const at = " /daemon/v1alpha1/objects/Bot/fix/"

	daemon.status, daemon.answer = http.StatusOK, `{"base":"b1","commit":"c1"}`
	base, err := client.Clone(t.Context(), "fix", place.CloneOrder{Folder: "repo", Branch: "main", Name: "repo"})
	require.NoError(t, err)
	assert.Equal(t, "b1", base)
	taken, err := client.Take(t.Context(), "fix", place.TakeOrder{Clone: "repo", Branch: "fix", As: "fix"})
	require.NoError(t, err)
	assert.Equal(t, place.Taken{Base: "b1", Commit: "c1"}, taken)
	daemon.answer = `{"proved":true,"bytes":7,"checked":"seen"}`
	files, err := client.Unsaved(t.Context(), "fix")
	require.NoError(t, err)
	assert.Equal(t, place.WorkerFiles{Proved: true, Bytes: 7, Checked: "seen"}, files)
	daemon.status, daemon.answer = http.StatusNoContent, ""
	require.NoError(t, client.RemoveUnsaved(t.Context(), "fix", "seen"))

	assert.Equal(t, []string{
		"POST" + at + `clones {"folder":"repo","branch":"main","name":"repo"}`,
		"POST" + at + `take {"clone":"repo","branch":"fix","as":"fix"}`,
		"GET" + at + "unsaved ",
		"POST" + at + `unsaved/remove {"checked":"seen"}`,
	}, daemon.asked)
}

// An answer that is not whole proves nothing and removes nothing.
func TestWorkFiles_AnythingElseIsAnError(t *testing.T) {
	for name, answer := range map[string]struct {
		status int
		body   string
	}{
		"refused":   {http.StatusConflict, `{"error":"` + v1alpha1.ErrFolderChanged + `"}`},
		"half read": {http.StatusOK, `{"proved":true,"bytes":"many"}`},
	} {
		t.Run(name, func(t *testing.T) {
			daemon := serveFiling(t)
			daemon.status, daemon.answer = answer.status, answer.body
			client := place.New(nil)

			files, err := client.Unsaved(t.Context(), "fix")

			require.Error(t, err)
			assert.Equal(t, answer.status == http.StatusConflict, errors.Is(err, place.ErrFolderChanged))
			assert.Zero(t, files)
			assert.Error(t, client.RemoveUnsaved(t.Context(), "fix", "seen"))
		})
	}
}
