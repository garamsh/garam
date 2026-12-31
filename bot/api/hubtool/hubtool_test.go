package hubtool_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
)

// linking is a Cowork whose page p links links others.
type linking struct {
	hubtool.Cowork
	links int
	reads int
}

func (l *linking) Node(_ context.Context, id string) (hubtool.Node, error) {
	l.reads++
	n := hubtool.Node{ID: id, Name: id, Type: hubtool.NodePage}
	if id == "p" {
		for i := range l.links {
			n.Body += fmt.Sprintf("[n](node:n%d) ", i)
		}
	}
	return n, nil
}

func (*linking) Backlinks(context.Context, string) ([]hubtool.Node, error) { return nil, nil }

func TestCall_ReadsFiftyOfTheNodesAPageLinksAndSaysHowManyMore(t *testing.T) {
	for links, more := range map[int]string{50: "", 53: "(It links 3 more, not listed"} {
		c := &linking{links: links}

		a, err := hubtool.Call(t.Context(), hubtool.Place{Cowork: c}, hubtool.ReadNode, json.RawMessage(`{"id":"p"}`))

		require.NoError(t, err)
		assert.Equal(t, 51, c.reads)
		assert.Equal(t, 50, strings.Count(a.Text, "\n- [n"))
		if more == "" {
			assert.NotContains(t, a.Text, "It links")
		} else {
			assert.Contains(t, a.Text, more)
		}
	}
}

func TestCall_RefusesWhatThePlaceDoesNotReachAndAnyOtherToolItDoesNotServe(t *testing.T) {
	for name, want := range map[string]string{
		hubtool.SendMail: "the hub reaches no messages for you", hubtool.ListContacts: "the hub reaches no contacts for you", hubtool.ReadNode: hubtool.ErrNoCowork.Error(),
		hubtool.ListComments: hubtool.ErrNoCowork.Error(), "create_bot": `the hub serves no tool "create_bot"`,
	} {
		_, err := hubtool.Call(t.Context(), hubtool.Place{}, name, json.RawMessage(`{}`))
		assert.EqualError(t, err, want, name)
	}
}

// sought is Contacts that keeps the searches it is asked for.
type sought struct {
	hubtool.Contacts
	all []hubtool.ContactSearch
}

func (s *sought) Find(_ context.Context, search hubtool.ContactSearch) (hubtool.ContactsFound, error) {
	s.all = append(s.all, search)
	return hubtool.ContactsFound{}, nil
}

func TestCall_RefusesASearchPastItsBoundsBeforeItIsMade(t *testing.T) {
	const wordings = "query is one to five wordings, each of 1 to 200 characters"
	long := strings.Repeat("환", 200)
	for arguments, want := range map[string]string{
		`{}`:                                  "give what to look for in query, a team to look in, or both",
		`{"kind":"bot"}`:                      "give what to look for in query, a team to look in, or both",
		`{"query":["a"," "]}`:                 wordings,
		`{"query":["a","b","c","d","e","f"]}`: wordings,
		`{"query":["` + long + `환"]}`:         wordings,
		`{"query":["a"],"kind":"product"}`:    "kind is person, bot or team",
		`{"query":["a","b","c","d","` + long + `"],"kind":"team"}`: "",
	} {
		s := &sought{}
		_, err := hubtool.Call(t.Context(), hubtool.Place{Contacts: s}, hubtool.FindContacts, json.RawMessage(arguments))
		if want == "" {
			require.NoError(t, err, arguments)
			assert.Equal(t, []hubtool.ContactSearch{{Wordings: []string{"a", "b", "c", "d", long}, Kind: "team"}}, s.all)
			continue
		}
		assert.EqualError(t, err, want, arguments)
		assert.Empty(t, s.all, arguments)
	}
}

// TestTools_AreEachServedOnceWithASchemaThatTakesNothingElse holds that no tool shares a name with a task's
// and that each refuses an argument of no name of its own, so none names who calls.
func TestTools_AreEachServedOnceWithASchemaThatTakesNothingElse(t *testing.T) {
	seen := map[string]bool{}
	for _, tool := range append(tasktool.Tools(), hubtool.Tools()...) {
		assert.False(t, seen[tool.Name], tool.Name)
		seen[tool.Name] = true
		var schema struct {
			Type                 string `json:"type"`
			AdditionalProperties *bool  `json:"additionalProperties"`
		}
		require.NoError(t, json.Unmarshal(tool.Schema, &schema), tool.Name)
		assert.Equal(t, "object", schema.Type, tool.Name)
		require.NotNil(t, schema.AdditionalProperties, tool.Name)
		assert.False(t, *schema.AdditionalProperties, tool.Name)
	}
}

// mailbox is Messages with one mail of the bot's own, whose teams' mail is received or fails.
type mailbox struct {
	hubtool.Messages
	received []hubtool.Mail
	more     bool
	err      error
	moreOwn  bool
}

func (m mailbox) Inbox(context.Context) ([]hubtool.Mail, bool, error) {
	return []hubtool.Mail{{ID: "own", From: "grn:acme/iam/user/kim", Body: "Now?"}}, m.moreOwn, nil
}

func (m mailbox) TeamMail(context.Context) ([]hubtool.Mail, bool, error) {
	return m.received, m.more, m.err
}

func TestCall_ListsTheBotsOwnMailWhereThatOfItsTeamsIsManyOrCannotBeRead(t *testing.T) {
	list := func(m mailbox) (out struct {
		Mail, TeamMail []struct{ ID string }
		MoreTeamMail   bool
		MoreMail       bool
		TeamMailUnread string
	}) {
		a, err := hubtool.Call(t.Context(), hubtool.Place{Messages: m}, hubtool.ListInbox, json.RawMessage(`{}`))
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal([]byte(a.Text), &out))
		require.Len(t, out.Mail, 1)
		return out
	}
	away := list(mailbox{err: errors.New("garam is away")})
	assert.Contains(t, away.TeamMailUnread, "garam is away")
	assert.Empty(t, away.TeamMail)
	assert.False(t, away.MoreMail)
	assert.True(t, list(mailbox{moreOwn: true}).MoreMail)

	var many []hubtool.Mail
	for i := range 51 {
		many = append(many, hubtool.Mail{ID: fmt.Sprint(i), Team: &hubtool.MailTeam{ID: "grn:acme/iam/group/pay", State: hubtool.TeamMailWaits}})
	}
	all := list(mailbox{received: many[:50]})
	assert.Len(t, all.TeamMail, 50)
	assert.False(t, all.MoreTeamMail)
	assert.True(t, list(mailbox{received: many[:1], more: true}).MoreTeamMail, "more than the place read")
	all = list(mailbox{received: many})
	assert.Len(t, all.TeamMail, 50)
	assert.True(t, all.MoreTeamMail)
}

func TestOrgMail_SaysWhoseAnswerCanNotBeAnswered(t *testing.T) {
	var m hubtool.OrgMail
	require.NoError(t, json.Unmarshal([]byte(`{"id":"m1","person":"grn:acme/iam/group/pay","team":{"id":"grn:acme/iam/group/pay","side":"from","byGaram":true}}`), &m))
	assert.Equal(t, hubtool.TeamMailClosed, m.Mail().Team.State)
	assert.Empty(t, hubtool.Received([]hubtool.OrgMail{m}))
}
