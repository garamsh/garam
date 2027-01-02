package hostworkspace

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// carries reports whether a byte the client writes reaches the server of its connection.
func carries(t *testing.T, client io.Writer, server io.Reader) bool {
	t.Helper()
	got := make(chan bool, 1)
	go func() {
		b := make([]byte, 1)
		_, err := io.ReadFull(server, b)
		got <- err == nil
	}()
	_, _ = client.Write([]byte("x"))
	select {
	case ok := <-got:
		return ok
	case <-time.After(5 * time.Second):
		t.Fatal("the connection neither carried the byte nor ended")
		return false
	}
}

func TestPersonHold_OpensGitHubInTheBrowserAlone(t *testing.T) {
	g := newGated(t, ofABrowser)
	g.begin(t, "one", true)
	_, _, status := g.connect(t, "github.com:443")
	require.Equal(t, http.StatusForbidden, status, "nobody holds the browser")

	require.NoError(t, HoldForPerson(g.dir, time.Now().Add(time.Minute)))
	client, _, status := g.connect(t, "github.com:443")
	require.Equal(t, http.StatusOK, status)
	server := <-g.servers
	<-g.reached
	assert.True(t, carries(t, client, server))
	assert.False(t, g.has(t, "one"), "what the person opens is no task's")

	require.NoError(t, HoldForPerson(g.dir, time.Now().Add(2*time.Minute)))
	assert.True(t, carries(t, client, server), "a renewed hold keeps its connections")

	require.NoError(t, HoldForPerson(g.dir, time.Time{}))
	assert.False(t, carries(t, client, server), "handed back")
	_, _, status = g.connect(t, "github.com:443")
	assert.Equal(t, http.StatusForbidden, status)

	other := newGated(t)
	require.NoError(t, HoldForPerson(other.dir, time.Now().Add(time.Minute)))
	_, _, status = other.connect(t, "github.com:443")
	assert.Equal(t, http.StatusForbidden, status, "a workspace is not a browser a person holds")
}

func TestPersonHold_ThatLapsedOrIsAnotherCarriesNothing(t *testing.T) {
	g := newGated(t, ofABrowser)
	g.begin(t, "one", true)
	require.NoError(t, HoldForPerson(g.dir, time.Now().Add(time.Minute)))
	client, _, status := g.connect(t, "github.com:443")
	require.Equal(t, http.StatusOK, status)
	server := <-g.servers

	require.NoError(t, HoldForPerson(g.dir, time.Now().Add(-time.Second)))
	_, _, status = g.connect(t, "github.com:443")
	assert.Equal(t, http.StatusForbidden, status, "lapsed")

	require.NoError(t, HoldForPerson(g.dir, time.Now().Add(time.Minute)))
	assert.False(t, carries(t, client, server), "a later hold is another")
}

func TestShowBrowser_HoldsAPageOfGitHubToTheTask(t *testing.T) {
	g := newGated(t)
	require.NoError(t, HoldForPerson(g.dir, time.Now().Add(time.Minute)))
	assert.ErrorIs(t, ShowBrowser(g.dir, "github.com"), errRefused, "a person's hold shows the Bot nothing")

	g.begin(t, "one", false)
	require.NoError(t, ShowBrowser(g.dir, "allowed.test"))
	assert.False(t, g.has(t, "one"))
	require.NoError(t, ShowBrowser(g.dir, "raw.githubusercontent.com"))
	assert.True(t, g.has(t, "one"))

	g.begin(t, "two", true)
	assert.ErrorIs(t, ShowBrowser(g.dir, "github.com"), errRefused)
	assert.NoError(t, ShowBrowser(g.dir, "allowed.test"))
	assert.False(t, g.has(t, "two"))
}

func TestHoldForPerson_IsWrittenAgainOnlyNearItsEndAndNeverReachesFar(t *testing.T) {
	dir := t.TempDir()
	written := func() time.Time {
		hold, _ := readHold(dir)
		return hold.Until
	}
	require.NoError(t, HoldForPerson(dir, time.Now().Add(time.Minute)))
	first := written()
	require.NoError(t, HoldForPerson(dir, time.Now().Add(70*time.Second)))
	assert.True(t, written().Equal(first), "more than 45 seconds were left")
	require.NoError(t, HoldForPerson(dir, time.Now().Add(20*time.Second)))
	assert.True(t, written().Before(first), "a hold made shorter is written")
	require.NoError(t, HoldForPerson(dir, time.Now().Add(time.Minute)))
	assert.True(t, written().After(time.Now().Add(50*time.Second)), "near its end it is written again")

	require.NoError(t, HoldForPerson(dir, time.Time{}))
	require.NoError(t, HoldForPerson(dir, time.Now().Add(time.Hour)))
	assert.Empty(t, heldByPerson(dir), "a hold that far off is the work of a clock turned back")
}

// A connection opened in a hold carries nothing once no person holds the browser, whatever task began.
func TestPersonHold_ThroughAChangeOfTaskStaysThePersons(t *testing.T) {
	g := newGated(t, ofABrowser)
	g.begin(t, "one", true)
	require.NoError(t, HoldForPerson(g.dir, time.Now().Add(time.Minute)))
	client, _, status := g.connect(t, "github.com:443")
	require.Equal(t, http.StatusOK, status)
	server := <-g.servers

	g.begin(t, "two", true)
	assert.True(t, carries(t, client, server), "the task changed under the hold")
	assert.False(t, g.has(t, "two"))
	require.NoError(t, HoldForPerson(g.dir, time.Time{}))
	assert.False(t, carries(t, client, server))
}
