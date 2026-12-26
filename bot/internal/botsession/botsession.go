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

// Dial opens a connection to the workspace's adapter.
type Dial func(context.Context) (net.Conn, error)

func clientOf(dial Dial) *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext:       func(ctx context.Context, _, _ string) (net.Conn, error) { return dial(ctx) },
		DisableKeepAlives: true,
	}}
}

// call asks the adapter for path, and answers its response, which the caller closes.
func call(ctx context.Context, client *http.Client, method, token, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://adapter"+agent.PathPrefix+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	return client.Do(req)
}

// Of asks the adapter that dial reaches, with the token it takes.
func Of(ctx context.Context, dial Dial, token string) Work {
	work, _ := of(ctx, clientOf(dial), token)

	return work
}

// of is Of, with the task that runs where the adapter names it.
func of(ctx context.Context, client *http.Client, token string) (work Work, task string) {
	res, err := call(ctx, client, http.MethodGet, token, "sessions/"+ID)
	if err != nil {
		return Working, ""
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return None, ""
	}
	var session agent.Session
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, maxState)).Decode(&session) != nil || session.State != agent.SessionIdle {
		return Working, session.Task
	}

	return Idle, ""
}
