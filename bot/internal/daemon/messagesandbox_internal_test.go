package daemon

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

// giveBoth gives ada a message for a sandbox alone, and the same without that as a control.
func giveBoth(t *testing.T, svc Service) {
	t.Helper()
	for id, only := range map[string]bool{"only": true, "any": false} {
		_, err := svc.GiveMessage("ada", id, v1alpha1.NewMessage{
			Content: "hello", Files: []v1alpha1.MessageFile{{Name: "a.txt", Data: []byte("a")}}, SandboxOnly: only,
		})
		require.NoError(t, err)
	}
}

// endsForNoSandbox asks for the task of each message of giveBoth, as the Bot's host does before each run of
// one, and holds that the one for a sandbox alone ended and the other runs.
func endsForNoSandbox(t *testing.T, svc Service) {
	t.Helper()
	_, err := svc.MessageEnvironment("ada", "only")
	require.ErrorIs(t, err, ErrMessageDone)
	_, err = svc.MessageEnvironment("ada", "only")
	require.ErrorIs(t, err, ErrMessageDone, "it is never given again")
	_, err = svc.MessageEnvironment("ada", "any")
	require.NoError(t, err)

	ended, err := svc.Message("ada", "only")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.MessageDone, ended.State)
	assert.Equal(t, v1alpha1.OutcomeFailed, ended.Outcome)
	assert.Equal(t, v1alpha1.ReasonNoSandbox, ended.Reason)
	control, err := svc.Message("ada", "any")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.MessageWaiting, control.State)

	state := svc.(*service).opts.StateDir
	assert.NoFileExists(t, filepath.Join(InboxDir(state), "ada", "only"))
	assert.NoDirExists(t, filepath.Join(AttachmentsDir(state), "ada", "only"))
	assert.FileExists(t, filepath.Join(InboxDir(state), "ada", "any"))
}

func TestFinishNoSandbox_LeavesAnEndAsItIs(t *testing.T) {
	_, _, _, svc := socketAccess(t, v1alpha1.PlacePC, "")
	giveBoth(t, svc)
	_, err := svc.StopMessage("ada", "only")
	require.NoError(t, err)
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(svc.(*service).opts.StateDir), "ada"))

	require.NoError(t, records.FinishNoSandbox("only", svc.(*service).clock()))

	ended, err := svc.Message("ada", "only")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.OutcomeCancelled, ended.Outcome)
	assert.Empty(t, ended.Reason)
}

// The message a client sends over the socket keeps its sandboxOnly (MSG-17).
func TestPutMessage_ABotWithNoSandboxRunsNoMessageGivenForOneAlone_MSG17(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	uids := []int{os.Geteuid()}
	h := NewHandler(kept, func() []int { return uids }, uids, slog.New(slog.NewTextHandler(io.Discard, nil)))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(screenPeer(t), http.MethodPut,
		v1alpha1.Prefix+"/objects/Bot/ada/messages/only", strings.NewReader(`{"content":"hello","sandboxOnly":true}`)))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	_, err := kept.MessageEnvironment("ada", "only")

	require.ErrorIs(t, err, ErrMessageDone)
	ended, err := kept.Message("ada", "only")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.ReasonNoSandbox, ended.Reason)
}
