package daemon

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// turnProvider is a workspace provider that keeps turns.
type turnProvider struct {
	workspace.Provider
	begun   []string
	refused []bool
	fails   error
	reached bool
}

func (p *turnProvider) BeginTurn(_ context.Context, uid, task string, refuse bool) error {
	p.begun, p.refused = append(p.begun, uid+" "+task), append(p.refused, refuse)
	return p.fails
}

func (p *turnProvider) ReachedGitHub(string, string) (bool, error) { return p.reached, p.fails }

// turnsOf are the turns of svc's Bots where keeper holds the provider ada's workspace is of.
func turnsOf(t *testing.T, svc Service, keeper workspace.Provider) Turns {
	t.Helper()
	name, _, err := HomeName(svc, "ada", false)
	require.NoError(t, err)

	return NewTurns([]WorkspaceProvider{{Name: name, Provider: keeper}})
}

func giveKeptFromGitHub(t *testing.T, svc Service) {
	t.Helper()
	_, err := svc.GiveMessage("ada", "kept", v1alpha1.NewMessage{Content: "hello", GitHubRefused: true})
	require.NoError(t, err)
}

func TestTurns_ATaskToBeKeptFromGitHubBeginsWhereItsWorkspaceKeepsIt_MSG20(t *testing.T) {
	_, _, _, svc := socketAccess(t, v1alpha1.PlacePC, "")
	giveKeptFromGitHub(t, svc)
	keeper := &turnProvider{}
	uid, err := svc.BotIdentity("ada")
	require.NoError(t, err)

	require.NoError(t, turnsOf(t, svc, keeper).Begin(t.Context(), svc, "ada", "kept"))

	assert.Equal(t, []string{uid + " kept"}, keeper.begun)
	assert.Equal(t, []bool{true}, keeper.refused)
}

func TestTurns_ATaskToBeKeptFromGitHubEndsWhereItsWorkspaceCannotKeepIt_MSG20(t *testing.T) {
	_, _, _, svc := socketAccess(t, v1alpha1.PlacePC, "")
	giveKeptFromGitHub(t, svc)
	turns := turnsOf(t, svc, struct{ workspace.Provider }{})

	require.ErrorIs(t, turns.Begin(t.Context(), svc, "ada", "kept"), ErrMessageDone)

	ended, err := svc.Message("ada", "kept")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.MessageDone, ended.State)
	assert.Equal(t, v1alpha1.OutcomeFailed, ended.Outcome)
	assert.Equal(t, v1alpha1.ReasonGitHubNotHeld, ended.Reason)
}

// A Bot whose workspace has no sandbox reaches GitHub past any proxy.
func TestTurns_ATaskToBeKeptFromGitHubEndsInAWorkspaceWithNoSandbox_MSG20(t *testing.T) {
	_, _, _, svc := turnedOff(t)
	giveKeptFromGitHub(t, svc)
	keeper := &turnProvider{}

	require.ErrorIs(t, turnsOf(t, svc, keeper).Begin(t.Context(), svc, "ada", "kept"), ErrMessageDone)

	assert.Empty(t, keeper.begun)
}

func TestTurns_ATaskDoesNotBeginWhereItsTurnIsNotKept_MSG20(t *testing.T) {
	_, _, _, svc := socketAccess(t, v1alpha1.PlacePC, "")
	_, err := svc.GiveMessage("ada", "any", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)
	broken := errors.New("no room")

	err = turnsOf(t, svc, &turnProvider{fails: broken}).Begin(t.Context(), svc, "ada", "any")

	require.ErrorIs(t, err, broken)
}

// A message answers githubReached from its task's start on, and true where the record cannot be read.
func TestMessage_AnswersThatItsTaskReachedGitHub_MSG20(t *testing.T) {
	for name, keeper := range map[string]*turnProvider{
		"reached":             {reached: true},
		"a record not read":   {fails: errors.New("unreadable")},
		"a task that did not": {},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, _, svc := socketAccess(t, v1alpha1.PlacePC, "")
			_, err := svc.GiveMessage("ada", "any", v1alpha1.NewMessage{Content: "hello"})
			require.NoError(t, err)
			_, err = svc.MessageEnvironment("ada", "any")
			require.NoError(t, err)
			uids := []int{os.Geteuid()}
			h := NewHandler(svc, func() []int { return uids }, uids, slog.New(slog.NewTextHandler(io.Discard, nil)),
				WithTurns(turnsOf(t, svc, keeper)))
			w := httptest.NewRecorder()

			h.ServeHTTP(w, httptest.NewRequestWithContext(screenPeer(t), http.MethodGet,
				v1alpha1.Prefix+"/objects/Bot/ada/messages/any", strings.NewReader("")))

			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			assert.Equal(t, keeper.reached || keeper.fails != nil, strings.Contains(w.Body.String(), `"githubReached":true`), w.Body.String())
		})
	}
}
