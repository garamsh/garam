package enginechange_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/enginechange"
)

const (
	claude = "claude-code"
	codex  = "codex"
	adam   = enginechange.Body
	space  = "w-mira"
)

var mira = enginechange.Bot{Namespace: "team-a", Name: "mira", UID: "mira-uid"}

// place is a workspace with what is kept on it, the Bot as the API server holds it, and its body.
type place struct {
	t       *testing.T
	now     time.Time
	text    string
	gone    bool
	live    enginechange.Live
	said    []string
	body    bool
	failing error
	service *enginechange.Service
}

func newPlace(t *testing.T, declared string) *place {
	t.Helper()
	p := &place{t: t, now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), live: enginechange.Live{Engine: declared, Generation: 1, Observed: 1}}
	p.restart()

	return p
}

// restart is the connector started again.
func (p *place) restart() {
	var err error
	p.service, err = enginechange.New(enginechange.Config{Records: p, Words: p, Bodies: p, Now: func() time.Time { return p.now }})
	require.NoError(p.t, err)
}

func (p *place) Record(context.Context, string) (string, bool, error) { return p.text, !p.gone, nil }

func (p *place) SetRecord(_ context.Context, _, was, text string) error {
	if p.failing != nil {
		return p.failing
	}
	require.Equal(p.t, p.text, was)
	p.text = text

	return nil
}

func (p *place) Live(context.Context, enginechange.Bot) (enginechange.Live, error) {
	return p.live, nil
}

func (p *place) SetWord(_ context.Context, _ enginechange.Bot, _ enginechange.Live, engine string) error {
	p.said = append(p.said, engine)
	p.live.Word, p.live.WordAt = engine, p.live.Generation

	return nil
}

func (p *place) DeleteBody(context.Context, string) error {
	p.body = false

	return nil
}

// declare has the Bot declare engine, and its manager read that where read is set.
func (p *place) declare(engine string, read bool) {
	p.live.Engine = engine
	p.live.Generation++
	if read {
		p.live.Observed = p.live.Generation
	}
}

// by is a call of process on engine.
func (p *place) by(process, engine string) enginechange.Call {
	return enginechange.Call{Workspace: space, Bot: mira, Process: process, Engine: engine, Declared: p.live.Engine}
}

// run has process begin and end a run.
func (p *place) run(process, engine, run string) {
	p.t.Helper()
	require.NoError(p.t, p.service.Open(p.t.Context(), p.by(process, engine), "way-of-"+run, run))
	require.NoError(p.t, p.service.Ended(p.t.Context(), p.by(process, engine), "way-of-"+run))
}

// settle runs the pass over the bots.
func (p *place) settle() {
	p.t.Helper()
	require.NoError(p.t, p.service.Settle(p.t.Context(), space, mira, p.live.Engine, p.live.Word != ""))
}

// settled is a place whose bot runs on engine with nothing left of before.
func settled(t *testing.T, engine string) *place {
	t.Helper()
	p := newPlace(t, engine)
	require.NoError(t, p.service.Called(t.Context(), p.by("one", engine)))
	p.now = p.now.Add(time.Minute)
	for _, run := range []string{"x", "y", "z"} {
		p.run("one", engine, run)
	}

	return p
}

func TestOpen_GivesTheWordAsItRefusesTheFirstWayOnceNothingOfBeforeIsLeft(t *testing.T) {
	p := newPlace(t, claude)
	require.NoError(t, p.service.Called(t.Context(), p.by("one", claude)))
	p.declare(adam, false)
	p.now = p.now.Add(59 * time.Second)
	p.run("one", claude, "a")
	p.now = p.now.Add(time.Second)
	p.run("one", claude, "b")
	p.run("one", claude, "c")
	assert.Empty(t, p.said, "the first run began within a minute of the start, and shows nothing")

	require.ErrorIs(t, p.service.Open(t.Context(), p.by("one", claude), "way-of-d", "d"), enginechange.ErrWait)

	assert.Equal(t, []string{adam}, p.said)
	require.ErrorIs(t, p.service.Open(t.Context(), p.by("one", claude), "way-of-d2", "d"), enginechange.ErrWait)
	assert.Equal(t, []string{adam}, p.said, "the word stands")
	require.ErrorIs(t, p.service.Loose(t.Context(), p.by("one", claude)), enginechange.ErrWait)
	p.restart()
	require.ErrorIs(t, p.service.Open(t.Context(), p.by("one", claude), "way-of-d3", "d"), enginechange.ErrWait)
}

func TestOpen_LetsOneRunMoreGoFirstForEachStartOfTheProcess(t *testing.T) {
	p := settled(t, claude)
	p.declare(adam, false)
	for _, process := range []string{"two", "three"} {
		require.NoError(t, p.service.Called(t.Context(), p.by(process, claude)))
	}
	p.now = p.now.Add(time.Minute)
	for _, run := range []string{"c", "d", "e"} {
		p.run("three", claude, run)
	}

	require.ErrorIs(t, p.service.Open(t.Context(), p.by("three", claude), "way-of-f", "f"), enginechange.ErrWait)
}

func TestOpen_CountsNoRunThatItsProcessDiedIn(t *testing.T) {
	p := newPlace(t, claude)
	require.NoError(t, p.service.Called(t.Context(), p.by("one", claude)))
	p.declare(adam, false)
	p.now = p.now.Add(time.Minute)
	require.NoError(t, p.service.Open(t.Context(), p.by("one", claude), "way-of-a", "a"))
	require.NoError(t, p.service.Ended(t.Context(), p.by("two", claude), ""))
	p.now = p.now.Add(time.Minute)
	for _, run := range []string{"b", "c", "d"} {
		p.run("two", claude, run)
	}

	require.ErrorIs(t, p.service.Open(t.Context(), p.by("two", claude), "way-of-e", "e"), enginechange.ErrWait)
}

func TestOpen_GoesOnWithTheRunInHandAlsoUnderAnotherNameOfItsWay(t *testing.T) {
	p := settled(t, claude)
	call := p.by("one", claude)
	require.NoError(t, p.service.Open(t.Context(), call, "way-1", "c"))
	p.declare(adam, false)
	p.restart()
	call.Declared = adam

	require.NoError(t, p.service.Open(t.Context(), call, "way-1", "c"), "its way is renewed at a connector that started again")
	require.NoError(t, p.service.Ended(t.Context(), call, "way-1"))
	require.NoError(t, p.service.Open(t.Context(), call, "way-2", "c"), "the same run")
	require.NoError(t, p.service.Ended(t.Context(), call, "way-1"), "one that is not in hand")
	require.NoError(t, p.service.Open(t.Context(), call, "way-2", ""), "the way in hand")
	require.NoError(t, p.service.Ended(t.Context(), call, ""))

	require.ErrorIs(t, p.service.Open(t.Context(), call, "way-3", "d"), enginechange.ErrWait)
}

func TestOpen_TakesTwoRunsWithoutANameForTwo(t *testing.T) {
	p := settled(t, claude)
	require.NoError(t, p.service.Open(t.Context(), p.by("one", claude), "way-1", ""))
	require.NoError(t, p.service.Ended(t.Context(), p.by("one", claude), "way-1"))
	p.declare(adam, false)

	require.ErrorIs(t, p.service.Open(t.Context(), p.by("one", claude), "way-2", ""), enginechange.ErrWait)
}

func TestOpen_CountsNoRunWithoutANameAmongThoseThatShowThatNothingIsLeft(t *testing.T) {
	p := newPlace(t, claude)
	require.NoError(t, p.service.Called(t.Context(), p.by("one", claude)))
	p.declare(adam, false)
	p.now = p.now.Add(time.Hour)
	for _, way := range []string{"1", "2", "3", "4"} {
		require.NoError(t, p.service.Open(t.Context(), p.by("one", claude), way, ""))
		require.NoError(t, p.service.Ended(t.Context(), p.by("one", claude), way))
	}
	assert.Empty(t, p.said)
}

func TestOpen_WaitsForNothingWhereNeitherEngineIsTheBody(t *testing.T) {
	p := settled(t, claude)
	p.declare(codex, true)

	p.run("one", claude, "c")
	p.run("two", codex, "d")
	p.settle()

	assert.Empty(t, p.said)
}

func TestOpen_OpensNoWayWhoseRunIsNotKept(t *testing.T) {
	p := settled(t, claude)
	p.failing = errors.New("the API server does not answer")
	require.ErrorIs(t, p.service.Open(t.Context(), p.by("one", claude), "way-1", "c"), p.failing)
	require.ErrorIs(t, p.service.Called(t.Context(), p.by("two", claude)), p.failing, "a start is not served unkept")

	p.failing = nil
	p.gone = true
	require.NoError(t, p.service.Called(t.Context(), p.by("two", claude)), "its workspace is not made yet")
	require.Error(t, p.service.Open(t.Context(), p.by("two", claude), "way-1", "c"))
}

// moved is a bot that has changed from one engine to another, whose new process has called.
func moved(t *testing.T, from, to string) *place {
	t.Helper()
	p := settled(t, from)
	p.body = from == adam
	p.declare(to, false)
	require.ErrorIs(t, p.service.Open(t.Context(), p.by("one", from), "way-of-c", "c"), enginechange.ErrWait)
	p.live.Observed = p.live.Generation
	require.NoError(t, p.service.Called(t.Context(), p.by("two", to)))

	return p
}

func TestCalled_ByTheNewProcessEndsTheChange(t *testing.T) {
	p := moved(t, adam, claude)

	assert.Empty(t, p.live.Word, "the word is taken back")
	assert.True(t, p.body)
	p.settle()
	assert.False(t, p.body, "the body goes once the new process has called")
	p.run("two", claude, "c")
}

func TestSettle_LeavesAnEngineThatWasGivenNoRunAtOnce(t *testing.T) {
	p := moved(t, claude, adam)
	require.NoError(t, p.service.Called(t.Context(), p.by("three", adam)), "it started again")
	p.declare(claude, false)

	p.settle()

	assert.Equal(t, []string{adam, "", claude}, p.said)
	require.ErrorIs(t, p.service.Open(t.Context(), p.by("three", adam), "way-of-c", "c"), enginechange.ErrWait)
}

func TestSettle_KeepsAnEngineThatMayHaveHadARunThatOpensNoWay(t *testing.T) {
	p := moved(t, claude, adam)
	require.NoError(t, p.service.Loose(t.Context(), p.by("two", adam)))
	p.declare(claude, false)

	p.settle()

	assert.Equal(t, []string{adam, ""}, p.said)
}

func TestSettle_TakesTheWordBackAndOpensWaysOnceTheManagerHasReadTheDeclaration(t *testing.T) {
	p := settled(t, claude)
	p.declare(adam, false)
	require.ErrorIs(t, p.service.Open(t.Context(), p.by("one", claude), "way-of-c", "c"), enginechange.ErrWait)
	p.declare(claude, false)

	p.settle()
	assert.Empty(t, p.live.Word)
	require.ErrorIs(t, p.service.Open(t.Context(), p.by("one", claude), "way-of-c", "c"), enginechange.ErrWait,
		"the manager may still act on the word")

	p.live.Observed = p.live.Generation
	p.run("one", claude, "c")
}

func TestSettle_GivesTheWordAgainForADeclarationThatChangedOtherwise(t *testing.T) {
	p := settled(t, claude)
	p.declare(adam, false)
	require.ErrorIs(t, p.service.Open(t.Context(), p.by("one", claude), "way-of-c", "c"), enginechange.ErrWait)
	p.declare(adam, false)

	p.settle()

	assert.Equal(t, p.live.Generation, p.live.WordAt)
}

func TestSettle_DeletesWhatIsLeftOfABodyBeforeTheWordForAnother(t *testing.T) {
	p := moved(t, adam, claude)
	p.declare(adam, false)

	p.settle()

	assert.False(t, p.body)
	assert.Equal(t, adam, p.live.Word)
}

func TestSettle_TakesAWordBackThatNothingIsKeptOf(t *testing.T) {
	p := settled(t, claude)
	p.live.Word = adam
	p.settle()
	assert.Empty(t, p.live.Word)

	p = newPlace(t, claude)
	p.live.Word = adam
	require.NoError(t, p.service.Called(t.Context(), p.by("one", claude)))
	assert.Empty(t, p.live.Word, "its record is gone with a workspace made again")
}

func TestCalled_OnAnotherEngineWithoutAWordCountsAsAnyStart(t *testing.T) {
	p := settled(t, claude)
	p.declare(adam, true)
	require.NoError(t, p.service.Called(t.Context(), p.by("two", adam)))
	p.declare(claude, false)

	p.run("two", adam, "c")

	assert.Empty(t, p.said, "a turn of before may be left")
}
