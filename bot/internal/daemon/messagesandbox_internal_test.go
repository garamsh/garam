package daemon

import (
	"path/filepath"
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

func TestMessageEnvironment_AMessageForASandboxAloneRunsInOneAndEndsWithout_MSG17(t *testing.T) {
	_, _, _, svc := socketAccess(t, v1alpha1.PlacePC, "")
	giveBoth(t, svc)
	_, err := svc.MessageEnvironment("ada", "only")
	require.NoError(t, err, "its workspace has a sandbox")

	// The workspace lost its sandbox before the task ran again, as where another account takes it on.
	svc.(*service).opts.UnsandboxedProvider = "container"

	endsForNoSandbox(t, svc)
}

func TestMessageEnvironment_ADaemonStartedAnewInDeveloperModeGoesOnWithNoMessageForASandboxAlone_MSG17(t *testing.T) {
	for name, began := range map[string]bool{"one whose task began": true, "one that waited": false} {
		t.Run(name, func(t *testing.T) {
			_, _, _, svc := socketAccess(t, v1alpha1.PlacePC, "")
			giveBoth(t, svc)
			if began {
				_, err := svc.MessageEnvironment("ada", "only")
				require.NoError(t, err)
			}
			opts := svc.(*service).opts
			opts.UnsandboxedProvider = "container"

			again, err := NewService(opts)

			require.NoError(t, err)
			endsForNoSandbox(t, again)
		})
	}
}

func TestMessageEnvironment_AWorkspaceWithNoSandboxThatItsBotIsYetToLeaveRunsNoMessageForOneAlone_MSG17(t *testing.T) {
	_, _, _, svc := socketAccess(t, v1alpha1.PlacePC, "")
	kept := svc.(*service)
	kept.opts.UnsandboxedProvider = "container"
	kept.opts.WorkspaceProviders["other"] = kept.opts.WorkspaceProviders["container"]
	require.NoError(t, svc.PutWorkspace(v1alpha1.Workspace{
		Name: "gws-1", Provider: "container", Phase: "Running", For: v1alpha1.Ref{Kind: v1alpha1.KindBot, Name: "ada"},
	}))
	_, _, err := svc.PutObject(v1alpha1.KindWorkspaceClass, "standard", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"WorkspaceClass",`+
		`"metadata":{"name":"standard"},"spec":{"provider":"other","resources":{"cpu":"1","memory":"1Gi","disk":"1Gi"}}}`), Precondition{})
	require.NoError(t, err)
	kept.mu.Lock()
	decl, _ := kept.botLocked("ada")
	require.False(t, kept.declaredUnsandboxedLocked(decl), "it is declared at a provider with a sandbox")
	kept.mu.Unlock()
	giveBoth(t, svc)

	endsForNoSandbox(t, svc)

	// Once it has left it, the next one runs.
	svc.RemoveWorkspace("gws-1")
	_, err = svc.GiveMessage("ada", "next", v1alpha1.NewMessage{Content: "hello", SandboxOnly: true})
	require.NoError(t, err)
	_, err = svc.MessageEnvironment("ada", "next")
	assert.NoError(t, err)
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
