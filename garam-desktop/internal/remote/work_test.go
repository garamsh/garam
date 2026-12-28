package remote_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	format "github.com/garamsh/garam/lib/remote"
)

func (h *hub) Works(context.Context) ([]remote.Work, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.works), h.refuse
}

func (h *hub) ChatWorks(_ context.Context, bot string) ([]remote.Work, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(h.works), func(w remote.Work) bool { return w.Bot != bot }), h.refuse
}

func (h *hub) WorkBot(_ context.Context, message string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, w := range h.works {
		if w.Message == message {
			return w.Bot, nil
		}
	}
	return "", remote.ErrNoBot
}

func (h *hub) Steps(_ context.Context, message string) ([]remote.WorkStep, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.steps[message]), h.refuse
}

func (h *hub) Stop(_ context.Context, message string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.refuseStop == nil {
		h.stopped = append(h.stopped, message)
	}
	return h.refuseStop
}

func (h *hub) LastChange(context.Context) (int64, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	number := h.turns
	if len(h.changes) > 0 {
		number += h.changes[len(h.changes)-1].Number
	}
	return number, h.refuse
}

// work has a bot at work, or says how its work stands now. One that ended
// changes its message.
func (h *hub) work(w remote.Work) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.works = append(slices.DeleteFunc(h.works, func(o remote.Work) bool { return o.Message == w.Message }), w)
	h.turns++
	if w.InHand() {
		return
	}
	for _, m := range h.said[w.Bot] {
		if m.ID == w.Message {
			h.note(w.Bot, m.ID, m.Place, m.At, false)
		}
	}
}

func (h *hub) step(message string, steps ...remote.WorkStep) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.steps == nil {
		h.steps = map[string][]remote.WorkStep{}
	}
	h.steps[message] = steps
	h.turns++
}

// later lets the PC gather what changed and says what the device heard.
func (v *viewer) later() []format.Word {
	v.t.Helper()
	time.Sleep(time.Second)
	synctest.Wait()
	return v.hears()
}

func (v *viewer) stepsOf(data format.StepsGetData) format.StepsData {
	v.t.Helper()
	answers := v.asks(format.SayStepsGet, data)
	require.Len(v.t, answers, 1)
	require.Equal(v.t, format.SaySteps, answers[0].Name, "%s", answers[0].Data)
	return read[format.StepsData](v.t, answers[0])
}

func TestWork_InHandIsInTheViewAndOnItsMessage(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "ask", "build it", true)
		done := 2
		a.hub.work(remote.Work{Message: "ask", Bot: "mira", Name: "Build", Done: &done, Total: &done, State: remote.WorkRunning, StartedAt: time.Now()})
		// One whose message the device was not told of is none to it.
		a.hub.work(remote.Work{Message: "elsewhere", Bot: "mira", State: remote.WorkRunning})
		bot, chat := v.of("Mira")

		all := v.views()
		require.Len(t, all.Works, 1)
		assert.EqualValues(t, 1, *all.WorksTotal)
		assert.Equal(t, format.Work{
			ID: "ask", Bot: bot, Chat: chat, Name: "Build", Done: all.Works[0].Done, Total: all.Works[0].Total,
			State: remote.WorkRunning, StartedAt: all.Works[0].StartedAt,
		}, all.Works[0])
		assert.EqualValues(t, 2, *all.Works[0].Done)
		assert.Contains(t, all.Have, format.ItemRef{Kind: "work", ID: "ask"})

		page := v.page(format.ChatGetData{Chat: chat})
		require.Len(t, page.Items, 1)
		require.NotNil(t, page.Items[0].Work)
		assert.Equal(t, "Build", page.Items[0].Work.Name)
		require.Len(t, page.Works, 1)

		a.hub.work(remote.Work{Message: "ask", Bot: "mira", State: "done", EndedAt: time.Now()})
		assert.Empty(t, v.views().Works)
		// Also a device that was away is given how it ended.
		after := v.page(format.ChatGetData{Chat: chat, After: &page.Change})
		require.Len(t, after.Items, 1)
		assert.Equal(t, "done", after.Items[0].Work.State)
		assert.Empty(t, after.Works)
	})
}

func TestOpen_WhatChangesIsSentWhileItHolds(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "ask", "build it", true)
		_, chat := v.of("Mira")
		first := v.asks(format.SayViewOpen, format.ViewGetData{})
		require.NotEmpty(t, first)
		require.Len(t, v.asks(format.SayChatOpen, format.ChatGetData{Chat: chat}), 1)
		assert.Empty(t, v.later(), "nothing changed")

		a.hub.say("mira", "reply", "built", false)
		var view format.ViewData
		var page format.ChatPageData
		for _, w := range v.later() {
			assert.Nil(t, w.Answers)
			switch w.Name {
			case format.SayView:
				view = read[format.ViewData](t, w)
			case format.SayChatPage:
				page = read[format.ChatPageData](t, w)
			}
		}
		assert.Greater(t, view.Number, read[format.ViewData](t, first[0]).Number)
		require.Len(t, view.Chats, 2-1)
		assert.Equal(t, "built", view.Chats[0].Last.Text)
		assert.Equal(t, []string{"built"}, texts(page))
		assert.Empty(t, v.later(), "it is sent once")

		a.hub.work(remote.Work{Message: "ask", Bot: "mira", Name: "Test", State: remote.WorkRunning})
		var works []format.Work
		for _, w := range v.later() {
			if w.Name == format.SayChatPage {
				works = read[format.ChatPageData](t, w).Works
			}
		}
		require.Len(t, works, 1)
		assert.Equal(t, "Test", works[0].Name)

		time.Sleep(time.Minute)
		synctest.Wait()
		v.hears()
		a.hub.say("mira", "more", "and more", false)
		assert.Empty(t, v.later(), "an open holds for a minute")
	})
}

func TestSteps_AreGivenForAnOpenChatAndThenAsTheyChange(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "ask", "build it", true)
		a.hub.work(remote.Work{Message: "ask", Bot: "mira", State: remote.WorkRunning})
		started := time.Now()
		one := remote.WorkStep{ID: "one", Command: "make", State: "done", Output: strings.Repeat("o", 40000), StartedAt: started}
		two := remote.WorkStep{ID: "two", Title: "Read", State: "running", StartedAt: started}
		a.hub.step("ask", one, two)
		_, chat := v.of("Mira")
		v.page(format.ChatGetData{Chat: chat})
		assert.Equal(t, format.ReasonUnavailable, v.refused(format.SayStepsGet, format.StepsGetData{Work: "ask"}), "the chat is not open")
		v.asks(format.SayChatOpen, format.ChatGetData{Chat: chat})

		all := v.stepsOf(format.StepsGetData{Work: "ask"})
		require.Len(t, all.Steps, 2)
		assert.False(t, all.More)
		assert.Len(t, all.Steps[0].Output, 16384)
		assert.EqualValues(t, 40000, all.Steps[0].OutputBytes)
		assert.Equal(t, "make", all.Steps[0].Command)

		two.State = "done"
		a.hub.step("ask", one, two)
		changed := v.stepsOf(format.StepsGetData{Work: "ask", After: &all.Number})
		require.Len(t, changed.Steps, 1)
		assert.Equal(t, "two", changed.Steps[0].ID)
		assert.Greater(t, changed.Number, all.Number)
		// One that names another answer is given all.
		assert.Len(t, v.stepsOf(format.StepsGetData{Work: "ask", After: &all.Number}).Steps, 2)

		// What does not fit in one word follows.
		var many []remote.WorkStep
		for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
			many = append(many, remote.WorkStep{ID: id, State: "done", Output: strings.Repeat(id, 16000), StartedAt: started})
		}
		a.hub.step("ask", many...)
		given := v.stepsOf(format.StepsGetData{Work: "ask"})
		require.True(t, given.More)
		ids := []string{}
		for {
			for _, step := range given.Steps {
				ids = append(ids, step.ID)
			}
			if !given.More {
				break
			}
			given = v.stepsOf(format.StepsGetData{Work: "ask", After: &given.Number})
		}
		assert.Equal(t, []string{"a", "b", "c", "d", "e", "f"}, ids)
	})
}

func TestStop_AsksTheBotForAWorkTheDeviceWasToldOf(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "ask", "build it", true)
		a.hub.work(remote.Work{Message: "ask", Bot: "mira", State: remote.WorkRunning})
		stop := format.WorkStopData{Work: "ask"}
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayWorkStop, stop), "not told of yet")
		_, chat := v.of("Mira")
		v.page(format.ChatGetData{Chat: chat})

		answers := v.asks(format.SayWorkStop, stop)
		require.Len(t, answers, 1)
		require.Equal(t, format.SayWorkStopped, answers[0].Name, "%s", answers[0].Data)
		assert.Equal(t, []string{"ask"}, a.hub.stopped)

		a.hub.refuseStop = remote.ErrWorkEnded
		assert.Equal(t, format.ReasonTooLate, v.refused(format.SayWorkStop, stop))
		a.hub.refuseStop = remote.ErrStopHere
		assert.Equal(t, format.ReasonAnswerOnHost, v.refused(format.SayWorkStop, stop))
		a.hub.refuseStop = nil

		a.hub.hide("mira", true)
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayWorkStop, stop))
		assert.Len(t, a.hub.stopped, 1)
	})
}
