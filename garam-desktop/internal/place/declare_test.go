package place_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func settings(role string) place.Settings {
	return place.Settings{
		Definition: place.Definition{Role: role, Instructions: "Be brief.", Harness: "claude-code"},
		Environment: place.Environment{
			Internet: []string{"github.com"},
			Files:    declared.LifetimeBot,
			Size:     place.StandardClass,
		},
	}
}

// overSocket calls the daemon by its socket, without the client.
func overSocket() *http.Client {
	socket := v1alpha1.SocketPath()
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
}

// rawBot reads the Bot as the daemon holds it, to see fields a form
// does not edit.
func rawBot(t *testing.T, name string) v1alpha1.Bot {
	t.Helper()
	response, err := overSocket().Get("http://daemon" + v1alpha1.Prefix + "/objects/Bot/" + name)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	var entry v1alpha1.Entry
	require.NoError(t, json.Unmarshal(body, &entry))
	var bot v1alpha1.Bot
	require.NoError(t, json.Unmarshal(entry.Object, &bot))
	return bot
}

func TestCreateBot_WritesTheFormAndTheStandardClassTheBotNames(t *testing.T) {
	serve(t)
	client := place.New(nil)
	classes, err := client.WorkspaceClasses(t.Context())
	require.NoError(t, err)
	require.Empty(t, classes)

	held, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.OwnerCluster, held.Owner)
	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	want := settings("Game Lead")
	want.Environment.Image, want.Environment.Runtime = place.StandardImage, place.RuntimeHostSandbox
	want.Environment.Kind = place.KindHostSandbox
	assert.Equal(t, want, described.Settings)
	classes, err = client.WorkspaceClasses(t.Context())
	require.NoError(t, err)
	require.Len(t, classes, 1)
	assert.Equal(t, place.StandardClass, classes[0].Name)
	assert.Equal(t, v1alpha1.OriginAPI, classes[0].Origin)
	assert.Equal(t, "host-sandbox", classes[0].Spec.Provider, "the PC's default is the host sandbox")
}

func TestCreateBot_DeclaresTheHubsToolsEntry(t *testing.T) {
	serve(t)
	client := place.New(nil)

	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))

	require.NoError(t, err)
	assert.Equal(t, []declared.ToolPermission{{Name: place.HubEntry}}, rawBot(t, "mira").Spec.Permissions.Tools)
}

func TestCreateBot_LeavesAClassThePlaceAlreadyHolds(t *testing.T) {
	daemon := serve(t)
	client := place.New(nil)
	require.NoError(t, daemon.AddFile([]byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"WorkspaceClass",`+
		`"metadata":{"name":"standard"},"spec":{"provider":"container","resources":`+
		`{"cpu":"1","memory":"1Gi","disk":"1Gi"}}}`)))

	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))

	require.NoError(t, err)
	classes, err := client.WorkspaceClasses(t.Context())
	require.NoError(t, err)
	require.Len(t, classes, 1)
	assert.Equal(t, v1alpha1.OriginFile, classes[0].Origin)
	assert.Equal(t, "1", classes[0].Spec.Resources.CPU.String())
}

func TestCreateBot_RefusesANameAnyBotHolds(t *testing.T) {
	daemon := serve(t)
	client := place.New(nil)
	addBot(t, daemon, "kai", "Engineer")
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	_, fromFile := client.CreateBot(t.Context(), "kai", settings("Designer"))
	_, fromApp := client.CreateBot(t.Context(), "mira", settings("Designer"))

	require.ErrorIs(t, fromFile, place.ErrExists)
	require.ErrorIs(t, fromApp, place.ErrExists)
	bots, err := client.Bots(t.Context())
	require.NoError(t, err)
	require.Len(t, bots, 2)
	assert.Equal(t, "Engineer", bots[0].Role)
	assert.Equal(t, "Game Lead", bots[1].Role)
}

func TestCreateBot_RefusesAnUnknownSizeAndWritesNothing(t *testing.T) {
	serve(t)
	client := place.New(nil)
	form := settings("Game Lead")
	form.Environment.Size = "huge"

	_, err := client.CreateBot(t.Context(), "mira", form)

	require.ErrorIs(t, err, place.ErrNoClass)
	bots, listErr := client.Bots(t.Context())
	require.NoError(t, listErr)
	assert.Empty(t, bots)
}

func TestUpdateBot_ReplacesTheFormAndKeepsWhatItDoesNotEdit(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	bot := rawBot(t, "mira")
	bot.Spec.Permissions.Tools = []declared.ToolPermission{{Name: "garam"}}
	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	_, err = client.Replace(t.Context(), place.OfBot(bot), described.Revision)
	require.NoError(t, err)
	next := settings("Engineer")
	next.Environment.Internet = nil
	next.Environment.Files = declared.LifetimeSession

	require.NoError(t, client.UpdateBot(t.Context(), "mira", next))

	got := rawBot(t, "mira")
	assert.Equal(t, "Engineer", got.Spec.Persona.Role)
	assert.Empty(t, got.Spec.Permissions.Egress)
	assert.Equal(t, declared.LifetimeSession, got.Spec.Workspaces[0].Template.Lifetime)
	assert.Equal(t, []declared.ToolPermission{{Name: "garam"}, {Name: place.HubEntry}}, got.Spec.Permissions.Tools,
		"the entries are kept, and the hub's added")
	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, after.Stopped)
	assert.False(t, after.Stopping)
}

func TestUpdateBot_ReplacesTheBotOnlyOnceTheTaskHasEnded(t *testing.T) {
	daemon := serve(t)
	var waits int
	var roleWhileWaiting []string
	client := place.New(func(_ context.Context, _ time.Duration) error {
		waits++
		roleWhileWaiting = append(roleWhileWaiting, rawBot(t, "mira").Spec.Persona.Role)
		if waits == 2 {
			return daemon.EndTask("mira", v1alpha1.OutcomeDone, nil, 0)
		}
		return nil
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))

	require.NoError(t, client.UpdateBot(t.Context(), "mira", settings("Engineer")))

	assert.Equal(t, 2, waits, "it replaced when the task ended, not at the first look")
	assert.Equal(t, []string{"Game Lead", "Game Lead"}, roleWhileWaiting, "the Bot was not replaced while its task ran")
	assert.Equal(t, "Engineer", rawBot(t, "mira").Spec.Persona.Role)
}

func TestUpdateBot_ChangesNothingWhereTheAppQuitsWhileTheTaskRuns(t *testing.T) {
	daemon := serve(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client := place.New(func(_ context.Context, _ time.Duration) error {
		cancel()
		return ctx.Err()
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))

	err = client.UpdateBot(ctx, "mira", settings("Engineer"))

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, "Game Lead", rawBot(t, "mira").Spec.Persona.Role)
	after, err := place.New(nil).Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, after.Stopped, "the Bot goes on")
	assert.False(t, after.Stopping, "the stop was cancelled, so the Bot does not stop when its task ends")
}

func TestUpdateBot_ChangesNothingOfABotStartedWhileItWaited(t *testing.T) {
	daemon := serve(t)
	var client *place.Client
	client = place.New(func(ctx context.Context, _ time.Duration) error {
		_, err := client.Start(ctx, "mira")
		return err
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))

	err = client.UpdateBot(t.Context(), "mira", settings("Engineer"))

	require.ErrorIs(t, err, place.ErrStartedMeanwhile)
	assert.Equal(t, "Game Lead", rawBot(t, "mira").Spec.Persona.Role)
}

func TestUpdateBot_ChangesOfOneBotRunOneAfterAnother(t *testing.T) {
	daemon := serve(t)
	waiting, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	client := place.New(func(_ context.Context, _ time.Duration) error {
		once.Do(func() {
			close(waiting)
			<-release
			_ = daemon.EndTask("mira", v1alpha1.OutcomeDone, nil, 0)
		})
		return nil
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))
	errs := make(chan error, 2)
	go func() { errs <- client.UpdateBot(t.Context(), "mira", settings("First")) }()
	<-waiting
	go func() { errs <- client.UpdateBot(t.Context(), "mira", settings("Second")) }()
	time.Sleep(50 * time.Millisecond)
	close(release)

	require.NoError(t, <-errs)
	require.NoError(t, <-errs, "the second change is not a start that cancelled the first")

	assert.Equal(t, "Second", rawBot(t, "mira").Spec.Persona.Role)
	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, after.Stopped)
	assert.False(t, after.Stopping)
}

func TestUpdateBot_DuringADeleteIsRefusedAndTheDeleteGoesOn(t *testing.T) {
	daemon := serveOwned(t)
	waiting, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	client := place.New(func(_ context.Context, _ time.Duration) error {
		once.Do(func() {
			close(waiting)
			<-release
			_ = daemon.EndTask("mira", v1alpha1.OutcomeDone, nil, 0)
		})
		return nil
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	withoutHub(t, client, "mira")
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))
	deleted := make(chan place.Deletion, 1)
	deleteErr := make(chan error, 1)
	go func() {
		outcome, err := client.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{}, nil)
		deleted <- outcome
		deleteErr <- err
	}()
	<-waiting

	err = client.UpdateBot(t.Context(), "mira", settings("Engineer"))
	require.ErrorIs(t, err, place.ErrBotBusy)
	err = client.DeclareHub(t.Context(), "mira")
	require.ErrorIs(t, err, place.ErrBotBusy)
	close(release)

	require.NoError(t, <-deleteErr)
	assert.Equal(t, place.Deleted, <-deleted)
	_, err = client.Describe(t.Context(), "mira")
	require.ErrorIs(t, err, place.ErrNotFound)
}

func TestUpdateBot_OfABotStoppingForAnotherStopIsRefusedAndNotStarted(t *testing.T) {
	daemon := serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))
	_, err = client.Stop(t.Context(), "mira", place.StopAfterCurrent)
	require.NoError(t, err)

	err = client.UpdateBot(t.Context(), "mira", settings("Engineer"))

	require.ErrorIs(t, err, place.ErrBotBusy)
	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, after.Stopping, "the pause stays")
	assert.Equal(t, "Game Lead", rawBot(t, "mira").Spec.Persona.Role)
}

func TestDeclareHub_ReplacesTheBotOnlyOnceTheTaskHasEnded(t *testing.T) {
	daemon := serve(t)
	var waits int
	var hubWhileWaiting []int
	client := place.New(func(_ context.Context, _ time.Duration) error {
		waits++
		hubWhileWaiting = append(hubWhileWaiting, len(rawBot(t, "mira").Spec.Permissions.Tools))
		if waits == 2 {
			return daemon.EndTask("mira", v1alpha1.OutcomeDone, nil, 0)
		}
		return nil
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	withoutHub(t, client, "mira")
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))

	require.NoError(t, client.DeclareHub(t.Context(), "mira"))

	assert.Equal(t, []int{0, 0}, hubWhileWaiting)
	assert.Equal(t, []declared.ToolPermission{{Name: place.HubEntry}}, rawBot(t, "mira").Spec.Permissions.Tools)
}

func TestUpdateBot_KeepsABotThatWasStoppedStopped(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	_, err = client.Stop(t.Context(), "mira", place.StopNow)
	require.NoError(t, err)

	require.NoError(t, client.UpdateBot(t.Context(), "mira", settings("Engineer")))

	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, "Engineer", after.Settings.Definition.Role)
	assert.True(t, after.Stopped)
}

func TestUpdateBot_RefusesABotReadFromAFileBeforeStoppingIt(t *testing.T) {
	daemon := serve(t)
	client := place.New(nil)
	addBot(t, daemon, "kai", "Engineer")
	before, err := client.Describe(t.Context(), "kai")
	require.NoError(t, err)

	err = client.UpdateBot(t.Context(), "kai", settings("Designer"))

	require.ErrorIs(t, err, place.ErrReadOnly)
	after, err := client.Describe(t.Context(), "kai")
	require.NoError(t, err)
	assert.Equal(t, before.Revision, after.Revision, "a stop and a start would have moved the revision")
	assert.Equal(t, "Engineer", after.Settings.Definition.Role)
}

func TestUpdateBot_OfABotThePlaceDoesNotHoldIsNotFound(t *testing.T) {
	serve(t)

	err := place.New(nil).UpdateBot(t.Context(), "ghost", settings("Engineer"))

	require.ErrorIs(t, err, place.ErrNotFound)
}

// withoutHub writes the Bot name again declaring no tools entry, as the
// app wrote a Bot before it declared the hub's.
func withoutHub(t *testing.T, client *place.Client, name string) {
	t.Helper()
	bot := rawBot(t, name)
	bot.Spec.Permissions.Tools = nil
	described, err := client.Describe(t.Context(), name)
	require.NoError(t, err)
	_, err = client.Replace(t.Context(), place.OfBot(bot), described.Revision)
	require.NoError(t, err)
}

func TestDeclareHub_LeavesABotThatDeclaresIt(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	before, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)

	require.NoError(t, client.DeclareHub(t.Context(), "mira"))

	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, before.Revision, after.Revision, "a stop and a start would have moved the revision")
}

func TestDeclareHub_RefusesABotReadFromAFile(t *testing.T) {
	daemon := serve(t)
	client := place.New(nil)
	addBot(t, daemon, "kai", "Engineer")

	err := client.DeclareHub(t.Context(), "kai")

	require.ErrorIs(t, err, place.ErrReadOnly)
	assert.Empty(t, rawBot(t, "kai").Spec.Permissions.Tools)
}

func TestDeleteAfterTask_DeletesAnIdleBotAtOnce(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	outcome, err := client.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{}, nil)

	require.NoError(t, err)
	assert.Equal(t, place.Deleted, outcome)
	_, err = client.Describe(t.Context(), "mira")
	require.ErrorIs(t, err, place.ErrNotFound)
}

func TestDeleteAfterTask_WaitsForTheTaskToEndAndNotLonger(t *testing.T) {
	daemon := serveOwned(t)
	var waits int
	client := place.New(func(_ context.Context, _ time.Duration) error {
		waits++
		if waits == 2 {
			return daemon.EndTask("mira", v1alpha1.OutcomeDone, nil, 0)
		}
		return nil
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))

	outcome, err := client.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{}, nil)

	require.NoError(t, err)
	assert.Equal(t, place.Deleted, outcome)
	assert.Equal(t, 2, waits, "it deleted when the task ended, not at the first look")
	_, err = client.Describe(t.Context(), "mira")
	require.ErrorIs(t, err, place.ErrNotFound)
}

func TestDeleteAfterTask_IsUndoneByAStart(t *testing.T) {
	daemon := serveOwned(t)
	var client *place.Client
	client = place.New(func(ctx context.Context, _ time.Duration) error {
		_, err := client.Start(ctx, "mira")
		return err
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))

	outcome, err := client.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{}, nil)

	require.NoError(t, err)
	assert.Equal(t, place.Undone, outcome)
	kept, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, kept.Stopped)
	assert.False(t, kept.Stopping)
}

func TestDeleteAfterTask_LeavesTheBotPausedWhereTheAppQuitsFirst(t *testing.T) {
	daemon := serveOwned(t)
	client := place.New(func(context.Context, time.Duration) error { return context.Canceled })
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))

	_, err = client.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{}, nil)

	require.ErrorIs(t, err, context.Canceled)
	kept, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, kept.Stopping)
}

func TestDeleteAfterTask_RefusesABotReadFromAFile(t *testing.T) {
	daemon := serveOwned(t)
	addBot(t, daemon, "kai", "Engineer")
	before, err := place.New(nil).Describe(t.Context(), "kai")
	require.NoError(t, err)

	_, err = place.New(nil).DeleteAfterTask(t.Context(), "kai", place.FolderRemoval{}, nil)

	require.ErrorIs(t, err, place.ErrReadOnly)
	after, err := place.New(nil).Describe(t.Context(), "kai")
	require.NoError(t, err)
	assert.Equal(t, before.Revision, after.Revision)
}

func TestCancelChange_DropsTheChangeWaitingForTheTaskAndLeavesTheTaskRunning(t *testing.T) {
	daemon := serve(t)
	waiting := make(chan struct{})
	var once sync.Once
	client := place.New(func(ctx context.Context, _ time.Duration) error {
		once.Do(func() { close(waiting) })
		<-ctx.Done()
		return ctx.Err()
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))
	assert.False(t, client.ChangePending("mira"), "nothing waits before a change is asked")
	errs := make(chan error, 1)
	go func() { errs <- client.UpdateBot(t.Context(), "mira", settings("Engineer")) }()
	<-waiting
	assert.True(t, client.ChangePending("mira"))

	require.NoError(t, client.CancelChange(t.Context(), "mira"))

	require.ErrorIs(t, <-errs, place.ErrChangeCancelled)
	assert.False(t, client.ChangePending("mira"))
	assert.Equal(t, "Game Lead", rawBot(t, "mira").Spec.Persona.Role)
	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, after.Stopped)
	assert.False(t, after.Stopping, "the Bot does not stop when its task ends")
}

func TestCancelChange_OfABotWithNoChangeWaitingIsRefused(t *testing.T) {
	daemon := serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))
	_, err = client.Stop(t.Context(), "mira", place.StopAfterCurrent)
	require.NoError(t, err)

	err = client.CancelChange(t.Context(), "mira")

	require.ErrorIs(t, err, place.ErrNoChange)
	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, after.Stopping, "a pause of someone else's is not a change and stays")
}

func TestUpdateBot_OfABotThatIsPausingIsRefusedAndChangesNothing(t *testing.T) {
	daemon := serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))
	_, err = client.Stop(t.Context(), "mira", place.StopAfterCurrent)
	require.NoError(t, err)

	err = client.UpdateBot(t.Context(), "mira", settings("Engineer"))

	require.ErrorIs(t, err, place.ErrBotBusy)
	assert.Equal(t, "Game Lead", rawBot(t, "mira").Spec.Persona.Role)
}

func TestSetModel_LeavesABotAlreadyOnTheModelAloneWhileItsTaskRuns(t *testing.T) {
	daemon := serve(t)
	var waits int
	client := place.New(func(_ context.Context, _ time.Duration) error {
		waits++
		return daemon.EndTask("mira", v1alpha1.OutcomeDone, nil, 0)
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))
	before, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)

	require.NoError(t, client.SetModel(t.Context(), "mira", ""))

	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Zero(t, waits, "the Bot's task was not waited for")
	assert.Equal(t, before.Revision, after.Revision, "the Bot was not replaced")
	assert.False(t, after.Stopping)
	assert.False(t, after.Stopped)
}

func TestSetModel_ReplacesABotOnAnotherModelAfterItsTask(t *testing.T) {
	daemon := serve(t)
	client := place.New(func(_ context.Context, _ time.Duration) error {
		return daemon.EndTask("mira", v1alpha1.OutcomeDone, nil, 0)
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))

	require.NoError(t, client.SetModel(t.Context(), "mira", "claude-opus-5-5"))
	require.NoError(t, client.SetModel(t.Context(), "mira", "claude-opus-5-5"))

	assert.Equal(t, "claude-opus-5-5", rawBot(t, "mira").Spec.Agent.Model)
}

func TestSetModel_TwoAtOnceToTheSameModelBothSucceedAndLeaveTheBotRunning(t *testing.T) {
	daemon := serve(t)
	client := place.New(func(_ context.Context, _ time.Duration) error {
		return daemon.EndTask("mira", v1alpha1.OutcomeDone, nil, 0)
	})
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, daemon.StartTask("mira", "Write the plan"))

	errs := make(chan error, 2)
	for range 2 {
		go func() { errs <- client.SetModel(t.Context(), "mira", "claude-opus-5-5") }()
	}
	require.NoError(t, <-errs)
	require.NoError(t, <-errs)

	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, after.Stopped)
	assert.False(t, after.Stopping)
	assert.Equal(t, "claude-opus-5-5", rawBot(t, "mira").Spec.Agent.Model)
}

func TestCreateBot_DeclaresTheWorkerModelAndReadsItBack(t *testing.T) {
	serve(t)
	client := place.New(nil)
	in := settings("Game Lead")
	in.Definition.Model = "claude-opus-5-5"
	in.Definition.WorkerModel = "claude-haiku-5-5"

	_, err := client.CreateBot(t.Context(), "mira", in)
	require.NoError(t, err)

	assert.Equal(t, "claude-haiku-5-5", rawBot(t, "mira").Spec.Agent.WorkerModel)
	held, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, "claude-haiku-5-5", held.Settings.Definition.WorkerModel)
	assert.Equal(t, "claude-opus-5-5", held.Settings.Definition.Model)
}

func TestSetHarness_ClearsTheWorkerModelWithTheModel(t *testing.T) {
	serve(t)
	client := place.New(func(context.Context, time.Duration) error { return nil })
	in := settings("Game Lead")
	in.Definition.WorkerModel = "claude-haiku-5-5"
	_, err := client.CreateBot(t.Context(), "mira", in)
	require.NoError(t, err)

	require.NoError(t, client.SetHarness(t.Context(), "mira", "codex", nil))

	assert.Empty(t, rawBot(t, "mira").Spec.Agent.WorkerModel, "a model is one harness's name")
}

func TestDefinitionApart_ReadsAnEarlierBotsInstructionsAsItsSoulAndTheNote(t *testing.T) {
	const note = "Keep your memory."
	for name, c := range map[string]struct{ given, want place.Definition }{
		"the SOUL followed by the note": {
			given: place.Definition{Instructions: "You lead.\n\n" + note},
			want:  place.Definition{Soul: "You lead.", Instructions: note},
		},
		"the note alone": {
			given: place.Definition{Instructions: note},
			want:  place.Definition{Instructions: note},
		},
		"a Bot with a SOUL of its own": {
			given: place.Definition{Soul: "You lead.", Instructions: "Mine.\n\n" + note},
			want:  place.Definition{Soul: "You lead.", Instructions: "Mine.\n\n" + note},
		},
		"instructions the app did not write": {
			given: place.Definition{Instructions: "Keep the release notes short."},
			want:  place.Definition{Instructions: "Keep the release notes short."},
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, c.given.Apart(note))
		})
	}
}

func TestFollowAccountInUse_EmptiesTheBotsOwnListAlone(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	bot := rawBot(t, "mira")
	bot.Spec.Agent.Accounts = []string{"second"}
	raw, err := json.Marshal(bot)
	require.NoError(t, err)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPut, "http://daemon"+v1alpha1.Prefix+"/objects/Bot/mira", bytes.NewReader(raw))
	require.NoError(t, err)
	response, err := overSocket().Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, http.StatusOK, response.StatusCode)
	kept, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	require.Equal(t, []string{"second"}, kept.Accounts)

	require.NoError(t, client.FollowAccountInUse(t.Context(), "mira"))

	follows, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Empty(t, follows.Accounts)
	assert.Equal(t, kept.Settings, follows.Settings)
	assert.False(t, follows.Stopped)
}
