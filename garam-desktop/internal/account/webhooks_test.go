package account_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
)

// webhookServer is a signed-in client of a garam whose webhook routes
// answer what answers holds by method and path, noting each call. A
// route it does not hold is one the server does not have.
func webhookServer(t *testing.T, answers map[string]struct {
	status int
	body   string
	date   string
},
) (account.Webhooks, *[]string) {
	t.Helper()
	garam := newFake()
	calls := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !strings.HasPrefix(req.URL.Path, "/api/v1/me/webhook") {
			garam.ServeHTTP(w, req)
			return
		}
		sent, _ := io.ReadAll(req.Body)
		call := req.Method + " " + strings.TrimPrefix(req.URL.RequestURI(), "/api/v1/me/")
		calls = append(calls, strings.TrimSpace(call+" "+string(sent)))
		answer, served := answers[call]
		if !served {
			http.NotFound(w, req)
			return
		}
		w.Header().Set("Content-Type", asJSON)
		// Unnamed, the answer carries no date and no time is shifted.
		w.Header()["Date"] = nil
		if answer.date != "" {
			w.Header().Set("Date", answer.date)
		}
		w.WriteHeader(answer.status)
		_, _ = io.WriteString(w, answer.body)
	}))
	t.Cleanup(srv.Close)
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	signIn(t, client, srv)
	return account.RegisteredBots{Client: client, PC: "pc-1"}.Webhooks(), &calls
}

type answered = struct {
	status int
	body   string
	date   string
}

const (
	hookedAutomation = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	requestID        = "0190c5b1-7b1f-7c3a-9c43-6c0d8b7d5e11"
	aWebhook         = `{"automation":"` + hookedAutomation + `","bot":"grn:/iam/bot/b1",` +
		`"address":"https://garam.test/v1/webhooks/0f","createdAt":"2026-12-26T00:00:00Z"}`
)

func TestWebhooks_AreMadeReadAndRemovedAsThePerson(t *testing.T) {
	hooks, calls := webhookServer(t, map[string]answered{
		"PUT webhooks/" + hookedAutomation:              {http.StatusCreated, `{"secret":"s-1","webhook":` + aWebhook + `}`, ""},
		"GET webhooks?pc=pc-1":                          {http.StatusOK, `{"items":[` + aWebhook + `]}`, ""},
		"POST webhooks/" + hookedAutomation + "/secret": {http.StatusOK, `{"secret":"s-2"}`, ""},
		"DELETE webhooks/" + hookedAutomation:           {http.StatusNoContent, "", ""},
		"GET webhook-requests?pc=pc-1": {http.StatusOK, `{"items":[{"id":"` + requestID + `","automation":"` +
			hookedAutomation + `","receivedAt":"2026-12-26T01:00:00Z","event":"push","body":"words","cut":true}]}`, ""},
		"DELETE webhook-requests/" + requestID: {http.StatusNoContent, "", ""},
	})
	ctx := t.Context()

	address, secret, err := hooks.Put(ctx, hookedAutomation, "grn:/iam/bot/b1")
	require.NoError(t, err)
	assert.Equal(t, []string{"https://garam.test/v1/webhooks/0f", "s-1"}, []string{address, secret})
	held, err := hooks.Hooks(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]automation.Hook{hookedAutomation: {Address: address, Bot: "grn:/iam/bot/b1"}}, held)
	secret, err = hooks.ReplaceSecret(ctx, hookedAutomation)
	require.NoError(t, err)
	assert.Equal(t, "s-2", secret)
	requests, err := hooks.Requests(ctx)
	require.NoError(t, err)
	assert.Equal(t, []automation.Request{{
		ID: requestID, Automation: hookedAutomation, Event: "push", Body: "words", Cut: true,
		ReceivedAt: time.Date(2026, time.December, 26, 1, 0, 0, 0, time.UTC),
	}}, requests)
	require.NoError(t, hooks.Take(ctx, requestID))
	require.NoError(t, hooks.Delete(ctx, hookedAutomation))

	assert.Equal(t, `PUT webhooks/`+hookedAutomation+` {"bot":"grn:/iam/bot/b1"}`, (*calls)[0])
}

// A request's time is compared with when its automation was turned on,
// which this PC's clock said.
func TestWebhooks_ARequestsTimeIsToldByThisPCsClock(t *testing.T) {
	garamNow := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	hooks, _ := webhookServer(t, map[string]answered{
		"GET webhook-requests?pc=pc-1": {http.StatusOK, `{"items":[{"id":"` + requestID + `","automation":"` +
			hookedAutomation + `","receivedAt":"` + garamNow.Format(time.RFC3339) + `","body":"words","cut":false}]}`,
			garamNow.Format(http.TimeFormat)},
	})

	requests, err := hooks.Requests(t.Context())

	require.NoError(t, err)
	require.Len(t, requests, 1)
	assert.WithinDuration(t, time.Now(), requests[0].ReceivedAt, 10*time.Second)
}

func TestWebhooks_OneThatWasThereAnswersNoSecret(t *testing.T) {
	hooks, _ := webhookServer(t, map[string]answered{
		"PUT webhooks/" + hookedAutomation: {http.StatusOK, `{"webhook":` + aWebhook + `}`, ""},
	})

	address, secret, err := hooks.Put(t.Context(), hookedAutomation, "grn:/iam/bot/b1")

	require.NoError(t, err)
	assert.NotEmpty(t, address)
	assert.Empty(t, secret)
}

func TestWebhooks_AGaramWithoutThemIsUnserved(t *testing.T) {
	hooks, _ := webhookServer(t, nil)
	ctx := t.Context()

	_, _, err := hooks.Put(ctx, hookedAutomation, "grn:/iam/bot/b1")
	assert.ErrorIs(t, err, automation.ErrUnserved)
	_, err = hooks.Requests(ctx)
	assert.ErrorIs(t, err, automation.ErrUnserved)
	_, err = hooks.Hooks(ctx)
	assert.ErrorIs(t, err, automation.ErrUnserved)
	assert.ErrorIs(t, hooks.Delete(ctx, hookedAutomation), automation.ErrUnserved)
}

// A garam that does not answer holds no look for good.
func TestWebhooks_ACallGivesUpByItsOwnLimit(t *testing.T) {
	garam := newFake()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api/v1/me/webhook") {
			<-release
			return
		}
		garam.ServeHTTP(w, req)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	signIn(t, client, srv)
	account.SetCallLimit(client, 200*time.Millisecond)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	_, err := account.RegisteredBots{Client: client, PC: "pc-1"}.Webhooks().Requests(ctx)

	require.Error(t, err)
	assert.NoError(t, ctx.Err(), "the call gave up by its own limit")
}
