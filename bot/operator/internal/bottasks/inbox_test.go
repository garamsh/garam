package bottasks_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
)

// rows answers a bot no mail, and its Inbox in the pages it holds, one a
// request, saying there is another while there is.
type rows struct {
	mu    sync.Mutex
	pages [][]any
	asked []string
}

func (g *rows) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if !strings.HasSuffix(r.URL.Path, "/inbox") {
		_, _ = w.Write([]byte(`{"mail":[]}`))
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	at := len(g.asked)
	g.asked = append(g.asked, r.URL.Query().Get("pageToken"))
	out := map[string]any{"rows": g.pages[at]}
	if at+1 < len(g.pages) {
		out["nextPageToken"] = fmt.Sprintf("page%d", at+1)
	}
	_ = json.NewEncoder(w).Encode(out)
}

// row is a row of a comment on the task k1.
func row(id, kind, of, turn, standing string) map[string]any {
	from := map[string]any{"id": kim}
	if standing != "" {
		from["standing"] = standing
	}
	return map[string]any{"id": id, "at": time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC), "kind": kind, "link": "grn:acme/iam/task/k1",
		"of": map[string]any{"type": of}, "from": from, "title": "Books", "line": "Count them.", "turn": turn}
}

// inbox is what keeper's list_inbox answers of its rows.
type inbox struct {
	Notices     []struct{ ID string }
	MoreNotices bool
	Material    []struct{ What, Of, Standing string }
}

func listed(t *testing.T, g *rows, d *delegation) inbox {
	t.Helper()
	s := serve(t, g, both(), d, &clock{now: time.Now()})
	text, failed := said(t, s, keeper, hubtool.ListInbox, `{}`)
	require.False(t, failed, text)
	var out inbox
	require.NoError(t, json.Unmarshal([]byte(text), &out), text)
	return out
}

// TestService_AsksToReadPagesForTheRowsWhereTheBotMay holds that a page
// row's words are asked for, and that a bot that may not read pages
// still has the rows of its tasks.
func TestService_AsksToReadPagesForTheRowsWhereTheBotMay(t *testing.T) {
	for name, c := range map[string]struct {
		refused string
		scope   []string
	}{
		"one that may read pages": {"", []string{"iam:task.read", "iam:document.read"}},
		"one that may not":        {"iam:document.read", []string{"iam:task.read"}},
	} {
		t.Run(name, func(t *testing.T) {
			d := &delegation{refused: c.refused}

			out := listed(t, &rows{pages: [][]any{{row("n1", "task", "comment", "none", "in_org")}}}, d)

			require.Len(t, out.Notices, 1)
			took := d.exchanges()
			scopes := make([][]string, 0, len(took))
			for _, e := range took {
				scopes = append(scopes, e.scope)
			}
			assert.Contains(t, scopes, c.scope)
		})
	}
}

// TestService_SaysHowTheSenderOfARowStands holds that the platform's
// word on the sender stands on the words quoted of the row,
// and that an email's row stays, which no list of mail holds.
func TestService_SaysHowTheSenderOfARowStands(t *testing.T) {
	outside := string(tasktool.StandingOutOfOrg)
	out := listed(t, &rows{pages: [][]any{{
		row("n1", "task", "comment", "none", outside),
		row("m1", "mail", "mail", "none", "in_org"), row("e1", "mail", "email", "none", ""),
	}}}, &delegation{})

	require.Len(t, out.Notices, 2)
	assert.Equal(t, []string{"n1", "e1"}, []string{out.Notices[0].ID, out.Notices[1].ID})
	stands := map[string]string{}
	for _, m := range out.Material {
		if m.What == "title" || m.What == "line" {
			stands[m.What+" "+m.Of] = m.Standing
		}
	}
	assert.Equal(t, map[string]string{
		"title n1": outside, "line n1": outside, "title e1": string(tasktool.StandingUnknown), "line e1": string(tasktool.StandingUnknown),
	}, stands)
}

// TestService_ReadsOnWhereMailFilledAPageOfRows holds that the pages are
// read on until 50 rows stand, and no further than three.
func TestService_ReadsOnWhereMailFilledAPageOfRows(t *testing.T) {
	page := func(id string) []any { return []any{row(id, "task", "comment", "none", "in_org")} }
	g := &rows{pages: [][]any{page("n1"), page("n2"), page("n3"), page("n4")}}

	out := listed(t, g, &delegation{})

	assert.Len(t, out.Notices, 3)
	assert.True(t, out.MoreNotices)
	assert.Equal(t, []string{"", "page1", "page2"}, g.asked)
}

// TestService_KeepsTheRowThatWaitsForTheBot holds that a row that is the
// bot's turn is answered though 50 stand before it.
func TestService_KeepsTheRowThatWaitsForTheBot(t *testing.T) {
	first := make([]any, 0, 49)
	for i := range 49 {
		first = append(first, row(fmt.Sprintf("n%d", i), "task", "comment", "none", "in_org"))
	}
	g := &rows{pages: [][]any{first, {
		row("later", "task", "comment", "none", "in_org"), row("over", "task", "comment", "none", "in_org"),
		row("turn", "task", "comment", "yours", "in_org"),
	}}}

	out := listed(t, g, &delegation{})

	require.Len(t, out.Notices, 50)
	assert.True(t, out.MoreNotices)
	assert.Equal(t, "turn", out.Notices[49].ID)
}
