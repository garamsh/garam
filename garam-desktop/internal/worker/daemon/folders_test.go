package daemon_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	"github.com/garamsh/garam/garam-desktop/internal/worker/daemon"
)

// filed is the reference daemon, which holds a lead and its side Bot fix,
// with the routes of a worker's files, which it has none of.
type filed struct {
	client *place.Client
	// answers are those of the routes, by the route's last part.
	answers map[string]reply
	asked   []string
	// release replaces the spec release the daemon says it serves.
	release string
}

type reply struct {
	status int
	body   string
}

func serveFolders(t *testing.T) (*filed, *daemon.Folders) {
	t.Helper()
	dir, err := os.MkdirTemp("", "folders-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	api := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}}).Handler()
	f := &filed{answers: map[string]reply{}}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, route, of := strings.Cut(r.URL.Path, "/objects/Bot/fix/")
		switch {
		case of && (route == "clones" || route == "take" || strings.HasPrefix(route, "unsaved")):
			body, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			f.asked = append(f.asked, r.Method+" "+route+" "+string(body))
			a := f.answers[route]
			w.WriteHeader(a.status)
			_, _ = w.Write([]byte(a.body))
		case r.URL.Path == v1alpha1.VersionsPath && f.release != "":
			said := httptest.NewRecorder()
			api.ServeHTTP(said, r)
			var versions v1alpha1.Versions
			assert.NoError(t, json.Unmarshal(said.Body.Bytes(), &versions))
			for i := range versions.Versions {
				versions.Versions[i].SpecRelease = f.release
			}
			assert.NoError(t, json.NewEncoder(w).Encode(versions))
		default:
			api.ServeHTTP(w, r)
		}
	})
	server := &http.Server{Handler: handler, ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)

	f.client = place.New(place.ClockSleep)
	lead := v1alpha1.Bot{}
	lead.Name = "lead"
	lead.Spec.Persona = declared.Persona{Role: "Writer"}
	lead.Spec.Agent = declared.Agent{Harness: "opencode", Model: "ollama/x"}
	_, err = f.client.Create(t.Context(), place.OfBot(lead))
	require.NoError(t, err)
	require.NoError(t, f.client.DeclareWorker(t.Context(), "fix", "lead", "guide", ""))
	return f, daemon.NewFolders(f.client)
}

func (f *filed) holds(t *testing.T) bool {
	t.Helper()
	_, err := f.client.Describe(context.Background(), "fix")
	if err != nil {
		require.ErrorIs(t, err, place.ErrNotFound)
	}
	return err == nil
}

var fix = worker.Worker{SideBot: "fix", Bot: "lead"}

func TestFolders_ClonesAndTakes(t *testing.T) {
	d, folders := serveFolders(t)
	d.answers["clones"] = reply{http.StatusOK, `{"base":"b1"}`}
	d.answers["take"] = reply{http.StatusOK, `{"base":"b1","commit":"c1"}`}

	base, err := folders.Clone(t.Context(), fix, worker.Clone{Folder: "repo", Name: "copy", Branch: "main", Base: "no"})
	require.NoError(t, err)
	assert.Equal(t, "b1", base)
	taken, err := folders.Take(t.Context(), fix, worker.Pick{Clone: "copy", As: "w-1"})
	require.NoError(t, err)
	assert.Equal(t, worker.Taking{Base: "b1", Commit: "c1"}, taken)
	_, err = folders.Take(t.Context(), fix, worker.Pick{Clone: "copy", Files: []string{"a"}, As: "w-2"})
	require.NoError(t, err)

	assert.Equal(t, []string{
		`POST clones {"folder":"repo","branch":"main","name":"copy"}`,
		`POST take {"clone":"copy","branch":"worker/fix","as":"w-1"}`,
		`POST take {"clone":"copy","files":["a"],"as":"w-2"}`,
	}, d.asked)
}

// Whatever the daemon says against removing the folder reaches the caller.
func TestFolders_UnsavedCarriesEveryPartOfTheAnswer(t *testing.T) {
	d, folders := serveFolders(t)
	d.answers["unsaved"] = reply{http.StatusOK, `{"proved":true,"repositories":[{"path":"copy",
		"reasons":["a reason not yet known"],"unreadable":true}],"files":["notes"],"more":true,
		"unreadable":true,"bytes":7,"checked":"seen"}`}

	got, err := folders.Unsaved(t.Context(), fix)

	require.NoError(t, err)
	assert.Equal(t, worker.Unsaved{
		Proved: true, Files: []string{"notes"}, More: true, Unreadable: true, Bytes: 7, Checked: "seen",
		Clones: []worker.UnsavedClone{{Path: "copy", Reasons: []string{"a reason not yet known"}, Unreadable: true}},
	}, got)
}

// No answer but the daemon's own proves anything, and none says that
// nothing is left: the folder and its Bot stay.
func TestFolders_KeepsWhereTheDaemonDoesNotAnswerAsAsked(t *testing.T) {
	refused := func(status int, code string) reply { return reply{status, `{"error":"` + code + `"}`} }
	for name, answer := range map[string]reply{
		"no home":        refused(http.StatusNotFound, v1alpha1.ErrNoHome),
		"no object":      refused(http.StatusNotFound, v1alpha1.ErrNotFound),
		"no worker":      refused(http.StatusBadRequest, v1alpha1.ErrInvalidRequest),
		"busy":           refused(http.StatusConflict, v1alpha1.ErrBotBusy),
		"changed":        refused(http.StatusConflict, v1alpha1.ErrFolderChanged),
		"an unknown one": refused(http.StatusInternalServerError, "something_new"),
		"half read":      {http.StatusOK, `{"proved":true,"bytes":"many"}`},
	} {
		t.Run(name, func(t *testing.T) {
			d, folders := serveFolders(t)
			d.answers["unsaved"], d.answers["unsaved/remove"] = answer, answer

			got, err := folders.Unsaved(t.Context(), fix)

			require.Error(t, err)
			assert.NotErrorIs(t, err, worker.ErrGone)
			// Only the daemon's answer of no folder reads as one.
			assert.Equal(t, name == "no home", errors.Is(err, worker.ErrNoFolder))
			assert.Zero(t, got)
			if answer.status != http.StatusOK {
				require.Error(t, folders.RemoveChecked(t.Context(), "fix", "seen"))
				assert.True(t, d.holds(t), "the side Bot was deleted")
			}
		})
	}
}

func TestFolders_ADaemonTooOldIsNotAsked(t *testing.T) {
	d, folders := serveFolders(t)
	d.release = "0.68.0"
	d.answers["unsaved"] = reply{http.StatusOK, `{"proved":true,"checked":"seen"}`}
	d.answers["unsaved/remove"] = reply{status: http.StatusNoContent}

	_, err := folders.Unsaved(t.Context(), fix)
	require.ErrorIs(t, err, place.ErrUnsupported)
	require.ErrorIs(t, folders.RemoveChecked(t.Context(), "fix", "seen"), place.ErrUnsupported)

	assert.Empty(t, d.asked)
	assert.True(t, d.holds(t))
}

func TestFolders_ADaemonThatIsOffOrSlowKeeps(t *testing.T) {
	d, folders := serveFolders(t)
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	_, err := folders.Unsaved(ctx, fix)
	require.Error(t, err)
	assert.NotErrorIs(t, err, worker.ErrGone)
	require.Error(t, folders.RemoveChecked(ctx, "fix", "seen"))
	assert.True(t, d.holds(t))

	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))
	_, err = folders.Unsaved(t.Context(), fix)
	require.ErrorIs(t, err, place.ErrUnreachable)
	assert.NotErrorIs(t, err, worker.ErrGone)
	assert.Error(t, folders.RemoveChecked(t.Context(), "fix", "seen"))
}

func TestFolders_RemovesTheSideBotWithWhatWasChecked(t *testing.T) {
	d, folders := serveFolders(t)
	d.answers["unsaved/remove"] = reply{status: http.StatusNoContent}

	require.NoError(t, folders.RemoveChecked(t.Context(), "fix", "seen"))

	assert.Equal(t, []string{`POST unsaved/remove {"checked":"seen"}`}, d.asked)
	assert.False(t, d.holds(t))
	require.NoError(t, folders.Remove(t.Context(), "fix"), "one that is gone")
}

func TestFolders_RemovesNoBotOfTheOwners(t *testing.T) {
	_, folders := serveFolders(t)

	require.ErrorIs(t, folders.Remove(t.Context(), "lead"), place.ErrOwnerConflict)
}

func TestFolders_AnAnswerThatSaysNothingProvesNothing(t *testing.T) {
	d, folders := serveFolders(t)
	d.answers["unsaved"] = reply{http.StatusOK, `{}`}

	got, err := folders.Unsaved(t.Context(), fix)

	require.NoError(t, err)
	assert.Equal(t, worker.Unsaved{}, got)
}
