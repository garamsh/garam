package registeredbot_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// crossed is a Repository that keeps the mail that crossed, by the hub's
// message.
type crossed struct {
	*kept
	in map[string]string
}

func (*crossed) Delivered(context.Context, string, string) (bool, error) { return false, nil }

func (c *crossed) AddMail(_ context.Context, _, message, remote string, _ bool) error {
	c.in[message] = remote
	return nil
}

func (c *crossed) Remote(_ context.Context, _, message string) (string, bool, error) {
	remote, ok := c.in[message]
	return remote, ok, nil
}

// sending is an organization with mail for the bot.
type sending struct {
	registeredbot.Platform
	mail  []registeredbot.Mail
	taken []string
}

func (s *sending) Mail(context.Context, string, string) ([]registeredbot.Mail, error) {
	return s.mail, nil
}

func (s *sending) Take(_ context.Context, _, _, mail string) error {
	s.taken = append(s.taken, mail)
	return nil
}

// inbox is a Hub that keeps the bodies it receives.
type inbox struct {
	registeredbot.Hub
	bodies []string
}

func (*inbox) Correspondent(_ context.Context, org string) (string, error) { return "org:" + org, nil }

func (i *inbox) Receive(_ context.Context, _, _, body, _ string) (message.Message, error) {
	i.bodies = append(i.bodies, body)
	return message.Message{ID: "l" + body[:1]}, nil
}

func (*inbox) Replies(context.Context, string) ([]message.Message, error) { return nil, nil }

func TestDeliver_KeepsWhoWroteEachMailAndTheTeamThatAnswers(t *testing.T) {
	const team = "grn:acme/iam/group/refunds"
	repository := &crossed{kept: active(), in: map[string]string{}}
	platform := &sending{mail: []registeredbot.Mail{
		{ID: "m1", Person: "kim", Body: "Now?"},
		{ID: "m2", Person: "kim", Team: team, Body: "Done"},
		{ID: "m3", Person: "refunds", Team: team, Closed: true, Body: "The team is gone"},
	}}
	hub := &inbox{}
	service := registeredbot.NewService(repository, platform, hub, noOrganizations{}, time.Now, registeredbot.PC{})

	require.NoError(t, service.Deliver(t.Context()))

	assert.Equal(t, []string{"kim:\nNow?", team + " (kim):\nDone", team + " [closed]:\nThe team is gone"}, hub.bodies)
	assert.Equal(t, []string{"m1", "m2", "m3"}, platform.taken)
	for i, want := range []string{"kim", team, team} {
		writer, ok := registeredbot.WriterOf(hub.bodies[i])
		assert.True(t, ok)
		assert.Equal(t, want, writer)
	}
	for i, want := range []struct {
		team       string
		closed, ok bool
	}{{}, {team, false, true}, {team, true, true}} {
		got, closed, ok := registeredbot.TeamOf(hub.bodies[i])
		assert.Equal(t, want.team, got)
		assert.Equal(t, want.closed, closed)
		assert.Equal(t, want.ok, ok)
	}
	for _, writer := range []string{"grn:/iam/user/bea", "grn:acme/iam/bot/helper", "bea"} {
		got, closed, ok := registeredbot.TeamOf(writer + ":\nHi")
		assert.False(t, ok || closed, writer)
		assert.Empty(t, got)
	}
	_, ok := registeredbot.WriterOf("hi")
	assert.False(t, ok)

	remote, err := service.Remote(t.Context(), "b1", "lk")
	require.NoError(t, err)
	assert.Equal(t, "m1", remote)
	_, err = service.Remote(t.Context(), "b1", "other")
	require.ErrorIs(t, err, registeredbot.ErrUnknown)
	_, err = service.Remote(t.Context(), "b2", "lk")
	require.ErrorIs(t, err, registeredbot.ErrNotRegistered)
}

func (i *inbox) Given(context.Context, string) ([]registeredbot.Given, error) { return nil, nil }

func (i *inbox) Hold(context.Context, string) (func(context.Context) error, error) {
	return func(context.Context) error { return nil }, nil
}

func (i *inbox) KeepsMemory() bool { return false }

// answering is an organization that answers each reply by what refuses
// holds for its mail.
type answering struct {
	sending
	refuses map[string]error
	told    []string
}

func (a *answering) Reply(_ context.Context, _, _, mail, body string) error {
	a.told = append(a.told, mail+" "+body)
	return a.refuses[mail]
}

// answered is an inbox with replies of the bot's to carry.
type answered struct {
	inbox
	replies []message.Message
}

func (a *answered) Replies(context.Context, string) ([]message.Message, error) { return a.replies, nil }

func (a *answered) Receive(_ context.Context, _, _, body, _ string) (message.Message, error) {
	a.bodies = append(a.bodies, body)
	return message.Message{ID: "n"}, nil
}

// carried is a crossed that knows which replies crossed.
type carried struct {
	crossed
	out map[string]bool
}

func (c *carried) AddMail(ctx context.Context, registration, message, remote string, in bool) error {
	if !in {
		c.out[remote] = true
		return nil
	}
	return c.crossed.AddMail(ctx, registration, message, remote, in)
}

func (c *carried) ReplyTold(_ context.Context, _, remote string) (bool, error) {
	return c.out[remote], nil
}

func TestDeliver_GoesOnPastAReplyGaramRefusesForGoodAndTellsOfIt(t *testing.T) {
	bot, err := active().Get(t.Context(), "r1")
	require.NoError(t, err)
	repository := &carried{
		crossed: crossed{kept: active(), in: map[string]string{"l1": "m1", "l2": "m2", "l3": "m3"}}, out: map[string]bool{},
	}
	platform := &answering{refuses: map[string]error{
		"m1": &registeredbot.ReplyRefused{Err: errorx.New(errorx.KindFailedPrecondition, "it takes no answer")},
		"m3": errorx.New(errorx.KindUnavailable, "garam is away"),
	}}
	hub := &answered{}
	for _, id := range []string{"1", "2", "3"} {
		hub.replies = append(hub.replies, message.Message{ID: "a" + id, Sender: bot.Bot, RepliedTo: "l" + id, Body: "yes"})
	}
	service := registeredbot.NewService(repository, platform, hub, noOrganizations{}, time.Now, registeredbot.PC{})

	for range 2 {
		require.ErrorContains(t, service.Deliver(t.Context()), "garam is away", "what may pass later is tried again")
	}

	assert.Equal(t, []string{"m1 yes", "m2 yes", "m3 yes", "m3 yes"}, platform.told)
	assert.Equal(t, []string{"garam:\nYour answer to l1 was not delivered and will not be sent again: it takes no answer"}, hub.bodies)
}
