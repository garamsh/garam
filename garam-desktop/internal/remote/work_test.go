package remote_test

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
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

func (h *hub) WorksOf(_ context.Context, messages []string) ([]remote.Work, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(h.works), func(w remote.Work) bool { return !slices.Contains(messages, w.Message) }), h.refuse
}

// bounded keeps how long a call was given.
func (h *hub) bounded(ctx context.Context) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var left time.Duration
	if end, ok := ctx.Deadline(); ok {
		left = time.Until(end)
	}
	h.bounds = append(h.bounds, left)
}

func (h *hub) Steps(ctx context.Context, message string) ([]remote.WorkStep, error) {
	h.bounded(ctx)
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.steps[message]), h.refuse
}

func (h *hub) Stop(ctx context.Context, message string) error {
	h.bounded(ctx)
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

		later(61 * time.Second)
		assert.Equal(t, format.ReasonUnavailable, v.refused(format.SayStepsGet, format.StepsGetData{Work: "ask"}), "an open holds for a minute")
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

// What was begun while its bot was shown to no device stays on this PC
// (ADR-0457 decision 21).
func TestWork_BegunWhileItsBotWasNotShownStaysHere(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "old", "hello", true)
		v.of("Mira")
		a.hub.hide("mira", true)
		later(time.Minute)
		while := time.Now()
		later(time.Minute)
		v.views()
		later(time.Minute)
		a.hub.hide("mira", false)
		// What is said is of the bot's time only after a look saw it again.
		_, chat := v.of("Mira")
		later(time.Second)
		a.hub.say("mira", "ask", "and again", true)
		v.page(format.ChatGetData{Chat: chat})
		a.hub.work(remote.Work{Message: "ask", Bot: "mira", State: remote.WorkRunning, StartedAt: while})

		assert.Empty(t, v.views().Works)
		page := v.page(format.ChatGetData{Chat: chat})
		require.NotEmpty(t, page.Items)
		for _, item := range page.Items {
			assert.Nil(t, item.Work)
		}
		assert.Empty(t, page.Works)
		v.asks(format.SayChatOpen, format.ChatGetData{Chat: chat})
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayStepsGet, format.StepsGetData{Work: "ask"}))
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayWorkStop, format.WorkStopData{Work: "ask"}))
		assert.Empty(t, a.hub.stopped)

		a.hub.work(remote.Work{Message: "ask", Bot: "mira", State: remote.WorkRunning, StartedAt: time.Now()})
		a.hub.step("ask",
			remote.WorkStep{ID: "old", State: "done", StartedAt: while},
			remote.WorkStep{ID: "new", State: "done", StartedAt: time.Now()})
		assert.Len(t, v.views().Works, 1)
		given := v.stepsOf(format.StepsGetData{Work: "ask"})
		require.Len(t, given.Steps, 1)
		assert.Equal(t, "new", given.Steps[0].ID)
	})
}

// What has the form of a secret is not in a work's name or in a step.
func TestWork_SecretFormsAreConcealed(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		key := "AKIA" + strings.Repeat("Q", 16)
		a.hub.say("mira", "ask", "build it", true)
		a.hub.work(remote.Work{Message: "ask", Bot: "mira", Name: "with " + key, State: remote.WorkRunning})
		_, chat := v.of("Mira")
		page := v.page(format.ChatGetData{Chat: chat})
		v.asks(format.SayChatOpen, format.ChatGetData{Chat: chat})
		a.hub.step("ask", remote.WorkStep{ID: "one", State: "done", Name: key, Title: key, Command: key, Output: key, StartedAt: time.Now()})

		require.Len(t, v.views().Works, 1)
		given := v.stepsOf(format.StepsGetData{Work: "ask"})
		require.Len(t, given.Steps, 1)
		for _, all := range []any{v.views().Works, page.Works, page.Items, given} {
			raw, err := json.Marshal(all)
			require.NoError(t, err)
			assert.NotContains(t, string(raw), key)
		}
	})
}

// A step or a name that names a hidden bot is left out (ADR-0457
// decision 17).
func TestWork_WhatNamesAHiddenBotIsLeftOut(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "ask", "build it", true)
		a.hub.work(remote.Work{Message: "ask", Bot: "mira", Name: "Ask Noah", State: remote.WorkRunning, Steps: 9})
		_, chat := v.of("Mira")
		v.page(format.ChatGetData{Chat: chat})
		v.asks(format.SayChatOpen, format.ChatGetData{Chat: chat})
		now := time.Now()
		steps := []remote.WorkStep{{ID: "plain", State: "done", StartedAt: now}}
		for i, name := range []func(*remote.WorkStep){
			func(s *remote.WorkStep) { s.Parent = "noah" },
			func(s *remote.WorkStep) { s.Name = "Noah" },
			func(s *remote.WorkStep) { s.Tool = "ask_noah" },
			func(s *remote.WorkStep) { s.Kind = "noah" },
			func(s *remote.WorkStep) { s.Title = "Asked NOAH" },
			func(s *remote.WorkStep) { s.Command = "send --to noah" },
			func(s *remote.WorkStep) { s.Output = strings.Repeat("o", 40000) + "Noah에게" },
		} {
			one := remote.WorkStep{ID: strconv.Itoa(i), State: "done", StartedAt: now}
			name(&one)
			steps = append(steps, one)
		}
		a.hub.step("ask", steps...)
		assert.Len(t, v.stepsOf(format.StepsGetData{Work: "ask"}).Steps, len(steps), "control")
		works := v.views().Works
		require.Len(t, works, 1)
		assert.Equal(t, "Ask Noah", works[0].Name, "control")
		assert.EqualValues(t, 9, works[0].Steps, "control")

		a.hub.hide("noah", true)
		given := v.stepsOf(format.StepsGetData{Work: "ask"})
		require.Len(t, given.Steps, 1)
		assert.Equal(t, "plain", given.Steps[0].ID)
		works = v.views().Works
		require.Len(t, works, 1)
		assert.Empty(t, works[0].Name)
		assert.Zero(t, works[0].Steps)
	})
}

func TestOpen_NothingMoreIsSentOnceItMayNotBe(t *testing.T) {
	for name, one := range map[string]struct {
		kind format.Kind
		end  func(t *testing.T, a *pc, v *viewer)
	}{
		"removed":    {format.KindPhone, func(t *testing.T, a *pc, v *viewer) { require.NoError(t, a.Remove(t.Context(), v.ID())) }},
		"turned off": {format.KindPhone, func(t *testing.T, a *pc, v *viewer) { require.NoError(t, a.TurnOff(t.Context())) }},
		"web off":    {format.KindBrowser, func(t *testing.T, a *pc, v *viewer) { require.NoError(t, a.ServeWeb(t.Context(), false)) }},
		"hidden":     {format.KindPhone, func(t *testing.T, a *pc, v *viewer) { a.hub.hide("mira", true) }},
		"hidden and shown again": {format.KindPhone, func(t *testing.T, a *pc, v *viewer) {
			a.hub.hide("mira", true)
			v.of("Noah")
			a.hub.hide("mira", false)
			v.of("Mira")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			with(t, one.kind, func(t *testing.T, g *garam, a *pc, v *viewer) {
				if one.kind == format.KindBrowser {
					require.NoError(t, a.ServeWeb(t.Context(), true))
				}
				a.hub.say("noah", "hello", "hello", false)
				a.hub.say("mira", "ask", "build it", true)
				_, chat := v.of("Mira")
				require.NotEmpty(t, v.asks(format.SayViewOpen, format.ViewGetData{}))
				require.Len(t, v.asks(format.SayChatOpen, format.ChatGetData{Chat: chat}), 1)

				one.end(t, a, v)
				synctest.Wait()
				v.hears()
				a.hub.say("mira", "secret", "SECRET", false)
				time.Sleep(time.Second)
				synctest.Wait()
				g.mu.Lock()
				sent := g.sent[v.read:]
				g.mu.Unlock()
				for _, e := range sent {
					head, err := format.ReadHead(e)
					require.NoError(t, err)
					if head.To != v.ID() {
						continue
					}
					for _, w := range v.hears() {
						// A bot that is shown again is in the list again.
						if name != "hidden and shown again" {
							assert.NotContains(t, string(w.Data), "SECRET", w.Name)
						}
						assert.NotEqual(t, format.SayChatPage, w.Name)
					}
					break
				}
			})
		})
	}
}

// What a device has the daemon asked is given up on, so that a daemon
// that does not answer holds up no removal.
func TestSteps_AndStopAreAskedForAtMostTenSeconds(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "ask", "build it", true)
		a.hub.work(remote.Work{Message: "ask", Bot: "mira", State: remote.WorkRunning})
		_, chat := v.of("Mira")
		v.asks(format.SayChatOpen, format.ChatGetData{Chat: chat})
		v.stepsOf(format.StepsGetData{Work: "ask"})
		v.asks(format.SayWorkStop, format.WorkStopData{Work: "ask"})
		require.Len(t, a.hub.bounds, 2)
		for _, left := range a.hub.bounds {
			assert.Positive(t, left)
			assert.LessOrEqual(t, left, 10*time.Second)
		}
	})
}

func TestStop_OneThatMayBeTakenForOverAMinuteIsRefused(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "ask", "build it", true)
		a.hub.work(remote.Work{Message: "ask", Bot: "mira", State: remote.WorkRunning})
		_, chat := v.of("Mira")
		v.page(format.ChatGetData{Chat: chat})
		v.lasts = time.Minute + time.Second
		assert.Equal(t, format.ReasonWord, v.refused(format.SayWorkStop, format.WorkStopData{Work: "ask"}))
		assert.Empty(t, a.hub.stopped)
	})
}

func TestPage_GivesAtMostFiftyWorks(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		for i := range 51 {
			id := strconv.Itoa(i)
			a.hub.say("mira", id, "go", true)
			a.hub.work(remote.Work{Message: id, Bot: "mira", State: remote.WorkRunning})
		}
		_, chat := v.of("Mira")
		first := v.page(format.ChatGetData{Chat: chat})
		v.page(format.ChatGetData{Chat: chat, Before: &first.Items[0].Place})
		assert.Len(t, v.page(format.ChatGetData{Chat: chat}).Works, 50)
	})
}
