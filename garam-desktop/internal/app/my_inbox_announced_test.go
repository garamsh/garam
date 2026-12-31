package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	inboxsqlite "github.com/garamsh/garam/garam-desktop/internal/inbox/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

type announced struct {
	pages map[string]account.OrgMailPage
	err   error
}

func (a announced) MyOrgMail(_ context.Context, _, token string) (account.OrgMailPage, error) {
	return a.pages[token], a.err
}

func inboxOfAnnouncements(t *testing.T, mail app.OrgMails, now time.Time) *app.MyInboxService {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return app.NewMyInboxService(inbox.Tasks{Store: ownRecords(t).Store, People: ownerAndBots{}},
		inboxsqlite.New(db), &orgInbox{}, movedTo{is: true}, func() time.Time { return now },
		app.WithAnnouncements(mail))
}

func TestMyInboxService_AnOrganizationsMailToEveryoneIsARowThatKeepsItsMarks(t *testing.T) {
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	mail := func(id string, at time.Time) account.OrgMail {
		return account.OrgMail{
			ID: id, Organization: "acme", OrganizationName: "Acme", SenderName: "Kim",
			Subject: "Holiday", Body: "We are closed.\nSee you.", SentAt: at,
		}
	}
	s := inboxOfAnnouncements(t, announced{pages: map[string]account.OrgMailPage{
		"":  {Mail: []account.OrgMail{mail("new", now.Add(-time.Hour))}, NextPageToken: "2"},
		"2": {Mail: []account.OrgMail{mail("old", now.AddDate(0, -1, 0)), mail("aged", now.AddDate(-2, 0, 0))}},
	}}, now)

	list := inboxList(t, s, false)
	require.Equal(t, []string{"pc:orgmail:new", "pc:orgmail:old"}, rowIDs(list.Rows))
	row := list.Rows[0]
	assert.Equal(t, "acme", row.Org)
	assert.Equal(t, "announcement", row.Of.Type)
	assert.Equal(t, "Holiday", row.Title)
	assert.Equal(t, "We are closed.", row.Line)
	assert.Equal(t, "none", row.Reply)
	assert.Equal(t, "We are closed.\nSee you.", row.Body)
	assert.False(t, row.Read)
	assert.Equal(t, 2, list.Unread)

	yes := true
	require.NoError(t, s.Mark(t.Context(), inbox.Marks{IDs: []string{"pc:orgmail:new"}, Read: &yes, Done: &yes}))
	assert.Equal(t, []string{"pc:orgmail:old"}, rowIDs(inboxList(t, s, false).Rows))
	done := inboxList(t, s, true)
	require.Equal(t, []string{"pc:orgmail:new"}, rowIDs(done.Rows))
	assert.True(t, done.Rows[0].Read)
}

func TestMyInboxService_SaysTheOrganizationsAreUnreadWhereTheirMailIs(t *testing.T) {
	s := inboxOfAnnouncements(t, announced{err: errors.New("no answer")}, time.Now())

	list := inboxList(t, s, false)

	assert.True(t, list.OrgsUnread)
	assert.False(t, list.PCUnread)
}
