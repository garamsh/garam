package localauth

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// standIn is a question that answers code once answers is closed.
type standIn struct {
	code               int
	answers            chan struct{}
	canceled, released int
}

func (s *standIn) wait(d time.Duration) (int, bool) {
	select {
	case <-s.answers:
		return s.code, true
	case <-time.After(d):
		return 0, false
	}
}

func (s *standIn) cancel()  { s.canceled++ }
func (s *standIn) release() { s.released++ }

func answering(code int) *standIn {
	s := &standIn{code: code, answers: make(chan struct{})}
	close(s.answers)
	return s
}

// over is a Confirmer whose every question is q, with what it was
// asked.
func over(q *standIn) (*Confirmer, *[]string) {
	var reasons []string
	c := newConfirmer(func(reason string) question {
		reasons = append(reasons, reason)
		return q
	}, func(context.Context) string { return "en" })
	c.uid = func() int { return 501 }
	return c, &reasons
}

var turnOn = remote.Act{Kind: remote.ActTurnOn}

func TestConfirm_PassesOnceThePersonConfirmed(t *testing.T) {
	q := answering(codeConfirmed)
	c, reasons := over(q)

	require.NoError(t, c.Confirm(t.Context(), turnOn))

	assert.Equal(t, []string{"let your other devices use this Mac"}, *reasons)
	assert.Equal(t, 1, q.released)
}

// A locked Mac answers with the system's cancel or that nobody can be
// asked, and neither confirms.
func TestConfirm_RefusesEveryOtherAnswer(t *testing.T) {
	for code, want := range map[int]error{
		codeAuthenticationFailed: remote.ErrNotAsked,
		codeUserCancel:           remote.ErrNotConfirmed,
		codeUserFallback:         remote.ErrNotConfirmed,
		codeAppCancel:            remote.ErrNotConfirmed,
		codeSystemCancel:         remote.ErrNotAsked,
		codeNotInteractive:       remote.ErrNotAsked,
		codePasscodeNotSet:       remote.ErrCannotConfirm,
		-8:                       remote.ErrNotAsked,
		-9999:                    remote.ErrNotAsked,
		1:                        remote.ErrNotAsked,
	} {
		c, _ := over(answering(code))

		assert.ErrorIs(t, c.Confirm(t.Context(), turnOn), want, "code %d", code)
	}
}

func TestConfirm_RefusesAnAppRunAsTheAdministratorWithoutAsking(t *testing.T) {
	c, reasons := over(answering(codeConfirmed))
	c.uid = func() int { return 0 }

	assert.ErrorIs(t, c.Confirm(t.Context(), turnOn), remote.ErrAsAdministrator)
	assert.Empty(t, *reasons)
}

func TestConfirm_TakesAQuestionNobodyAnswersOffTheScreenWithTheStep(t *testing.T) {
	q := &standIn{answers: make(chan struct{})}
	c, _ := over(q)
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	err := c.Confirm(ctx, turnOn)

	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.True(t, errorx.IsKind(err, errorx.KindCanceled))
	assert.Equal(t, []int{1, 1}, []int{q.canceled, q.released})
}

func TestConfirm_AnAnswerAfterTheStepEndedConfirmsNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	q := answering(codeConfirmed)
	c := newConfirmer(func(string) question {
		cancel()
		return q
	}, func(context.Context) string { return "en" })
	c.uid = func() int { return 501 }

	assert.ErrorIs(t, c.Confirm(ctx, turnOn), context.Canceled)
}

func TestConfirm_AsksOneQuestionAtATime(t *testing.T) {
	q := &standIn{answers: make(chan struct{})}
	shown := make(chan struct{}, 2)
	c := newConfirmer(func(string) question {
		shown <- struct{}{}
		return q
	}, func(context.Context) string { return "en" })
	c.uid = func() int { return 501 }
	first := make(chan error, 1)
	go func() { first <- c.Confirm(t.Context(), turnOn) }()
	<-shown
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	err := c.Confirm(ctx, turnOn)

	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Empty(t, shown, "no second question while one is up")
	close(q.answers)
	require.NoError(t, <-first)
}

func TestWords_SayWhatEachActIs(t *testing.T) {
	kinds := []remote.ActKind{
		remote.ActTurnOn, remote.ActAnew, remote.ActJoin, remote.ActLeave,
		remote.ActAdd, remote.ActRemove, remote.ActGoOn, remote.ActForget, "another",
	}
	for _, language := range []string{"en", "ko"} {
		said := map[string]bool{}
		for _, kind := range kinds {
			act := remote.Act{Kind: kind, Devices: []format.Device{{Name: "Phone"}}}
			got := words(language, act)

			assert.NotEmpty(t, got, "%s %s", language, kind)
			assert.False(t, said[got], "%s %s says what another act does", language, kind)
			said[got] = true
			if kind == remote.ActAdd || kind == remote.ActRemove {
				assert.Contains(t, got, "Phone")
			}
		}
	}
}
