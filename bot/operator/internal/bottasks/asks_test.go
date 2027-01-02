package bottasks_test

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/hubtool/hubtooltest"
)

// cards answers garam's askInBotChat route with status and, where it is
// a refusal, body, and keeps what it took.
type cards struct {
	status int
	body   string
	took   []string
}

func (c *cards) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	sent, _ := io.ReadAll(r.Body)
	c.took = append(c.took, r.Method+" "+r.URL.Path+" "+string(sent))
	if c.body != "" {
		w.Header().Set("Content-Type", "application/problem+json")
	}
	w.WriteHeader(c.status)
	_, _ = io.WriteString(w, c.body)
}

func TestService_AsksWithACardAsTheBot(t *testing.T) {
	// What the route is sent for each of the shared examples; an empty
	// one is a kind a bot on a cluster does not ask.
	sent := []string{
		`{"kind":"choose","message":"Which day?","context":"c","choices":[{"label":"Monday","note":"early"},{"label":"Friday","note":"late"}]}`,
		`{"kind":"contact","message":"Which Kim?","context":"c","contacts":["grn:acme/iam/user/kim","grn:acme/iam/user/lee"]}`,
		"",
		"",
	}
	examples := hubtooltest.AskExamples()
	require.Len(t, examples, len(sent))
	for i, example := range examples {
		t.Run(example.Draft.Question, func(t *testing.T) {
			garam, d := &cards{status: http.StatusNoContent}, &delegation{}
			s := serve(t, garam, both(), d, &clock{now: time.Now()})

			text, failed := said(t, s, keeper, hubtool.AskInChat, example.Arguments)

			if sent[i] == "" {
				assert.True(t, failed)
				assert.Equal(t, "you cannot ask with that kind of card here", text)
				assert.Empty(t, garam.took)
				return
			}
			require.False(t, failed, text)
			assert.Equal(t, hubtool.Asked, text)
			require.Len(t, garam.took, 1)
			const route = "POST /v1/orgs/acme/bot-cards "
			require.Contains(t, garam.took[0], route)
			assert.JSONEq(t, sent[i], garam.took[0][len(route):])
			require.Len(t, d.exchanges(), 1)
			assert.ElementsMatch(t, []string{sendScope}, d.exchanges()[0].scope)
		})
	}
}

func TestService_TellsABotWhyNobodyWasAsked(t *testing.T) {
	const arguments = `{"kind":"choose","question":"Go on?","context":"c","choices":[{"label":"Yes","note":"n"}]}`
	problem := func(kind, reason, detail string) string {
		return `{"kind":"` + kind + `","reason":"` + reason + `","detail":"` + detail + `"}`
	}
	cases := map[string]struct {
		status int
		body   string
		told   string
	}{
		"not in a chat": {http.StatusConflict, problem("conflict", "chat.no_turn", "no turn"),
			"You are not in a chat now, so nobody was asked."},
		"asked already": {http.StatusConflict, problem("conflict", "chat.asked", "asked"),
			"You have asked with a card in this turn already"},
		"a garam of before cards": {http.StatusNotFound, "404 page not found",
			"cards are not answered here yet: ask in your reply"},
		"a contact the bot may not name": {http.StatusNotFound, problem("not_found", "", "no such contact"),
			"no such contact"},
		"no key": {http.StatusServiceUnavailable, problem("unavailable", "", "internal error"),
			"it is not known whether they were asked"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := serve(t, &cards{status: c.status, body: c.body}, both(), &delegation{}, &clock{now: time.Now()})

			text, failed := said(t, s, keeper, hubtool.AskInChat, arguments)

			assert.True(t, failed)
			assert.Contains(t, text, c.told)
		})
	}
}

// TestService_AsksNobodyWithoutContextOrANote holds a bot on a cluster
// to it before anything is sent to garam.
func TestService_AsksNobodyWithoutContextOrANote(t *testing.T) {
	for arguments, told := range map[string]string{
		`{"kind":"choose","question":"Go on?","choices":[{"label":"Yes","note":"n"}]}`:    "context is missing",
		`{"kind":"choose","question":"Go on?","context":"c","choices":[{"label":"Yes"}]}`: `the choice "Yes" has no note`,
	} {
		garam := &cards{status: http.StatusNoContent}
		s := serve(t, garam, both(), &delegation{}, &clock{now: time.Now()})

		text, failed := said(t, s, keeper, hubtool.AskInChat, arguments)

		assert.True(t, failed, arguments)
		assert.Contains(t, text, told, arguments)
		assert.Empty(t, garam.took, arguments)
	}
}
