package account_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// seatsFake answers the paths under /api/v1/me/bot-seats and the
// organization's by answer, and everything else as garam does.
func seatsFake(t *testing.T, answer func(w http.ResponseWriter, r *http.Request) bool) account.RegisteredBots {
	t.Helper()
	garam := newFake()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !answer(w, r) {
			garam.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	signIn(t, client, srv)
	return account.RegisteredBots{Client: client}
}

func reply(w http.ResponseWriter, status int, body string) {
	kind := asJSON
	if status >= 300 {
		kind = problemJSON
	}
	w.Header().Set("Content-Type", kind)
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func seatJSON(id string) string {
	return `{"organization":{"id":"acme"},"seat":"grn:acme/iam/seat/` + id + `","state":"filled",` +
		`"terms":{"version":2,"name":"Reviewer","job":"reviews","instructions":"You also deploy.","at":"2026-12-01T00:00:00Z"},` +
		`"acceptedTerms":{"version":1,"name":"Reviewer","job":"reviews","instructions":"You review.","at":"2026-11-01T00:00:00Z"},` +
		`"skillsWaiting":2,"bot":"grn:acme/iam/bot/bot-` + id + `","pc":{"id":"pc-1","name":"desk"}}`
}

func TestSeats_ReadsEveryPage(t *testing.T) {
	bots := seatsFake(t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/api/v1/me/bot-seats" {
			return false
		}
		if r.URL.Query().Get("pageToken") == "" {
			reply(w, http.StatusOK, `{"seats":[`+seatJSON("s1")+`],"nextPageToken":"2"}`)
		} else {
			reply(w, http.StatusOK, `{"seats":[`+seatJSON("s2")+`]}`)
		}
		return true
	})

	seats, err := bots.Seats(t.Context())

	require.NoError(t, err)
	require.Len(t, seats, 2)
	assert.Equal(t, "acme", seats[0].Organization)
	assert.Equal(t, "s1", seats[0].ID)
	assert.Equal(t, "bot-s1", seats[0].Slug)
	assert.Equal(t, "You review.", seats[0].Running().Instructions)
	assert.Equal(t, 2, seats[0].SkillsWaiting)
	assert.Equal(t, &registeredbot.PC{ID: "pc-1", Name: "desk"}, seats[1].PC)
}

func TestSeats_AnswersAnErrorRatherThanPartOfTheList(t *testing.T) {
	for name, second := range map[string]string{"the server fails": "", "a seat is malformed": `{"seats":[{"seat":"s2","state":"filled"}]}`} {
		t.Run(name, func(t *testing.T) {
			bots := seatsFake(t, func(w http.ResponseWriter, r *http.Request) bool {
				switch {
				case r.URL.Path != "/api/v1/me/bot-seats":
					return false
				case r.URL.Query().Get("pageToken") == "":
					reply(w, http.StatusOK, `{"seats":[`+seatJSON("s1")+`],"nextPageToken":"2"}`)
				case second == "":
					reply(w, http.StatusServiceUnavailable, `{"type":"about:blank","title":"x","status":503}`)
				default:
					reply(w, http.StatusOK, second)
				}
				return true
			})

			seats, err := bots.Seats(t.Context())

			assert.Error(t, err)
			assert.Empty(t, seats)
		})
	}
}

func TestSeats_AServerWithoutThemHasNone(t *testing.T) {
	bots := seatsFake(t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/api/v1/me/bot-seats" {
			return false
		}
		http.NotFound(w, r)
		return true
	})

	seats, err := bots.Seats(t.Context())

	require.NoError(t, err)
	assert.Empty(t, seats)
}
