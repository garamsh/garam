package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
)

// personOfGivenRows is a signed-in person of a garam that answers the
// pages of keeper's Inbox one after another, and the queries it was
// asked.
func personOfGivenRows(t *testing.T, pages ...map[string]any) (account.RegisteredBots, *[]string) {
	t.Helper()
	asked := &[]string{}
	client, garam := botClient(t, func(w http.ResponseWriter, _ *http.Request, path string) {
		assert.Fail(t, "the rows were read as the bot", path)
		w.WriteHeader(http.StatusInternalServerError)
	})
	garam.person = func(w http.ResponseWriter, r *http.Request, path string) {
		w.Header().Set("Content-Type", "application/json")
		assert.Equal(t, "GET /v1/orgs/acme/bots/keeper/inbox", r.Method+" "+path)
		*asked = append(*asked, r.URL.Query().Encode())
		_ = json.NewEncoder(w).Encode(pages[min(len(*asked), len(pages))-1])
	}
	return account.RegisteredBots{Client: client}, asked
}

// waitingRow is a task given to keeper that started nothing yet, with
// the fields of but in place of its own.
func waitingRow(but map[string]any) map[string]any {
	row := map[string]any{
		"id": "n1", "at": "2027-01-02T09:00:00Z", "kind": "task", "link": "grn:acme/iam/task/t1#open",
		"of": map[string]any{"type": "move", "id": "v1", "move": "assign"}, "from": person(kimGRN, "Kim", false),
		"title": "Plan", "turn": "you", "reply": "none", "preview": "read", "started": false, "outside": false, "done": false,
	}
	for field, value := range but {
		if row[field] = value; value == nil {
			delete(row, field)
		}
	}
	return row
}

func pageOf(next string, rows ...map[string]any) map[string]any {
	page := map[string]any{"rows": rows, "yours": 0, "unread": len(rows)}
	if next != "" {
		page["nextPageToken"] = next
	}
	return page
}

func TestGiven_AnswersTheRowsThatMayStartTheBot(t *testing.T) {
	at := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	given := givenwork.Row{ID: "n1", Link: "grn:acme/iam/task/t1", Of: givenwork.OfMove, Move: "assign", From: kimGRN, At: at}
	comment := map[string]any{"type": "comment", "id": "c1", "mentioned": true}
	called := givenwork.Row{ID: "n1", Link: "grn:acme/iam/document/p", Of: givenwork.OfComment, Mentioned: true, From: kimGRN, At: at}
	outside, byBot, fromNobody := given, given, given
	outside.Outside, byBot.FromBot, fromNobody.From = true, true, ""
	for name, tc := range map[string]struct {
		but  map[string]any
		want []givenwork.Row
	}{
		"a task given to it":      {nil, []givenwork.Row{given}},
		"from a bot":              {map[string]any{"from": person(kimGRN, "Kim", true)}, []givenwork.Row{byBot}},
		"from nobody it names":    {map[string]any{"from": nil}, []givenwork.Row{fromNobody}},
		"with outside words":      {map[string]any{"outside": true}, []givenwork.Row{outside}},
		"not told of the outside": {map[string]any{"outside": nil}, []givenwork.Row{outside}},
		"a comment that calls it": {
			map[string]any{"kind": "event", "link": "grn:acme/iam/document/p#comment=c1", "of": comment}, []givenwork.Row{called},
		},
		"an answered call": {
			map[string]any{"kind": "event", "of": map[string]any{"type": "call", "id": "q1"}},
			[]givenwork.Row{{ID: "n1", Link: "grn:acme/iam/task/t1", Of: givenwork.OfCall, Call: "q1", From: kimGRN, At: at}},
		},
		"one that started the bot":           {map[string]any{"started": true}, nil},
		"one of a garam that starts nothing": {map[string]any{"started": nil}, nil},
		"one that is done":                   {map[string]any{"done": true}, nil},
		"a mail":                             {map[string]any{"kind": "mail", "of": map[string]any{"type": "mail", "id": "m1"}}, nil},
		"a move of another kind":             {map[string]any{"kind": "event"}, nil},
	} {
		p, _ := personOfGivenRows(t, pageOf("", waitingRow(tc.but)))

		rows, err := p.Given(t.Context(), "acme", "keeper")

		require.NoError(t, err, name)
		assert.Equal(t, tc.want, rows, name)
	}
}

func TestGiven_ReadsPageAfterPageUpToAnEnd(t *testing.T) {
	p, asked := personOfGivenRows(t, pageOf("next", waitingRow(nil)), pageOf("", waitingRow(map[string]any{"id": "n2"})))

	rows, err := p.Given(t.Context(), "acme", "keeper")

	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, "n2", rows[1].ID)
	assert.Equal(t, []string{"pageSize=100&started=false", "pageSize=100&pageToken=next&started=false"}, *asked)

	p, asked = personOfGivenRows(t, pageOf("again", waitingRow(nil)))
	rows, err = p.Given(t.Context(), "acme", "keeper")
	require.NoError(t, err)
	assert.Len(t, rows, 10, "a list with no end is left at the tenth page")
	assert.Len(t, *asked, 10)
}

func TestGiven_ARefusalIsNoEmptyInbox(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusBadGateway} {
		client, garam := botClient(t, func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(http.StatusTeapot) })
		garam.person = func(w http.ResponseWriter, _ *http.Request, _ string) { problem(w, status, "iam.denied", "no") }

		_, err := account.RegisteredBots{Client: client}.Given(t.Context(), "acme", "keeper")

		require.Error(t, err, strconv.Itoa(status))
	}
}

func TestInTeam_AnswersWhoIsInTheTeamOfItsGRN(t *testing.T) {
	client, garam := botClient(t, func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(http.StatusTeapot) })
	var asked []string
	garam.person = func(w http.ResponseWriter, r *http.Request, path string) {
		asked = append(asked, r.Method+" "+path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"memberGrn":"`+kimGRN+`"}]`)
	}

	in, err := account.RegisteredBots{Client: client}.InTeam(t.Context(), "acme", "grn:acme/iam/group/sales")

	require.NoError(t, err)
	assert.Equal(t, []string{kimGRN}, in)
	assert.Equal(t, []string{"GET /v1/orgs/acme/groups/sales/members"}, asked)
}
