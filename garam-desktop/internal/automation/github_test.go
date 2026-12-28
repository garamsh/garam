package automation_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/githubwait"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
)

// github is what GitHub answers of one event.
type github struct {
	state string
	ended time.Time
	err   error
	asked []githubwait.Target
	lasts []githubwait.Reading
	// during runs once, while GitHub is being asked.
	during func()
}

func (g *github) Look(
	_ context.Context, _ string, target githubwait.Target, last githubwait.Reading,
) (githubwait.Reading, error) {
	g.asked = append(g.asked, target)
	g.lasts = append(g.lasts, last)
	got := githubwait.Reading{State: g.state, Ended: g.ended}
	if during := g.during; during != nil {
		g.during = nil
		during()
	}
	return got, g.err
}

func merged(on bool) automation.Draft {
	return automation.Draft{
		Spec: automation.Spec{
			Bot: "mira", On: on, GitHub: &automation.GitHubEvent{Repository: "o/r", PullRequest: 7},
		},
		Instruction: "compare the screens",
	}
}

func watching(t *testing.T) (*hub, *github, automation.Resource) {
	t.Helper()
	h, g := newHub(t), &github{state: "open"}
	h.Watch(g)
	a, err := h.Create(context.Background(), merged(true))
	require.NoError(t, err)
	return h, g, a
}

func (h *hub) get(id string) automation.Resource {
	h.t.Helper()
	r, err := h.Get(context.Background(), id)
	require.NoError(h.t, err)
	return r
}

func TestGitHub_FiresOnceWhenTheEventHappensAndTurnsOff(t *testing.T) {
	h, g, a := watching(t)
	assert.Equal(t, automation.DefaultDays, a.Spec.GitHub.Days)
	require.NotNil(t, a.Status.Until)
	assert.Equal(t, start.Add(7*24*time.Hour), *a.Status.Until)
	assert.Zero(t, h.fireAt(start.Add(time.Minute)), "nothing has happened")

	g.state = "merged"
	assert.Equal(t, 1, h.fireAt(start.Add(2*time.Minute)))
	assert.Zero(t, h.fireAt(start.Add(3*time.Minute)), "once")

	sent := h.sender.sent[0]
	assert.Equal(t, a.ID, sent.Automation)
	assert.Equal(t, "compare the screens", sent.Body)
	got := h.get(a.ID)
	assert.False(t, got.Spec.On)
	assert.NotNil(t, got.Status.LastFiredAt)
	assert.Empty(t, got.Status.Error)
}

func TestGitHub_FiresForABotOnALogin(t *testing.T) {
	h, g, _ := watching(t)
	h.engines.apiKey["mira"] = false
	g.state = "closed"

	assert.Equal(t, 1, h.fireAt(start.Add(time.Minute)))
}

func TestGitHub_EndsWithoutFiring(t *testing.T) {
	for name, test := range map[string]struct {
		err    error
		after  time.Duration
		reason string
	}{
		"its time passed":     {after: 7 * 24 * time.Hour, reason: automation.ReasonExpired},
		"connector taken":     {err: githubwait.ErrUngiven, after: time.Minute, reason: automation.ReasonUngiven},
		"no longer readable":  {err: githubwait.ErrUnreadable, after: time.Minute, reason: automation.ReasonUnreadable},
		"unanswered too long": {err: githubwait.ErrLater, after: 9 * 24 * time.Hour, reason: automation.ReasonExpired},
	} {
		t.Run(name, func(t *testing.T) {
			h, g, a := watching(t)
			g.err = test.err

			assert.Zero(t, h.fireAt(start.Add(test.after)))

			got := h.get(a.ID)
			assert.False(t, got.Spec.On)
			assert.Equal(t, test.reason, got.Status.Error)
		})
	}
}

func TestGitHub_AsksAgainLaterWhereGitHubDidNotAnswer(t *testing.T) {
	h, g, a := watching(t)
	g.err = githubwait.ErrLater

	assert.Zero(t, h.fireAt(start.Add(7*24*time.Hour+time.Hour)))

	assert.True(t, h.get(a.ID).Spec.On)
}

func TestGitHub_WhatHappenedBeforeItsTimeFiresWhenReadAfter(t *testing.T) {
	h, g, _ := watching(t)
	g.state, g.ended = "merged", start.Add(6*24*time.Hour)

	assert.Equal(t, 1, h.fireAt(start.Add(20*24*time.Hour)), "however late the app looks")
}

func TestGitHub_WhatHappenedAfterItsTimeDoesNotFire(t *testing.T) {
	for name, state := range map[string]string{"a pull request": "merged", "a CI run": "finished"} {
		t.Run(name, func(t *testing.T) {
			h, g, a := watching(t)
			g.state, g.ended = state, start.Add(7*24*time.Hour+time.Second)

			assert.Zero(t, h.fireAt(start.Add(8*24*time.Hour)))

			got := h.get(a.ID)
			assert.False(t, got.Spec.On)
			assert.Equal(t, automation.ReasonExpired, got.Status.Error)
		})
	}
}

func TestGitHub_StaysOnUntilItsBotCanBeStarted(t *testing.T) {
	h, g, a := watching(t)
	g.state = "merged"
	// The app is up before the daemon, so no sign-in is read.
	h.engines.err = errors.New("no daemon")
	require.Error(t, h.FireGitHub(context.Background()))
	assert.True(t, h.get(a.ID).Spec.On)

	// The bot has yet to start on the key it was given.
	h.engines.err, h.engines.apiKey["mira"], h.engines.given = nil, false, map[string]bool{"mira": true}
	assert.Zero(t, h.fireAt(start.Add(time.Minute)))
	assert.True(t, h.get(a.ID).Spec.On)

	h.engines.apiKey["mira"] = true
	assert.Equal(t, 1, h.fireAt(start.Add(2*time.Minute)))
}

func TestGitHub_AStartCutShortSaysSoAndIsNotStartedAgain(t *testing.T) {
	h, g, a := watching(t)
	g.state = "merged"
	var meanwhile automation.Resource
	h.sender.during = func() { meanwhile = h.get(a.ID) }

	assert.Equal(t, 1, h.fireAt(start.Add(time.Minute)))

	assert.False(t, meanwhile.Spec.On)
	assert.Equal(t, automation.ReasonInterrupted, meanwhile.Status.Error, "what an app that ended here leaves")
	assert.Empty(t, h.get(a.ID).Status.Error)
}

func TestGitHub_WhatChangedWhileGitHubWasAskedStandsInTheWay(t *testing.T) {
	ctx := context.Background()
	t.Run("turned off", func(t *testing.T) {
		h, g, a := watching(t)
		g.state = "merged"
		g.during = func() {
			g.state = "open"
			_, err := h.Change(ctx, a.ID, merged(false))
			require.NoError(t, err)
		}

		assert.Zero(t, h.fireAt(start.Add(time.Minute)))
	})
	t.Run("another process first", func(t *testing.T) {
		h, g, _ := watching(t)
		g.state = "merged"
		g.during = func() { require.NoError(t, h.FireGitHub(ctx)) }

		assert.Equal(t, 1, h.fireAt(start.Add(time.Minute)))
	})
}

func TestGitHub_AnotherTargetOrBotIsReadAnew(t *testing.T) {
	ctx := context.Background()
	for name, change := range map[string]func(*automation.Draft){
		"target": func(d *automation.Draft) { d.Spec.GitHub.PullRequest = 8 },
		"bot":    func(d *automation.Draft) { d.Spec.Bot = "noor" },
	} {
		t.Run(name, func(t *testing.T) {
			h, g, a := watching(t)
			require.NoError(t, sqlite.New(h.db).Add(ctx, participant.Participant{
				ID: "noor", Kind: participant.KindBot, Name: "noor",
			}))
			h.clock.now = start.Add(time.Hour)
			d := merged(true)
			change(&d)

			got, err := h.Change(ctx, a.ID, d)

			require.NoError(t, err)
			assert.Len(t, g.asked, 2)
			require.NotNil(t, got.Status.Until)
			assert.Equal(t, start.Add(time.Hour+7*24*time.Hour), *got.Status.Until)
		})
	}
}

func TestGitHub_TheLastAnswerOutlivesTheApp(t *testing.T) {
	h, g, _ := watching(t)
	g.state = "running"
	require.Zero(t, h.fireAt(start.Add(time.Minute)))

	h.open()
	h.Watch(g)
	require.Zero(t, h.fireAt(start.Add(2*time.Minute)))

	assert.Equal(t, "running", g.lasts[len(g.lasts)-1].State)
}

func TestGitHub_StaysOnWhileTheStopSwitchHoldsIt(t *testing.T) {
	h, g, a := watching(t)
	g.state = "merged"
	// The switch was turned on between Fire's read of it and the send.
	h.sender.refuses = true

	assert.Zero(t, h.fireAt(start.Add(time.Minute)))
	assert.True(t, h.get(a.ID).Spec.On)

	h.sender.refuses, h.sender.held = false, message.StopSwitch{On: true}
	asked := len(g.asked)
	assert.Zero(t, h.fireAt(start.Add(2*time.Minute)))
	assert.Len(t, g.asked, asked, "nothing is asked while stopped")

	h.sender.held = message.StopSwitch{}
	assert.Equal(t, 1, h.fireAt(start.Add(3*time.Minute)))
}

func TestGitHub_CreateRefusesWhatItCannotWaitFor(t *testing.T) {
	ctx := context.Background()
	h := newHub(t)
	_, err := h.Create(ctx, merged(true))
	require.ErrorIs(t, err, automation.ErrNoGitHub)

	g := &github{state: "merged"}
	h.Watch(g)
	_, err = h.Create(ctx, merged(true))
	require.ErrorIs(t, err, automation.ErrGitHubDone)

	g.state, g.err = "", githubwait.ErrUngiven
	_, err = h.Create(ctx, merged(true))
	require.ErrorIs(t, err, githubwait.ErrUngiven)

	g.err = nil
	far := merged(true)
	far.Spec.GitHub.Days = automation.MaxDays + 1
	_, err = h.Create(ctx, far)
	require.Error(t, err)
	all, err := h.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestGitHub_AnAutomationStartsOneWayAlone(t *testing.T) {
	ctx := context.Background()
	h := newHub(t)
	h.Watch(&github{state: "open"})
	both := merged(true)
	both.Spec.Schedule = &automation.Schedule{Every: automation.EveryDay, At: "09:00"}
	_, err := h.Create(ctx, both)
	require.ErrorIs(t, err, automation.ErrSchedule)

	both = merged(true)
	both.Spec.Webhook = true
	_, err = h.Create(ctx, both)
	require.ErrorIs(t, err, automation.ErrSchedule)
}

func TestGitHub_TurnedOnAgainItWaitsAnew(t *testing.T) {
	ctx := context.Background()
	h, g, a := watching(t)
	require.Zero(t, h.fireAt(start.Add(8*24*time.Hour)))

	g.state = "merged"
	_, err := h.Change(ctx, a.ID, merged(true))
	require.ErrorIs(t, err, automation.ErrGitHubDone, "it has happened meanwhile")

	g.state = "open"
	got, err := h.Change(ctx, a.ID, merged(true))
	require.NoError(t, err)
	assert.Empty(t, got.Status.Error)
	require.NotNil(t, got.Status.Until)
	assert.Equal(t, h.clock.now.Add(7*24*time.Hour), *got.Status.Until)
}

func TestGitHub_AnUnknownFailureIsReportedAndLeavesItOn(t *testing.T) {
	h, g, a := watching(t)
	g.err = errors.New("keyring")

	require.Error(t, h.FireGitHub(context.Background()))

	assert.True(t, h.get(a.ID).Spec.On)
}
