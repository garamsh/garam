// Package loginrenewal is how an adapter in a workspace of the host sandbox learns whether its engine
// renews its login: it asks the workspace's own egress proxy, which sees the engine's connections to where
// it renews (bot ADR 0109 decision 22). An engine that is ended meanwhile loses the login, its provider
// having taken the renewal token.
package loginrenewal

import (
	"context"
	"net/http"
	"os"
	"time"
)

const (
	// Variable names, to an adapter, the URL that is asked. A place that keeps no login of the engine sets
	// none.
	Variable = "GARAM_LOGIN_RENEWAL_URL"
	// Host is the name the proxy answers at, in an absolute http URL: Renewing while the workspace's engine
	// may be renewing its login, and Settled otherwise.
	Host = "login-renewal"
	// URL is Variable's value.
	URL = "http://" + Host + "/"

	Renewing = http.StatusOK
	Settled  = http.StatusNoContent

	// Limit is the longest an adapter waits: longer than an engine goes on with a renewal, half a minute.
	Limit = 35 * time.Second
	every = 50 * time.Millisecond
)

var client = &http.Client{Timeout: 5 * time.Second}

// Wait returns once the engine of the workspace is not renewing its login, ctx ended, or until passed. A
// proxy that does not answer is waited for no longer.
func Wait(ctx context.Context, until time.Time) {
	url := os.Getenv(Variable)
	if url == "" {
		return
	}
	ctx, cancel := context.WithDeadline(ctx, until)
	defer cancel()
	for renewing(ctx, url) {
		select {
		case <-ctx.Done():
		case <-time.After(every):
		}
	}
}

func renewing(ctx context.Context, url string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = res.Body.Close()

	return res.StatusCode == Renewing
}

// After is ctx for a run of the engine: it ends once ctx did and the engine is not renewing its login.
func After(ctx context.Context) (context.Context, context.CancelFunc) {
	run, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() {
		defer cancel()
		Wait(run, time.Now().Add(Limit))
	})

	return run, func() {
		stop()
		cancel()
	}
}
