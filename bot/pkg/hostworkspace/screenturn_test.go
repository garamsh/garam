package hostworkspace

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// While a chat's turn drives the browser, its connections to GitHub and what it shows go by that turn alone,
// not by what the browser's own Bot may do, and one turn's connections carry nothing of the next's (SCREEN-13).
func TestBrowserGate_GoesByTheTurnThatDrivesIt_SCREEN13(t *testing.T) {
	own, chat := t.TempDir(), t.TempDir()
	rules := egressRules{turns: own, browser: true}
	require.NoError(t, writeTurn(own, botTurn{Task: "a"}))
	require.NoError(t, writeTurn(chat, botTurn{Task: "c", Refuse: true}))
	before, err := rules.enterGitHub("github.com")
	require.NoError(t, err, "control: the bot's own turn is open")

	require.NoError(t, DriveBrowser(own, chat, "c"))

	assert.True(t, before.over(), "the connection of the turn before")
	_, err = rules.enterGitHub("github.com")
	require.ErrorIs(t, err, errRefused)
	require.ErrorIs(t, ShowBrowser(own, "github.com"), errRefused)

	require.NoError(t, writeTurn(chat, botTurn{Task: "c2"}))
	require.NoError(t, DriveBrowser(own, chat, "c2"))
	passed, err := rules.enterGitHub("github.com")
	require.NoError(t, err)
	var out bytes.Buffer
	_, err = passed.writer(&out, func() {}).Write([]byte("x"))
	require.NoError(t, err)
	assert.FileExists(t, chat+"/"+reachedFolder+"/"+digestName("c2"), "the chat's task reached it")
	assert.NoFileExists(t, own+"/"+reachedFolder+"/"+digestName("c2"))

	require.NoError(t, DriveBrowser(own, own, "a"))
	assert.True(t, passed.over(), "the bot drives it again")
}

// A chat's turn that has ended drives it no more, and one with no turn kept opens nothing.
func TestBrowserGate_AnEndedTurnLetsTheBrowserGo(t *testing.T) {
	own, chat := t.TempDir(), t.TempDir()
	rules := egressRules{turns: own, browser: true}
	require.NoError(t, DriveBrowser(own, chat, "c"))
	_, err := rules.enterGitHub("github.com")
	require.ErrorIs(t, err, errRefused, "no turn of the chat is kept")

	require.NoError(t, writeTurn(chat, botTurn{Task: "c", Refuse: true, Ended: true}))
	_, err = rules.enterGitHub("github.com")
	require.NoError(t, err, "nobody's, as between tasks")
}

// A chat's turn that has ended leaves what the browser shows to nobody until another turn drives it.
func TestShowBrowser_AnEndedChatTurnIsNotJudgedByTheBots(t *testing.T) {
	own, chat := t.TempDir(), t.TempDir()
	require.NoError(t, writeTurn(own, botTurn{Task: "a"}))
	require.NoError(t, writeTurn(chat, botTurn{Task: "c", Refuse: true}))
	require.NoError(t, DriveBrowser(own, chat, "c"))
	require.ErrorIs(t, ShowBrowser(own, "github.com"), errRefused, "control")

	require.NoError(t, writeTurn(chat, botTurn{Task: "c", Refuse: true, Ended: true}))
	require.ErrorIs(t, ShowBrowser(own, "github.com"), errRefused)
	require.NoError(t, writeTurn(chat, botTurn{Task: "later"}))
	require.ErrorIs(t, ShowBrowser(own, "github.com"), errRefused)
	assert.NoFileExists(t, own+"/"+reachedFolder+"/"+digestName("a"))
}
