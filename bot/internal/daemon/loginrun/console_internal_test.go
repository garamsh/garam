package loginrun

import (
	"bytes"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/daemon"
)

// consoleEngine stands in for Claude Code: it answers the code with answer, and ends well where its input
// does.
type consoleEngine struct {
	bytes.Buffer
	run    *engineSignIn
	talk   *consoleTalk
	answer string
	end    func(error)
}

func (e *consoleEngine) Write(p []byte) (int, error) {
	e.Buffer.Write(p)
	_, err := e.talk.Write([]byte(e.answer + "\n"))
	return len(p), err
}

func (e *consoleEngine) Close() error {
	e.end(nil)
	return nil
}

func consoleRun(answer string) *consoleEngine {
	e := &consoleEngine{answer: answer}
	run := &engineSignIn{seen: make(chan struct{}), left: make(chan struct{}), done: make(chan struct{})}
	var once sync.Once
	e.end = func(err error) { once.Do(func() { run.err = err; close(run.done) }) }
	run.cancel = func() { e.end(errors.New("ended")) }
	e.run, e.talk = run, &consoleTalk{run: run, to: e}
	run.hand = e.talk.code
	return e
}

func (e *consoleEngine) ended() bool {
	select {
	case <-e.run.done:
		return true
	default:
		return false
	}
}

func say(t *testing.T, talk *consoleTalk, line string) {
	t.Helper()
	_, err := talk.Write([]byte(line + "\n"))
	require.NoError(t, err)
}

const consoleAsked = `{"type":"control_response","response":{"subtype":"success","request_id":"sign-in","response":{"manualUrl":"https://platform.claude.com/oauth/authorize?a=b","automaticUrl":"https://platform.claude.com/other"`

// A Claude Code that does not know the sign-in without an API key ignores what it is asked for and answers
// the address of the one that makes a key.
func TestConsoleTalk_TakesNoAddressOfASignInThatWouldMakeAKey(t *testing.T) {
	for _, answer := range []string{
		consoleAsked + `}}}`,
		consoleAsked + `,"consoleProfile":false}}}`,
		`{"type":"control_response","response":{"subtype":"error","request_id":"sign-in","error":"unknown"}}`,
	} {
		e := consoleRun("")
		say(t, e.talk, answer)
		assert.True(t, e.ended(), answer)
		require.ErrorIs(t, e.run.whyRefused(), daemon.ErrLoginUnsupported)
		assert.Empty(t, e.run.URL())
	}

	e := consoleRun("")
	say(t, e.talk, consoleAsked+`,"consoleProfile":true}}}`)
	assert.False(t, e.ended())
	assert.Equal(t, "https://platform.claude.com/oauth/authorize?a=b", e.run.URL())
}

func TestConsoleTalk_HandsTheCodeAndItsStateAndTellsWhatWasSaidOfThem(t *testing.T) {
	took := consoleRun(`{"type":"control_response","response":{"subtype":"success","request_id":"code"}}`)
	require.NoError(t, took.run.Code("the-code#the-state"), "the session ends by itself")
	assert.JSONEq(t, `{"type":"control_request","request_id":"code","request":{"subtype":"claude_oauth_callback","authorizationCode":"the-code","state":"the-state"}}`, took.String())

	failed := consoleRun(`{"type":"control_response","response":{"subtype":"error","request_id":"code","error":"connect ECONNREFUSED"}}`)
	require.ErrorIs(t, failed.run.Code("the-code#the-state"), errNotCompleted)

	half := consoleRun("")
	require.ErrorIs(t, half.run.Code("half a code"), daemon.ErrCodeRefused)
	assert.Empty(t, half.String(), "it is not handed on")
}
