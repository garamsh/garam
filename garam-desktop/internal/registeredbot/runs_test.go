package registeredbot_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// namedReplies is an organization that notes the run each reply names.
type namedReplies struct {
	sending
	runs []string
}

func (n *namedReplies) Reply(ctx context.Context, _, _, mail, _ string) error {
	n.runs = append(n.runs, mail+" in "+botrun.Of(ctx))
	return nil
}

// oneAnswer is a service whose bot b1 is at the run "r1", or at one that
// cannot be read, and has an answer to carry to platform.
func oneAnswer(t *testing.T, platform registeredbot.Platform, unread error, change func(*registeredbot.Registration)) registeredbot.Service {
	t.Helper()
	registrations := active()
	r, err := registrations.Get(t.Context(), "r1")
	require.NoError(t, err)
	if change != nil {
		change(&r)
		require.NoError(t, registrations.Save(t.Context(), r))
	}
	repository := &carried{
		crossed: crossed{kept: registrations, in: map[string]string{"l1": "m1"}}, out: map[string]bool{},
	}
	hub := &answered{replies: []message.Message{{ID: "a1", Sender: r.Bot, RepliedTo: "l1", Body: "yes"}}}
	return registeredbot.NewService(repository, platform, hub, noOrganizations{}, time.Now, registeredbot.PC{},
		registeredbot.WithRuns(func(ctx context.Context, bot string) (context.Context, error) {
			if bot != r.Bot {
				return ctx, errors.New("the run of another bot")
			}
			return botrun.WithID(ctx, "r1"), unread
		}))
}

func TestDeliver_AnswersUnderTheRunTheBotIsAt(t *testing.T) {
	platform := &namedReplies{}

	require.NoError(t, oneAnswer(t, platform, nil, nil).Deliver(t.Context()))

	assert.Equal(t, []string{"m1 in r1"}, platform.runs)

	platform = &namedReplies{}
	unread := errors.New("the disk is full")
	require.ErrorIs(t, oneAnswer(t, platform, unread, nil).Deliver(t.Context()), unread)
	assert.Empty(t, platform.runs, "an answer does not go out under no run")
}

func TestAnswer_CarriesTheBotsAnswersUnderTheRunItIsAskedWith(t *testing.T) {
	platform := &namedReplies{sending: sending{mail: []registeredbot.Mail{{ID: "m9", Person: "kim", Body: "Now?"}}}}
	service := oneAnswer(t, platform, nil, nil)

	require.NoError(t, service.Answer(botrun.WithID(t.Context(), "r0"), "b1"))
	require.NoError(t, service.Answer(botrun.WithID(t.Context(), "r0"), "b1"))

	assert.Equal(t, []string{"m1 in r0"}, platform.runs, "once, and not under the run the bot went on to")
	assert.Empty(t, platform.taken, "no mail is brought by it")
}

func TestAnswer_DoesNothingForABotThisPCDoesNotCarryFor(t *testing.T) {
	for name, change := range map[string]func(*registeredbot.Registration){
		"a paused bot": func(r *registeredbot.Registration) { r.Paused = registeredbot.PausedElsewhere },
		"an ended one": func(r *registeredbot.Registration) { r.State = registeredbot.StateEnded },
		"another PC's": func(r *registeredbot.Registration) { r.Bot = "b2" },
	} {
		t.Run(name, func(t *testing.T) {
			platform := &namedReplies{}

			require.NoError(t, oneAnswer(t, platform, nil, change).Answer(t.Context(), "b1"))

			assert.Empty(t, platform.runs)
		})
	}
}

// namedMemory is an organization that notes the runs its memory is
// asked for under.
type namedMemory struct {
	*remembering
	runs map[string]bool
}

func (n *namedMemory) MemoryPages(ctx context.Context, org, slug, under string) ([]registeredbot.MemoryPage, error) {
	n.runs[botrun.Of(ctx)] = true
	return n.remembering.MemoryPages(ctx, org, slug, under)
}

func TestSync_BringsTheMemoryOverUnderTheRunTheBotIsAt(t *testing.T) {
	platform := &namedMemory{remembering: memory(), runs: map[string]bool{}}
	repository := &kept{all: map[string]registeredbot.Registration{"r1": scout()}}
	away := errorx.New(errorx.KindUnavailable, "the runs are not read")
	unread := away
	service := registeredbot.NewService(repository, platform, newWrites(), noOrganizations{}, time.Now, registeredbot.PC{},
		registeredbot.WithRuns(func(ctx context.Context, _ string) (context.Context, error) {
			return botrun.WithID(ctx, "r1"), unread
		}))

	_ = service.Sync(t.Context())
	assert.Empty(t, platform.runs)
	unread = nil
	require.NoError(t, service.Sync(t.Context()))

	assert.Equal(t, map[string]bool{"r1": true}, platform.runs)
	assert.Empty(t, platform.pages)
}
