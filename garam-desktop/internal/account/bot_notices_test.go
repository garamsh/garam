package account_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

// inboxGaram answers the Inbox of the bot keeper in the pages it holds,
// one a request, saying there is another while there is.
type inboxGaram struct {
	pages [][]any
	asked int
}

func (g *inboxGaram) handle(w http.ResponseWriter, _ *http.Request, _ string) {
	out := map[string]any{"rows": g.pages[g.asked], "yours": 0, "unread": 0}
	if g.asked++; g.asked < len(g.pages) {
		out["nextPageToken"] = fmt.Sprintf("page%d", g.asked)
	}
	_ = json.NewEncoder(w).Encode(out)
}

// taskRow is a row of a comment on the task k1.
func taskRow(id, turn, standing string) map[string]any {
	return map[string]any{"id": id, "at": "2026-12-22T09:00:00Z", "kind": "task",
		"link": "grn:acme/iam/task/k1", "of": map[string]any{"type": "comment", "id": "c1"},
		"from": map[string]any{"id": kimGRN, "name": "Kim", "bot": false, "standing": standing},
		"turn": turn, "reply": "comment", "preview": "read", "read": false}
}

func notices(t *testing.T, g *inboxGaram, refused string) ([]bottool.Notice, bool, *botGaram) {
	t.Helper()
	client, garam := botClient(t, g.handle)
	garam.issuer.RefusesScope = func(scope []string) bool { return slices.Contains(scope, refused) }
	out, more, err := account.RegisteredBots{Client: client}.Comments(keeper{}).Notices(t.Context(), "keeper", false)
	require.NoError(t, err)
	return out, more, garam
}

// TestBotComments_NoticesAskToReadPagesWhereTheBotMay holds that a page
// row's words are asked for, and that a bot that may not read pages
// still has the rows of its tasks.
func TestBotComments_NoticesAskToReadPagesWhereTheBotMay(t *testing.T) {
	for name, c := range map[string]struct {
		refused string
		scope   []string
	}{
		"one that may read pages": {"", []string{"iam:document.read", "iam:task.read"}},
		"one that may not":        {"iam:document.read", []string{"iam:task.read"}},
	} {
		t.Run(name, func(t *testing.T) {
			out, _, garam := notices(t, &inboxGaram{pages: [][]any{{taskRow("n1", "none", "in_org")}}}, c.refused)
			require.Len(t, out, 1)
			assert.Equal(t, c.scope, garam.seen()[0].Scope)
		})
	}
}

// TestBotComments_NoticesSayHowASenderStands holds that the platform's
// word on the sender is the bot's, and that an email's row stays, which
// no list of mail holds.
func TestBotComments_NoticesSayHowASenderStands(t *testing.T) {
	mailRow := func(id, of string) map[string]any {
		return map[string]any{"id": id, "at": "2026-12-22T09:00:00Z", "kind": "mail", "link": "grn:acme/iam/mail/" + id,
			"of": map[string]any{"type": of, "id": id}, "turn": "none", "reply": "mail", "preview": "read"}
	}
	out, _, _ := notices(t, &inboxGaram{pages: [][]any{{
		taskRow("n1", "none", "out_of_org"), mailRow("m1", "mail"), mailRow("e1", "email"),
	}}}, "")

	require.Len(t, out, 2)
	assert.Equal(t, []string{"n1", "e1"}, []string{out[0].ID, out[1].ID})
	assert.Equal(t, "out_of_org", string(out[0].Standing))
	assert.Equal(t, "unknown", string(out[1].Standing))
}

// TestBotComments_NoticesReadOnWhereMailFilledAPage holds that the
// pages are read on until 50 rows stand, and no further than three.
func TestBotComments_NoticesReadOnWhereMailFilledAPage(t *testing.T) {
	g := &inboxGaram{pages: [][]any{
		{taskRow("n1", "none", "in_org")}, {taskRow("n2", "none", "in_org")},
		{taskRow("n3", "none", "in_org")}, {taskRow("n4", "none", "in_org")},
	}}

	out, more, _ := notices(t, g, "")

	assert.Len(t, out, 3)
	assert.True(t, more)
	assert.Equal(t, 3, g.asked)
}

// TestBotComments_NoticesKeepWhatWaitsForTheBot holds that a row that
// is the bot's turn is answered though 50 stand before it.
func TestBotComments_NoticesKeepWhatWaitsForTheBot(t *testing.T) {
	var first []any
	for i := range 49 {
		first = append(first, taskRow(fmt.Sprintf("n%d", i), "none", "in_org"))
	}
	g := &inboxGaram{pages: [][]any{first, {
		taskRow("later", "none", "in_org"), taskRow("over", "none", "in_org"), taskRow("turn", "yours", "in_org"),
	}}}

	out, more, _ := notices(t, g, "")

	require.Len(t, out, 50)
	assert.True(t, more)
	assert.Equal(t, "turn", out[49].ID)
}
