package registeredbot_test

import (
	"context"
	"errors"
	"fmt"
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

// runs has each turn of turns stand under the run named, and answers
// unread of every one where that is set.
type runs struct {
	turns  map[string]string
	unread error
	// apart are the bots whose work went in a run of its own, with how
	// outside it was.
	apart []string
	// refused is why no run of its own begins.
	refused error
}

func (r *runs) In(ctx context.Context, bot, turn string) (context.Context, error) {
	return botrun.WithID(ctx, r.turns[bot+" "+turn]), r.unread
}

func (r *runs) Apart(ctx context.Context, bot string, outside bool, f func(ctx context.Context) error) error {
	if r.refused != nil {
		return r.refused
	}
	r.apart = append(r.apart, fmt.Sprint(bot, " ", outside))
	return f(botrun.WithID(ctx, "apart"))
}

// threeAnswers is a service whose bot b1 has an answer of each of three
// turns to carry to platform, and is at the last of them.
func threeAnswers(t *testing.T, platform registeredbot.Platform, at *runs, change func(*registeredbot.Registration)) registeredbot.Service {
	t.Helper()
	registrations := active()
	r, err := registrations.Get(t.Context(), "r1")
	require.NoError(t, err)
	if change != nil {
		change(&r)
		require.NoError(t, registrations.Save(t.Context(), r))
	}
	repository := &carried{
		crossed: crossed{kept: registrations, in: map[string]string{"l1": "m1", "l2": "m2", "l3": "m3"}}, out: map[string]bool{},
	}
	hub := &answered{replies: []message.Message{
		{ID: "a1", Sender: r.Bot, RepliedTo: "l1", Body: "yes", Turn: "over"},
		{ID: "a2", Sender: r.Bot, RepliedTo: "l2", Body: "yes", Turn: "ending"},
		{ID: "a3", Sender: r.Bot, RepliedTo: "l3", Body: "yes", Turn: "at"},
	}}
	return registeredbot.NewService(repository, platform, hub, noOrganizations{}, time.Now, registeredbot.PC{},
		registeredbot.WithRuns(at))
}

func twoStand() *runs { return &runs{turns: map[string]string{"b1 ending": "r1", "b1 at": "r2"}} }

func TestDeliver_EachAnswerNamesTheRunOfTheTurnThatWroteIt(t *testing.T) {
	platform := &namedReplies{}

	require.NoError(t, threeAnswers(t, platform, twoStand(), nil).Deliver(t.Context()))

	assert.Equal(t, []string{"m1 in ", "m2 in r1", "m3 in r2"}, platform.runs)
}

func TestDeliver_SendsNoAnswerWhoseRunCannotBeRead(t *testing.T) {
	platform := &namedReplies{}
	at := twoStand()
	at.unread = errors.New("the disk is full")

	require.ErrorIs(t, threeAnswers(t, platform, at, nil).Deliver(t.Context()), at.unread)

	assert.Empty(t, platform.runs)
}

func TestAnswer_CarriesTheBotsAnswersOnceEachUnderItsOwnRun(t *testing.T) {
	platform := &namedReplies{sending: sending{mail: []registeredbot.Mail{{ID: "m9", Person: "kim", Body: "Now?"}}}}
	service := threeAnswers(t, platform, twoStand(), nil)

	require.NoError(t, service.Answer(t.Context(), "b1"))
	require.NoError(t, service.Answer(t.Context(), "b1"))

	assert.Equal(t, []string{"m1 in ", "m2 in r1", "m3 in r2"}, platform.runs)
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

			require.NoError(t, threeAnswers(t, platform, twoStand(), change).Answer(t.Context(), "b1"))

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

func TestSync_BringsTheMemoryOverInARunOfItsOwn(t *testing.T) {
	platform := &namedMemory{remembering: memory(), runs: map[string]bool{}}
	repository := &kept{all: map[string]registeredbot.Registration{"r1": scout()}}
	at := &runs{refused: errorx.New(errorx.KindUnavailable, "garam is not reached")}
	service := registeredbot.NewService(repository, platform, newWrites(), noOrganizations{}, time.Now, registeredbot.PC{},
		registeredbot.WithRuns(at))

	_ = service.Sync(t.Context())
	assert.Empty(t, platform.runs)
	at.refused = nil
	require.NoError(t, service.Sync(t.Context()))

	assert.Equal(t, map[string]bool{"apart": true}, platform.runs)
	assert.Equal(t, []string{"b1 false"}, at.apart, "what it reads is no turn's")
	assert.Empty(t, platform.pages)
}
