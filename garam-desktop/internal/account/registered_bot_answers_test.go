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
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// oneRegistration is a registeredbot.Repository of one active
// registration.
type oneRegistration struct {
	registeredbot.Repository
	r registeredbot.Registration
}

func (o *oneRegistration) List(context.Context) ([]registeredbot.Registration, error) {
	return []registeredbot.Registration{o.r}, nil
}

func (o *oneRegistration) Save(_ context.Context, r registeredbot.Registration) error {
	o.r = r
	return nil
}

// touched notes everything the hub was asked to do to the bot.
type touched struct {
	registeredbot.Hub
	done []string
	// marked are the bots the hub was asked to require a sandbox of. It is
	// apart from done: the mark is this PC's own and waits on no answer of
	// garam's.
	marked []string
}

func (h *touched) RequireSandbox(_ context.Context, bot string) error {
	h.marked = append(h.marked, bot)
	return nil
}

func (h *touched) DeveloperMode(context.Context) (on, known bool) { return false, true }

func (h *touched) Tag(context.Context, string, string) error { return nil }

func (h *touched) Untag(context.Context, string, string) error {
	h.done = append(h.done, "untag")
	return nil
}

func (h *touched) Halt(context.Context, string) error {
	h.done = append(h.done, "halt")
	return nil
}

func (h *touched) Release(context.Context, string) error {
	h.done = append(h.done, "release")
	return nil
}

func (h *touched) Remove(context.Context, string) error {
	h.done = append(h.done, "remove")
	return nil
}

func (h *touched) Ended(context.Context, string, string) { h.done = append(h.done, "told") }

func (h *touched) Isolation(context.Context, string) (string, error) { return "isolated", nil }

func (h *touched) AI(context.Context, string) (registeredbot.AI, error) {
	return registeredbot.AI{}, nil
}

func (h *touched) Look(context.Context, string) (participant.Drawn, error) {
	return participant.Drawn{}, nil
}

// readingAnswer syncs one active registration against a garam that
// answers the read of it with status and body, and against one that
// drops the connection where status is 0.
func readingAnswer(t *testing.T, status int, contentType, body string) (*oneRegistration, *touched, registeredbot.Service, error) {
	t.Helper()
	garam := newFake()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/orgs/acme/registered-bots/reg-1" {
			garam.ServeHTTP(w, r)
			return
		}
		if status == 0 {
			panic(http.ErrAbortHandler)
		}
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	signIn(t, client, srv)
	repository := &oneRegistration{r: registeredbot.Registration{
		ID: "r1", Organization: "acme", Slug: "reg-1", Name: "Scout", State: registeredbot.StateActive,
		Bot: "b1", Isolation: "isolated",
	}}
	hub := &touched{}
	service := registeredbot.NewService(repository, account.RegisteredBots{Client: client}, hub, noOrganizations{}, time.Now, registeredbot.PC{})
	err := service.Sync(t.Context())
	return repository, hub, service, err
}

const (
	problemJSON = "application/problem+json"
	asJSON      = "application/json"
	record      = `{"grn":"grn:acme/iam/bot/reg-1","name":"Scout","owner":{"grn":"grn:root/iam/user/u1"},"state":`
)

func TestSync_AnAnswerThatIsNotSureChangesNothing(t *testing.T) {
	problem := func(status, detail string) string {
		return `{"type":"about:blank","title":"x","kind":"x","status":` + status + `,"detail":"` + detail + `"}`
	}
	for _, tc := range []struct {
		name              string
		status            int
		contentType, body string
	}{
		{"404 with a problem", 404, problemJSON, problem("404", "no such registration")},
		{"404 with no body", 404, "", ""},
		{"404 from a proxy", 404, "text/html", "<h1>not found</h1>"},
		{"410 with an empty body", 410, "", ""},
		{"410 that says the app is old", 410, problemJSON, `{"type":"about:blank","title":"Gone","kind":"failed_precondition","status":410,"reason":"app.update_needed","detail":"Update the garam app"}`},
		{"410 with a malformed body", 410, problemJSON, `{"registration_state":"ended"`},
		{"410 with another state", 410, problemJSON, `{"registration_state":"active"}`},
		{"401", 401, problemJSON, problem("401", "sign in")},
		{"403", 403, problemJSON, problem("403", "not allowed")},
		{"500", 500, problemJSON, problem("500", "internal error")},
		{"502 from a proxy", 502, "text/html", "<h1>bad gateway</h1>"},
		{"503", 503, "", ""},
		{"500 that says ended", 500, problemJSON, `{"registration_state":"ended"}`},
		{"200 with an empty body", 200, asJSON, ""},
		{"200 with no content type", 200, "", ""},
		{"200 with a malformed body", 200, asJSON, `{"state":"ended"`},
		{"200 with an empty object", 200, asJSON, `{}`},
		{"200 that names no registration", 200, asJSON, `{"state":"ended"}`},
		{"200 for another registration", 200, asJSON, `{"grn":"grn:acme/iam/bot/reg-2","name":"Other","owner":{"grn":"grn:root/iam/user/u1"},"state":"ended"}`},
		{"200 with a state it has no", 200, asJSON, record + `"gone"}`},
		{"200 that says requested of an active one", 200, asJSON, record + `"requested"}`},
		{"a connection that fails", 0, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repository, hub, _, _ := readingAnswer(t, tc.status, tc.contentType, tc.body)

			assert.Equal(t, registeredbot.StateActive, repository.r.State)
			assert.Equal(t, "b1", repository.r.Bot)
			assert.Empty(t, hub.done)
			assert.Equal(t, []string{"b1"}, hub.marked, "a registered bot is marked whatever garam answers")
		})
	}
}

func TestSync_AnEndTheServerIsSureOfDisconnectsTheBotAndKeepsIt(t *testing.T) {
	for _, tc := range []struct {
		name              string
		status            int
		contentType, body string
	}{
		{"the record says ended", 200, asJSON, record + `"ended"}`},
		{"410 that says ended", 410, problemJSON, `{"type":"about:blank","title":"Gone","kind":"failed_precondition","status":410,"reason":"app.update_needed","detail":"Update the garam app","registration_state":"ended"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repository, hub, service, err := readingAnswer(t, tc.status, tc.contentType, tc.body)
			require.NoError(t, err)

			assert.Equal(t, registeredbot.StateEnded, repository.r.State)
			assert.Equal(t, "b1", repository.r.Bot, "the bot stays")
			assert.True(t, repository.r.Disconnected)
			assert.Equal(t, []string{"halt", "untag", "release", "told"}, hub.done)

			require.NoError(t, service.Sync(t.Context()))
			assert.Equal(t, registeredbot.StateEnded, repository.r.State, "an ended registration is not read again")
			assert.Len(t, hub.done, 4)
		})
	}
}

func TestSync_ReadsWhichAITheOrganizationWasToldOf(t *testing.T) {
	const told = `"active","ai":{"engine":"codex","model":"gpt-9","reportedBy":"pc","reportedAt":"2026-12-23T09:00:00Z"}}`

	repository, _, _, err := readingAnswer(t, 200, asJSON, record+told)

	require.NoError(t, err)
	assert.Equal(t, registeredbot.AI{Engine: "codex", Model: "gpt-9"}, repository.r.AI)
	assert.True(t, time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC).Equal(repository.r.AIToldAt))
}

// noOrganizations is a PC that joined none, which follows no seat.
type noOrganizations struct{}

func (noOrganizations) IDs(context.Context) ([]string, error) { return nil, nil }

func (h *touched) Given(context.Context, string) ([]registeredbot.Given, error) { return nil, nil }

func (h *touched) Hold(context.Context, string) (func(context.Context) error, error) {
	return func(context.Context) error { return nil }, nil
}

func (h *touched) KeepsMemory() bool { return false }

func TestSetLook_SendsThePartsWornAndLeavesAServerWithoutTheRouteUntold(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"taken":                 {http.StatusOK, record + `"active"}`, nil},
		"a garam without route": {http.StatusNotFound, "404 page not found", registeredbot.ErrUntold},
	} {
		t.Run(name, func(t *testing.T) {
			garam := newFake()
			var sent string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v1/orgs/acme/registered-bots/reg-1/look" {
					garam.ServeHTTP(w, r)
					return
				}
				raw, _ := io.ReadAll(r.Body)
				sent = r.Method + " " + string(raw)
				if tc.status == http.StatusOK {
					w.Header().Set("Content-Type", asJSON)
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			t.Cleanup(srv.Close)
			getenv, _ := sessionEnvironment(t, srv.URL)
			client := fromEnvironment(t, getenv, newRing(true))
			signIn(t, client, srv)

			err := account.RegisteredBots{Client: client}.SetLook(t.Context(), "acme", "reg-1",
				participant.Drawn{Color: "amber", Face: "glasses"})

			require.ErrorIs(t, err, tc.want)
			method, body, _ := strings.Cut(sent, " ")
			assert.Equal(t, http.MethodPut, method)
			assert.JSONEq(t, `{"color":"amber","face":"glasses"}`, body)
		})
	}
}
