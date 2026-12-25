// Package botsession is the one session a Bot's caller opens at its workspace's adapter (interface 2), and
// how the place learns whether a task runs in it: what ends a workspace asks first.
package botsession

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// ID is the session's identifier (ADR 0043 decision 7).
const ID = "bot"

// maxState bounds what is read of the adapter's answer, whose spec holds the Bot's whole definition.
const maxState = 4 << 20

// Work is what a workspace's adapter does for its Bot.
type Work int

const (
	// None: the adapter holds no session, so nothing in the workspace waits to be read.
	None Work = iota
	// Idle: it holds the session and runs no task. The end of one may be unread.
	Idle
	// Working: it runs a task, or does not say that it runs none.
	Working
)

// Of asks the adapter that dial reaches, with the token it takes.
func Of(ctx context.Context, dial func(context.Context) (net.Conn, error), token string) Work {
	client := &http.Client{Transport: &http.Transport{
		DialContext:       func(ctx context.Context, _, _ string) (net.Conn, error) { return dial(ctx) },
		DisableKeepAlives: true,
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://adapter"+agent.PathPrefix+"sessions/"+ID, nil)
	if err != nil {
		return Working
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := client.Do(req)
	if err != nil {
		return Working
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return None
	}
	var session agent.Session
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, maxState)).Decode(&session) != nil || session.State != agent.SessionIdle {
		return Working
	}

	return Idle
}
