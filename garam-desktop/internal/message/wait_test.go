package message_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

func after(d time.Duration) message.When { return message.When{After: d} }

func TestAddWait_WakesTheBotOnceWhenItsTimeComes(t *testing.T) {
	h, start := working(t)
	// The owner's word of who may wake a bot is of other bots.
	require.NoError(t, h.SetWakesFromBots(t.Context(), "mira", false))
	wait, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)
	held, err := h.Waits(t.Context(), "mira", start.ID)
	require.NoError(t, err)
	assert.Equal(t, []message.Wait{wait}, held)
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)
	assert.Empty(t, h.wakes(t, "mira"), "not before its time")

	h.later = time.Hour + time.Minute
	h.deliver(t)
	h.deliver(t)

	wakes := h.wakes(t, "mira")
	require.Len(t, wakes, 1)
	assert.Equal(t, "[From garam, not the owner] The time you waited for has come: "+
		wait.At.Format(time.RFC3339)+".", wakes[0].Body)
	assert.Equal(t, &message.Woke{Waits: 1, Names: []string{}}, wakes[0].Woke)
	assert.Equal(t, start.Chain, wakes[0].Chain)
	assert.Equal(t, start.Depth+1, wakes[0].Depth, "one step deeper than the turn that made it")

	h.end(t, "mira", wakes[0].ID, v1alpha1.OutcomeDone)
	h.later = 3 * time.Hour
	h.deliver(t)
	assert.Len(t, h.wakes(t, "mira"), 1, "once")
}

func TestAddWait_RefusesWhatItCannotKeep(t *testing.T) {
	cases := []struct {
		name string
		set  func(t *testing.T, h *hub, start message.Message)
		when message.When
	}{
		{name: "a time under a minute ahead", when: after(time.Minute - time.Second)},
		{name: "a time past 30 days", when: after(message.MaxWait + time.Second)},
		{name: "a time that has gone", when: message.When{At: time.Unix(0, 0)}},
		{name: "a bot that is not woken", when: after(time.Hour),
			set: func(_ *testing.T, h *hub, _ message.Message) { h.unwakeable = map[string]bool{"mira": true} }},
		{name: "a turn that read outside content", when: after(time.Hour),
			set: func(t *testing.T, h *hub, start message.Message) {
				require.NoError(t, h.MarkTurn(t.Context(), "mira", start.ID, message.MarkOutside))
			}},
		{name: "more than a bot holds", when: after(time.Hour),
			set: func(t *testing.T, h *hub, start message.Message) {
				for range message.WaitsHeld {
					_, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
					require.NoError(t, err)
				}
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, start := working(t)
			if tc.set != nil {
				tc.set(t, h, start)
			}
			before, err := h.Waits(t.Context(), "mira", start.ID)
			require.NoError(t, err)

			_, err = h.AddWait(t.Context(), "mira", start.ID, tc.when)

			require.Error(t, err)
			held, err := h.Waits(t.Context(), "mira", start.ID)
			require.NoError(t, err)
			assert.Len(t, held, len(before))
		})
	}
}

func TestCancelWait_DropsTheBotsOwnAlone(t *testing.T) {
	h, start := working(t)
	wait, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)
	noor, err := h.ask(t, "noor", "start")
	require.NoError(t, err)
	h.deliver(t)

	require.Error(t, h.CancelWait(t.Context(), "noor", noor.ID, wait.ID), "another bot's")
	require.NoError(t, h.CancelWait(t.Context(), "mira", start.ID, wait.ID))

	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)
	h.later = 2 * time.Hour
	h.deliver(t)
	assert.Empty(t, h.wakes(t, "mira"))
}

func TestDeliver_AWaitOfABotNoLongerWokenWakesNobody(t *testing.T) {
	h, start := working(t)
	_, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)
	h.unwakeable = map[string]bool{"mira": true}

	h.later = 2 * time.Hour
	h.deliver(t)

	assert.Empty(t, h.wakes(t, "mira"))
}

// A wait is good for the isolation its bot made it under (ADR-0451).
func TestDeliver_AWaitMadeUnderAnotherIsolationIsDropped(t *testing.T) {
	h, start := working(t)
	h.switched = map[string]string{"mira": "first"}
	_, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)

	h.deliver(t)
	held, err := h.HeldWaits(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1, "not switched")

	h.switched["mira"] = "second"
	h.deliver(t)

	held, err = h.HeldWaits(t.Context())
	require.NoError(t, err)
	assert.Empty(t, held, "before its time")
	h.later = 2 * time.Hour
	h.deliver(t)
	wakes := h.wakes(t, "mira")
	require.Len(t, wakes, 1, "the line that says so, and no wake")
	assert.Empty(t, wakes[0].Task, "which gives no task")
}

func TestDeliver_SaysOneLineOfTheWaitsASwitchEnded(t *testing.T) {
	h, start := working(t)
	first, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)
	second, err := h.AddWait(t.Context(), "mira", start.ID, message.When{
		After: 2 * time.Hour, Note: "the bot's own words",
		Watch: &message.Watched{About: "the pull request 7", Data: "{}"},
	})
	require.NoError(t, err)
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)

	h.switched = map[string]string{"mira": "second"}
	h.deliver(t)
	h.deliver(t)

	wakes := h.wakes(t, "mira")
	require.Len(t, wakes, 1)
	assert.Equal(t, "[From garam, not the owner] "+
		"Your wait for the time "+first.At.Format(time.RFC3339)+
		" ended with no wake: how you are isolated was switched. "+
		"Your wait for the pull request 7 ended with no wake: how you are isolated was switched.",
		wakes[0].Body)
	assert.Equal(t, &message.Woke{Switched: []message.SwitchedWait{
		{At: first.At}, {For: "the pull request 7", At: second.At},
	}}, wakes[0].Woke)
}

// Nothing says how a bot stood when it made a wait of before waits held
// that (migration 0111).
func TestDeliver_AWaitOfBeforeIsKeptForAnIsolatedBot(t *testing.T) {
	h, start := working(t)
	wait, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)
	require.NoError(t, h.kept.KeepWaitUnder(t.Context(), "mira", wait.ID, "before"))
	h.switched = map[string]string{"mira": "first"}
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)

	h.deliver(t)
	held, err := h.HeldWaits(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1)
	assert.Equal(t, "first", held[0].Isolation, "judged as any other from here on")

	h.switched["mira"] = "second"
	h.deliver(t)
	held, err = h.HeldWaits(t.Context())
	require.NoError(t, err)
	assert.Empty(t, held)
}

func TestDeliver_AWaitOfBeforeIsDroppedForABotWithoutIsolation(t *testing.T) {
	h, start := working(t)
	wait, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)
	require.NoError(t, h.kept.KeepWaitUnder(t.Context(), "mira", wait.ID, "before"))
	h.unsandboxed = map[string]bool{"mira": true}
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)

	h.later = 2 * time.Hour
	h.deliver(t)

	held, err := h.HeldWaits(t.Context())
	require.NoError(t, err)
	assert.Empty(t, held)
	wakes := h.wakes(t, "mira")
	require.Len(t, wakes, 1)
	assert.Empty(t, wakes[0].Task)
}

func TestDeliver_AsksEachBotsIsolationOnceAndNoneAfterOneUnreached(t *testing.T) {
	cases := []struct {
		name  string
		fails error
		asked int
	}{
		{name: "answered", asked: 2},
		{name: "unreached", fails: message.ErrUnreachable, asked: 1},
		{name: "one bot's not told", fails: message.ErrIsolationUnstated, asked: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, start := working(t)
			noor, err := h.ask(t, "noor", "start")
			require.NoError(t, err)
			h.deliver(t)
			for range 3 {
				_, err = h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
				require.NoError(t, err)
			}
			_, err = h.AddWait(t.Context(), "noor", noor.ID, after(time.Hour))
			require.NoError(t, err)
			asked := 0
			h.isolationIs = func(string) (string, error) { asked++; return "", tc.fails }

			h.deliver(t)

			assert.Equal(t, tc.asked, asked)
			held, err := h.HeldWaits(t.Context())
			require.NoError(t, err)
			assert.Len(t, held, 4)
		})
	}
}

func TestDeliver_HoldsNoLockWhileItAsksABotsIsolation(t *testing.T) {
	h, start := working(t)
	wait, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)
	asked, answer := make(chan struct{}), make(chan struct{})
	var once sync.Once
	h.isolationIs = func(string) (string, error) {
		once.Do(func() { close(asked) })
		<-answer
		return "", nil
	}
	passed := make(chan error, 1)
	go func() {
		_, err := h.Deliver(t.Context())
		passed <- err
	}()
	<-asked

	dropped := make(chan error, 1)
	go func() { dropped <- h.DropWait(t.Context(), "mira", wait.ID) }()

	select {
	case err := <-dropped:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Error("the drop waited for the daemon")
	}
	close(answer)
	require.NoError(t, <-passed)
}

func TestDeliver_AWaitsWakeSwitchedBeforeItIsGivenIsTakenBack(t *testing.T) {
	h, start := working(t)
	_, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)

	// The pass reads it once, and the give once more.
	h.later, h.reads, h.sameFor = 2*time.Hour, 0, 1
	h.deliver(t)
	h.deliver(t)

	wakes := h.wakes(t, "mira")
	require.Len(t, wakes, 1, "the line that says so alone")
	assert.Empty(t, wakes[0].Task)
	require.NotNil(t, wakes[0].Woke)
	assert.Len(t, wakes[0].Woke.Switched, 1)
}

func TestDeliver_AWaitWhoseBotsIsolationCannotBeReadWaits(t *testing.T) {
	h, start := working(t)
	_, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)
	h.noIsolation = true
	_, err = h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.Error(t, err)
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)

	h.later = 2 * time.Hour
	h.deliver(t)
	assert.Empty(t, h.wakes(t, "mira"))

	h.noIsolation = false
	h.deliver(t)
	assert.Len(t, h.wakes(t, "mira"), 1)
}

func TestEndWatch_WakesTheBotWithHowItsWaitEnded(t *testing.T) {
	cases := []struct {
		name, how, line string
		read            bool
	}{
		{name: "changed", how: message.EndChanged, line: "The state of pull request o/r#1 changed."},
		{name: "no longer given", how: message.EndUngiven,
			line: "Your wait for pull request o/r#1 ended: you are no longer given the GitHub connector."},
		{name: "unreadable", how: message.EndUnreadable,
			line: "Your wait for pull request o/r#1 ended: it can no longer be read."},
		{name: "its deadline came, never read",
			line: "Your wait for pull request o/r#1 ended at its time, and garam never read it: read it now."},
		{name: "its deadline came", read: true,
			line: "Your wait for pull request o/r#1 ended at its time. It had not changed when garam last read it, " +
				"at 2027-01-02T03:04:05Z."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, start := working(t)
			wait, err := h.AddWait(t.Context(), "mira", start.ID, message.When{
				After: time.Hour, Watch: &message.Watched{About: "pull request o/r#1", Data: "kept"},
			})
			require.NoError(t, err)
			watches, err := h.Watches(t.Context())
			require.NoError(t, err)
			assert.Equal(t, []message.Watch{{ID: wait.ID, Bot: "mira", Data: "kept"}}, watches)
			require.NoError(t, h.Watching(t.Context(), wait.ID, "read", time.Time{}))
			watches, err = h.Watches(t.Context())
			require.NoError(t, err)
			assert.Equal(t, "read", watches[0].Data)
			if tc.read {
				read := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
				require.NoError(t, h.Watching(t.Context(), wait.ID, "read", read))
				require.NoError(t, h.Watching(t.Context(), wait.ID, "read", time.Time{}), "a failed read keeps it")
			}
			h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)

			if tc.how != "" {
				require.NoError(t, h.EndWatch(t.Context(), wait.ID, tc.how))
			} else {
				h.later = time.Hour + time.Minute
			}
			watches, err = h.Watches(t.Context())
			require.NoError(t, err)
			assert.Empty(t, watches, "nothing left to read")
			h.later += time.Second
			h.deliver(t)

			wakes := h.wakes(t, "mira")
			require.Len(t, wakes, 1)
			assert.Equal(t, "[From garam, not the owner] "+tc.line, wakes[0].Body)
		})
	}
}

func TestAddWait_CarriesWhereTheTurnBeganToItsWake(t *testing.T) {
	h, start := working(t)
	require.NoError(t, h.MarkTurn(t.Context(), "mira", start.ID, message.MarkAway))
	_, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)

	h.later = time.Hour + time.Minute
	h.deliver(t)

	wakes := h.wakes(t, "mira")
	require.Len(t, wakes, 1)
	assert.Equal(t, message.MarkAway, h.marksOf(t, wakes[0].ID))
}

func TestAddWait_KeepsTheBotsNoteForTheOwnerAndSaysNoneOfItInTheWake(t *testing.T) {
	h, start := working(t)
	_, err := h.AddWait(t.Context(), "mira", start.ID,
		message.When{After: time.Hour, Note: strings.Repeat("x", message.NoteRunes+1)})
	require.Error(t, err)

	wait, err := h.AddWait(t.Context(), "mira", start.ID,
		message.When{After: time.Hour, Note: " merge it\n\u202enow "})
	require.NoError(t, err)
	assert.Equal(t, "merge it now", wait.Note)
	held, err := h.HeldWaits(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []message.Wait{wait}, held)
	assert.Equal(t, "mira", held[0].Bot)
	assert.False(t, held[0].Made.IsZero())

	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)
	h.later = time.Hour + time.Minute
	h.deliver(t)
	wakes := h.wakes(t, "mira")
	require.Len(t, wakes, 1)
	assert.NotContains(t, wakes[0].Body, "merge")
}

func TestAddWait_ANoteThatShowsNothingIsNone(t *testing.T) {
	h, start := working(t)
	for _, note := range []string{"\u3164", " \u115f\u2800\uffa0 ", "\u200b\ufe0f"} {
		wait, err := h.AddWait(t.Context(), "mira", start.ID, message.When{After: time.Hour, Note: note})
		require.NoError(t, err)
		assert.Empty(t, wait.Note, "%q", note)
	}
}

func TestDropWait_TheOwnerDropsAWaitWithNoTurn(t *testing.T) {
	h, start := working(t)
	wait, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)

	require.Error(t, h.DropWait(t.Context(), "noor", wait.ID), "not that bot's")
	require.NoError(t, h.DropWait(t.Context(), "mira", wait.ID))

	held, err := h.HeldWaits(t.Context())
	require.NoError(t, err)
	assert.Empty(t, held)
}

// ADR-0451 decision 11: a wait of its own wakes a bot that runs without
// isolation, which no other bot's words do.
func TestAddWait_WakesABotThatRunsWithoutIsolation(t *testing.T) {
	h, start := working(t)
	h.isolated = false
	_, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
	require.NoError(t, err)
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)

	h.later = time.Hour + time.Minute
	h.deliver(t)

	require.Len(t, h.wakes(t, "mira"), 1)
}
