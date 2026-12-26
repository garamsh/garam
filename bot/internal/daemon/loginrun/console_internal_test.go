package loginrun

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/daemon"
)

type sent struct {
	bytes.Buffer
	closed bool
}

func (s *sent) Close() error {
	s.closed = true
	return nil
}

func consoleRun() (run *engineSignIn, talk *consoleTalk, to *sent, ended *bool) {
	to, ended = &sent{}, new(bool)
	run = &engineSignIn{seen: make(chan struct{}), left: make(chan struct{}), done: make(chan struct{}), cancel: func() { *ended = true }}
	talk = &consoleTalk{run: run, to: to}
	run.hand = talk.code
	return run, talk, to, ended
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
		run, talk, _, ended := consoleRun()
		say(t, talk, answer)
		assert.True(t, *ended, answer)
		require.ErrorIs(t, run.whyRefused(), daemon.ErrLoginUnsupported)
		assert.Empty(t, run.URL())
	}

	run, talk, _, ended := consoleRun()
	say(t, talk, consoleAsked+`,"consoleProfile":true}}}`)
	assert.False(t, *ended)
	assert.Equal(t, "https://platform.claude.com/oauth/authorize?a=b", run.URL())
}

func TestConsoleTalk_HandsTheCodeAndItsStateAndTellsWhatWasSaidOfThem(t *testing.T) {
	run, talk, to, ended := consoleRun()
	require.NoError(t, run.Code("the-code#the-state"))
	assert.JSONEq(t, `{"type":"control_request","request_id":"code","request":{"subtype":"claude_oauth_callback","authorizationCode":"the-code","state":"the-state"}}`, to.String())
	say(t, talk, `{"type":"control_response","response":{"subtype":"success","request_id":"code"}}`)
	assert.True(t, to.closed, "the session ends by itself")
	assert.False(t, *ended)

	run, talk, _, ended = consoleRun()
	require.NoError(t, run.Code("the-code#the-state"))
	say(t, talk, `{"type":"control_response","response":{"subtype":"error","request_id":"code","error":"connect ECONNREFUSED"}}`)
	assert.True(t, *ended)
	require.ErrorIs(t, run.whyRefused(), errNotCompleted)

	run, _, to, ended = consoleRun()
	require.NoError(t, run.Code("half a code"))
	assert.True(t, *ended)
	require.ErrorIs(t, run.whyRefused(), daemon.ErrCodeRefused)
	assert.Empty(t, to.String())
}
