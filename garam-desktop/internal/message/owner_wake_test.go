package message_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/task"
)

const owner = participant.OwnerID

// tasked is a hub whose owner's tasks tell its bots of what is done on
// them, as the app wires them.
type tasked struct {
	*hub
	records *personaltask.Store
	screen  worktask.Personal
	teller  *bottool.TaskWakes
	// answered are the questions a card of a chat has answered.
	answered map[string]bool
	vault    *page.Vault
}

func newTasked(t *testing.T) *tasked {
	t.Helper()
	h := &tasked{hub: team(t), answered: map[string]bool{}}
	h.isolated = true
	vault, err := page.Open(t.Context(), t.TempDir(), &pagetest.Keyring{})
	require.NoError(t, err)
	h.vault = vault
	h.open(t)
	return h
}

// open wires the records as a start of the app does.
func (h *tasked) open(t *testing.T) {
	t.Helper()
	h.records = personaltask.New(h.vault, h.now)
	h.screen = worktask.Personal{Store: h.records, People: h.participants}
	h.teller = bottool.NewTaskWakes(h.records, h.Service,
		func(_ context.Context, _, _, question string) (bool, error) { return h.answered[question], nil })
}

// byBot gives a task as a bot does, which the owner's teller passes by.
func (h *tasked) byBot(t *testing.T, bot, to string) personaltask.Task {
	t.Helper()
	made, err := h.records.Give(t.Context(), personaltask.Gift{ID: uuid.NewString(), By: bot, To: to, Title: "plan"})
	require.NoError(t, err)
	return made
}

func (h *tasked) create(t *testing.T, to string) worktask.Task {
	t.Helper()
	made, err := h.screen.Create(t.Context(), worktask.Draft{ID: uuid.NewString(), Title: "plan", Assignee: to})
	require.NoError(t, err)
	return made
}

func (h *tasked) move(t *testing.T, id string, d worktask.MoveDraft) {
	t.Helper()
	kept, err := h.records.Get(t.Context(), id)
	require.NoError(t, err)
	d.Over = kept.LastMove().ID
	_, err = h.screen.Move(t.Context(), id, d)
	require.NoError(t, err)
}

func (h *tasked) asked(t *testing.T) (personaltask.Task, string) {
	t.Helper()
	made := h.byBot(t, owner, "noor")
	made, err := h.records.Move(t.Context(), made.ID, "noor", personaltask.Step{
		Move: task.MoveAsk, Over: made.LastMove().ID, To: owner,
		Ask: &task.Question{Text: "which?"},
	})
	require.NoError(t, err)
	return made, made.Questions[0].ID
}

// woken are noor's wakes after a pass.
func (h *tasked) woken(t *testing.T) []message.Entry {
	t.Helper()
	h.deliver(t)
	h.deliver(t)
	return h.hub.wakes(t, "noor")
}

// settle runs and ends every wake a case's setup started, and answers how
// many those were.
func (h *tasked) settle(t *testing.T) int {
	t.Helper()
	wakes := h.woken(t)
	if len(wakes) > 0 {
		h.end(t, "noor", wakes[len(wakes)-1].ID, v1alpha1.OutcomeDone)
	}
	return len(h.woken(t))
}

// ownersActs are the seven ways the owner's work reaches a bot. Each
// sets its task up and answers the act alone.
var ownersActs = map[string]func(t *testing.T, h *tasked) (act func()){
	"a task made and given": func(t *testing.T, h *tasked) func() {
		return func() { h.create(t, "noor") }
	},
	"a task given on": func(t *testing.T, h *tasked) func() {
		made := h.create(t, owner)
		return func() { h.move(t, made.ID, worktask.MoveDraft{Move: "assign", To: "noor"}) }
	},
	"a finished task opened again": func(t *testing.T, h *tasked) func() {
		made := h.byBot(t, owner, "noor")
		_, err := h.records.Move(t.Context(), made.ID, "noor",
			personaltask.Step{Move: task.MoveFinish, Over: made.LastMove().ID})
		require.NoError(t, err)
		return func() { h.move(t, made.ID, worktask.MoveDraft{Move: "reopen"}) }
	},
	"a question answered": func(t *testing.T, h *tasked) func() {
		made, question := h.asked(t)
		return func() {
			_, err := h.screen.Answer(t.Context(), made.ID, question, worktask.AnswerDraft{Words: "this"})
			require.NoError(t, err)
		}
	},
	"a task a bot asked for finished": func(t *testing.T, h *tasked) func() {
		made := h.byBot(t, "noor", owner)
		return func() { h.move(t, made.ID, worktask.MoveDraft{Move: "finish"}) }
	},
	"a comment on a bot's task": func(t *testing.T, h *tasked) func() {
		made := h.byBot(t, owner, "noor")
		return func() { require.NoError(t, h.screen.Comment(t.Context(), made.ID, uuid.NewString(), "look")) }
	},
	"a bot named in a comment": func(t *testing.T, h *tasked) func() {
		made := h.byBot(t, "noor", owner)
		return func() {
			require.NoError(t, h.screen.Comment(t.Context(), made.ID, uuid.NewString(), "[@noor](person:noor) look"))
		}
	},
}

func TestTaskWakes_WhatTheOwnerDoesStartsTheBot(t *testing.T) {
	for name, set := range ownersActs {
		t.Run(name, func(t *testing.T) {
			h := newTasked(t)
			act := set(t, h)
			before := h.settle(t)

			act()
			wakes := h.woken(t)

			require.Len(t, wakes, before+1)
			last := wakes[len(wakes)-1]
			assert.Equal(t, "[From garam, not the owner] 1 task change: Ada. Read them with your task tools.",
				last.Body)
			assert.Equal(t, 0, last.Depth, "the owner's work begins a chain of its own")
		})
	}
}

func TestTaskWakes_TheOwnersWorkHeedsNoBotsSwitch(t *testing.T) {
	h := newTasked(t)
	require.NoError(t, h.SetWakesFromBots(t.Context(), "noor", false))
	h.create(t, "noor")

	assert.Len(t, h.woken(t), 1)
}

func TestTaskWakes_TheHoursLimitIsNotTheOwners(t *testing.T) {
	h := newTasked(t)
	fill := func(n int) {
		t.Helper()
		for i := range n {
			id := fmt.Sprintf("wake%d", i)
			require.NoError(t, h.kept.AddWake(t.Context(), message.Message{
				ID: id, Kind: message.KindChat, Sender: owner, Recipient: "noor", Body: "w",
				SentAt: time.Now(), State: message.StateSent, Chain: id, Wake: true,
			}, nil, []string{"another"}))
			_, err := h.kept.Finish(t.Context(), id, message.TaskDone, "", nil)
			require.NoError(t, err)
		}
	}
	fill(message.WakesPerHour - 1)
	made := func() int {
		t.Helper()
		n, err := h.kept.WakesSince(t.Context(), "noor", time.Now().Add(-time.Hour))
		require.NoError(t, err)
		return n
	}
	// run makes a task for noor and runs the wake it causes.
	run := func() {
		t.Helper()
		before := len(h.woken(t))
		h.create(t, "noor")
		wakes := h.woken(t)
		require.Len(t, wakes, before+1)
		h.end(t, "noor", wakes[before].ID, v1alpha1.OutcomeDone)
	}

	run()
	assert.Equal(t, message.WakesPerHour-1, made(), "a wake of the owner's work is none of the hour's")
	require.NoError(t, h.kept.AddWake(t.Context(), message.Message{
		ID: "last", Kind: message.KindChat, Sender: owner, Recipient: "noor", Body: "w",
		SentAt: time.Now(), State: message.StateSent, Chain: "last", Wake: true,
	}, nil, []string{"another"}))
	_, err := h.kept.Finish(t.Context(), "last", message.TaskDone, "", nil)
	require.NoError(t, err)

	run()
}

func TestTaskWakes_TheStopSwitchKeepsItForOneWake(t *testing.T) {
	h := newTasked(t)
	h.flip(t, true)
	h.create(t, "noor")
	h.create(t, "noor")
	assert.Empty(t, h.woken(t))

	h.flip(t, false)

	wakes := h.woken(t)
	require.Len(t, wakes, 1)
	assert.Contains(t, wakes[0].Body, " 2 task changes: Ada.")
}

func TestTaskWakes_AnAnswerWhileTheBotWorksIsLookedAtOnceAfter(t *testing.T) {
	h := newTasked(t)
	made, question := h.asked(t)
	before := h.settle(t)
	require.NoError(t, h.screen.Comment(t.Context(), made.ID, uuid.NewString(), "one"))
	first := h.woken(t)
	require.Len(t, first, before+1)

	_, err := h.screen.Answer(t.Context(), made.ID, question, worktask.AnswerDraft{Words: "this"})
	require.NoError(t, err)
	assert.Len(t, h.woken(t), before+1, "noor is working")
	h.end(t, "noor", first[before].ID, v1alpha1.OutcomeDone)

	second := h.woken(t)
	require.Len(t, second, before+2)
	h.end(t, "noor", second[before+1].ID, v1alpha1.OutcomeDone)
	require.NoError(t, h.teller.Sweep(t.Context()))
	assert.Len(t, h.woken(t), before+2, "nothing starts the same work twice")
}

// An app that dies between the write of the record and the keeping of
// what it wakes tells at its next start, once.
func TestTaskWakes_WhatTheAppDiedBeforeTellingIsToldAtTheStart(t *testing.T) {
	h := newTasked(t)
	h.records.OnWritten(nil)
	h.create(t, "noor")
	assert.Empty(t, h.woken(t))

	h.open(t)
	require.NoError(t, h.teller.Sweep(t.Context()))
	require.NoError(t, h.teller.Sweep(t.Context()))

	wakes := h.woken(t)
	require.Len(t, wakes, 1)
	h.end(t, "noor", wakes[0].ID, v1alpha1.OutcomeDone)
	require.NoError(t, h.teller.Sweep(t.Context()))
	assert.Len(t, h.woken(t), 1)
}

// A chat card's answer tells the bot by its own message.
func TestTaskWakes_ACardsAnswerWakesOnlyWhereTheCardWasNotKept(t *testing.T) {
	for name, card := range map[string]struct {
		kept  bool
		wakes int
	}{"the card was kept": {kept: true}, "the app died before the card was kept": {wakes: 1}} {
		t.Run(name, func(t *testing.T) {
			h := newTasked(t)
			made, question := h.asked(t)
			before := h.settle(t)
			_, err := h.records.Answer(bottool.ByCard(t.Context()), made.ID, owner, question,
				personaltask.Response{Words: "this"})
			require.NoError(t, err)
			assert.Len(t, h.woken(t), before)

			h.answered[question] = card.kept
			require.NoError(t, h.teller.Sweep(t.Context()))

			assert.Len(t, h.woken(t), before+card.wakes)
		})
	}
}

func TestTaskWakes_WhatWasDoneBeforeThisReleaseWakesNobody(t *testing.T) {
	h := newTasked(t)
	h.records = personaltask.New(h.vault, func() time.Time { return time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC) })
	h.screen.Store = h.records
	h.create(t, "noor")

	h.open(t)
	require.NoError(t, h.teller.Sweep(t.Context()))

	assert.Empty(t, h.woken(t))
}
