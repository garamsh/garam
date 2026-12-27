package scenario_test

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// realGateway runs the egress gateway of the release the app ships, in
// a folder of its own.
func realGateway(t *testing.T) (dir string) {
	t.Helper()
	// A socket's path holds about 100 bytes.
	dir, err := os.MkdirTemp("", "eg")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	out, err := exec.Command("go", "tool", "-n", "sluice").Output()
	require.NoError(t, err)
	ctx, stop := context.WithCancel(context.Background())
	done, err := egress.NewProcess(strings.TrimSpace(string(out)), dir, dir, slog.New(slog.DiscardHandler)).Run(ctx)
	if err != nil {
		stop()
	}
	require.NoError(t, err)
	t.Cleanup(func() { stop(); <-done })
	return dir
}

// asks sends a request for model at bot's socket of the gateway in dir,
// with standIn in place of the key, and answers the status. It is 0
// where the gateway serves the bot no socket. model is one the key does
// not name, so that no request leaves the gateway.
func asks(t *testing.T, dir, bot, key, standIn, model string) int {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", egresssocket.LLM(dir, bot))
		}}}
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		egresssocket.LLMURL(secret.GatewayName(key, bot))+"v1/responses", strings.NewReader(`{"model":"`+model+`"}`))
	require.NoError(t, err)
	r.Header.Set("Authorization", "Bearer "+standIn)
	a, err := client.Do(r)
	if err != nil {
		return 0
	}
	require.NoError(t, a.Body.Close())
	return a.StatusCode
}

// The owner keeps a model key, gives it to a bot, and makes it an
// automation that waits for a request: the gateway knows the bot's
// stand-in for the key, and a request garam holds for the automation
// reaches the bot's chat as what came from outside once the bot is on
// a model the key allows. Taken back, the
// key answers no request of the bot's. garam checks a
// request's signature before it holds it, which is before this story.
func TestModelKey_GivenToABotItRunsOnItAndARequestReachesItsChat(t *testing.T) {
	dir := realGateway(t)
	s := beginWith(t, func(p *app.HubParts) {
		p.Errands, p.EgressDir = noErrands{}, dir
		p.Values = &keyring{values: map[string]secret.Value{}}
	})
	ctx := t.Context()
	// The place keeps no login for codex, so it runs on a key.
	_, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{
		Name: "mira", Role: "Writer", SOUL: "You write.", Harness: "claude-code",
	})
	require.NoError(t, err)
	_, err = s.hub.Participants.SetEngine(ctx, "mira", "codex")
	require.NoError(t, err)

	key, err := s.hub.Secrets.Add(ctx, secret.NewSecret{
		Name: "Work", Kind: secret.KindModel, Provider: secret.ProviderOpenAI,
		Value: "made-up-key", AllowedModels: []string{"allowed-model"},
	})
	require.NoError(t, err)
	standIn := secret.StandIn(key.ID, "mira")
	require.Zero(t, asks(t, dir, "mira", key.ID, standIn, "other"), "control: a kept key is no bot's")

	require.NoError(t, s.hub.Secrets.Give(ctx, key.ID, "mira"))
	require.NoError(t, s.hub.Secrets.SyncGateway(ctx))
	assert.Equal(t, http.StatusForbidden, asks(t, dir, "mira", key.ID, standIn, "other"), "the key's models bound it")
	assert.Equal(t, http.StatusUnauthorized, asks(t, dir, "mira", key.ID, "made-up-key-of-no-one", "other"))

	garam := &oneRequest{}
	app.ConnectRequests(s.hub, "pc-1", garam, recorded{})
	made, err := s.hub.Automations.Create(ctx, automation.Draft{
		Spec:        automation.Spec{Bot: "mira", Webhook: true, On: true},
		Instruction: "Say what was pushed.",
	})
	require.NoError(t, err)
	_, err = s.hub.Automations.Hook(ctx, made.ID)
	require.NoError(t, err)
	garam.waiting = []automation.Request{{ID: "r-1", Automation: made.ID, Event: "push", Body: "three commits", ReceivedAt: time.Now()}}
	// The bot names no model, which the key does not allow, so the
	// request waits until one is chosen.
	waits, err := s.hub.Automations.Fetch(ctx)
	require.NoError(t, err)
	require.True(t, waits)
	kept, err := s.hub.Automations.List(ctx)
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Equal(t, automation.ReasonModel, kept[0].Status.Waiting)
	chat, err := s.hub.Messages.Conversation(ctx, participant.OwnerID, "mira")
	require.NoError(t, err)
	require.Empty(t, chat)

	_, err = s.hub.Participants.SetModel(ctx, "mira", "allowed-model")
	require.NoError(t, err)
	waits, err = s.hub.Automations.Fetch(ctx)
	require.NoError(t, err)
	require.False(t, waits)

	chat, err = s.hub.Messages.Conversation(ctx, participant.OwnerID, "mira")
	require.NoError(t, err)
	require.Len(t, chat, 1)
	assert.Equal(t, "Say what was pushed.", chat[0].Body)
	assert.Equal(t, "X-GitHub-Event: push\n\nthree commits", chat[0].Outside)

	require.NoError(t, s.hub.Secrets.TakeBack(ctx, key.ID, "mira"))
	assert.Equal(t, 0, asks(t, dir, "mira", key.ID, standIn, "other"), "the gateway puts the key in no more")
}
