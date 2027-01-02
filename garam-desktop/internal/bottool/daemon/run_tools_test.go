package daemon_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// holding is a daemon that holds the first list it is put until the test
// lets it go, and hands the server the test's calls.
type holding struct {
	came, let chan struct{}
	calls     chan v1alpha1.ToolCall
	answers   chan v1alpha1.ToolAnswer
	// over ends the poll that waits.
	over chan struct{}

	mu    sync.Mutex
	begun bool
	// put is the lists in the order the daemon took them.
	put []v1alpha1.ToolList
}

func newHolding() *holding {
	return &holding{
		came: make(chan struct{}), let: make(chan struct{}),
		calls: make(chan v1alpha1.ToolCall, 1), answers: make(chan v1alpha1.ToolAnswer, 1),
		over: make(chan struct{}, 2),
	}
}

func (h *holding) PutTools(_ context.Context, _, _ string, list v1alpha1.ToolList) error {
	h.mu.Lock()
	first := !h.begun
	h.begun = true
	h.mu.Unlock()
	if first {
		close(h.came)
		<-h.let
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.put = append(h.put, list)
	return nil
}

func (h *holding) lists() []v1alpha1.ToolList {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.put)
}

func (h *holding) DeclareHub(context.Context, string) error { return nil }

func (h *holding) ToolCalls(ctx context.Context, wait time.Duration) ([]v1alpha1.ToolCall, error) {
	select {
	case call := <-h.calls:
		return []v1alpha1.ToolCall{call}, nil
	case <-h.over:
		return nil, nil
	case <-time.After(wait):
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (h *holding) AnswerToolCall(_ context.Context, _ string, answer v1alpha1.ToolAnswer) error {
	h.answers <- answer
	return nil
}

func (h *holding) HandOverToolCalls(context.Context) error {
	h.over <- struct{}{}
	return nil
}

// posting is the connections of an organization whose bots may post in
// the run r1, and whose call is not answered.
type posting struct{ called chan struct{} }

const postTool = "team-slack__post"

func (posting) Tools(ctx context.Context, _ string) ([]hubtool.ConnectionTool, error) {
	if botrun.Of(ctx) != "r1" {
		return nil, nil
	}
	return []hubtool.ConnectionTool{{
		Name: postTool, Connection: "team-slack", Tool: "post", InputSchema: json.RawMessage(`{"type":"object"}`),
	}}, nil
}

func (p posting) ForWorkers(context.Context, string) (bottool.WorkerConnectionList, error) {
	return bottool.WorkerConnectionList{}, nil
}

func (p posting) Call(ctx context.Context, _ string, _ bottool.ConnectionRequest) (hubtool.ConnectionCall, error) {
	p.called <- struct{}{}
	<-ctx.Done()
	return hubtool.ConnectionCall{}, bottool.ErrUnsure
}

func (posting) Read(context.Context, string, string) (hubtool.ConnectionCall, error) {
	return hubtool.ConnectionCall{}, nil
}

// organizationHub is the server of the bot mira, which an organization
// registered and which is in the run inHand as the app begins, "" of
// none, over client.
func organizationHub(t *testing.T, client daemon.Client, inHand string) (*daemon.Server, posting) {
	t.Helper()
	h := placeHub(t, "mira")
	p := posting{called: make(chan struct{}, 1)}
	registered := func(context.Context, string) (bool, error) { return true, nil }
	tools := bottool.NewService(h.messages, h.participants, h.documents, noBoard{}, bottool.Coworks{}, h.connectors, h.secrets,
		registered, bottool.WithOrganizationConnections(p),
		bottool.WithRuns(func(ctx context.Context, _, _ string) (context.Context, error) {
			return botrun.WithID(ctx, "r1"), nil
		}),
		bottool.WithRunInHand(func(ctx context.Context, _ string) (context.Context, error) {
			return botrun.WithID(ctx, inHand), nil
		}))
	server := daemon.New(tools, h.participants, client, func(ctx context.Context, _ time.Duration) error { return ctx.Err() })
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		server.Run(ctx, func(err error) { assert.NoError(t, err) })
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return server, p
}

func canPost(list v1alpha1.ToolList) bool {
	return slices.ContainsFunc(list.Tools, func(tool v1alpha1.Tool) bool { return tool.Name == postTool })
}

func TestRun_ATurnThatGoesOnAsTheAppBeginsKeepsItsRunsTools(t *testing.T) {
	client := newHolding()
	close(client.let)
	organizationHub(t, client, "r1")

	require.Eventually(t, func() bool { return len(client.lists()) > 0 }, 5*time.Second, 5*time.Millisecond)

	assert.True(t, canPost(client.lists()[0]))
}

// deaf is a daemon that never answers the lists put on mira.
type deaf struct{ *holding }

func (d deaf) PutTools(ctx context.Context, bot, _ string, _ v1alpha1.ToolList) error {
	if bot == "mira" {
		<-ctx.Done()
		return errors.Join(place.ErrUnreachable, ctx.Err())
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.put = append(d.put, v1alpha1.ToolList{})
	return nil
}

func TestPublish_ABotWhoseListIsNotTakenHoldsTheOthersForAWhileOnly(t *testing.T) {
	h := placeHub(t, "mira", "noor")
	synctest.Test(t, func(t *testing.T) {
		client := deaf{newHolding()}
		server := daemon.New(listless{}, h.participants, client, nil)
		began := time.Now()

		err := server.Publish(t.Context())

		require.ErrorContains(t, err, "put the hub's tools on mira: no answer within 10s")
		assert.Equal(t, 10*time.Second, time.Since(began))
		assert.Len(t, client.lists(), 1, "noor's is put all the same")
	})
}

// listless is the hub's tools, of which no bot is served any.
type listless struct{ bottool.Service }

func (listless) Lists(context.Context) (bottool.Lists, error) { return bottool.Lists{}, nil }

func TestReady_ItsListStaysOverOneThatWasBeingPut(t *testing.T) {
	client := newHolding()
	server, _ := organizationHub(t, client, "")
	<-client.came
	ready := make(chan error, 1)
	go func() { ready <- server.Ready(botrun.WithID(t.Context(), "r1"), "mira") }()
	// Time for the run's list to go past the one in hand, where it may.
	select {
	case err := <-ready:
		t.Errorf("the run's list was put before the one in hand: %v", err)
		ready <- err
	case <-time.After(300 * time.Millisecond):
	}
	close(client.let)

	require.NoError(t, <-ready)

	put := client.lists()
	require.GreaterOrEqual(t, len(put), 2)
	assert.False(t, canPost(put[0]))
	assert.True(t, canPost(put[len(put)-1]))
	assert.Contains(t, put[len(put)-1].Instructions, `"mira"`)

	require.NoError(t, server.Ready(t.Context(), "nobody"))
	require.NoError(t, server.Ready(botrun.WithID(t.Context(), "r2"), "mira"))
	put = client.lists()
	assert.False(t, canPost(put[len(put)-1]), "the run r2 has none")
}

func TestHandOver_ACallThatMayHaveBeenDoneIsNotToBeMadeAgain(t *testing.T) {
	client := newHolding()
	close(client.let)
	server, p := organizationHub(t, client, "")
	client.calls <- v1alpha1.ToolCall{
		ID: "c1", Bot: "mira", Tool: bottool.Entry, Name: postTool, Arguments: json.RawMessage(`{}`), Deadline: time.Now().Add(time.Minute),
	}
	<-p.called

	require.NoError(t, server.HandOver(t.Context(), 50*time.Millisecond))

	said := text(t, <-client.answers)
	assert.Contains(t, said, "nobody can tell whether it was done")
	assert.NotContains(t, said, "make it again")
}
