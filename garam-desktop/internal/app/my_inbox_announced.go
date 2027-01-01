package app

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
)

// announcedPages is how many pages of the organizations' mail one list
// reads at most.
const announcedPages = 5

// WithAnnouncements has the Inbox list what organizations mailed every
// member (ADR-0282), as rows that take no reply.
func WithAnnouncements(mail OrgMails) MyInboxOption {
	return func(s *MyInboxService) { s.mail = mail }
}

// announcements are the rows of that mail of the last year, with the
// reader's marks: unread until marked.
func (s *MyInboxService) announcements(ctx context.Context) ([]inbox.Row, error) {
	if s.mail == nil {
		return nil, nil
	}
	bounded, cancel := context.WithTimeout(ctx, orgListWait)
	defer cancel()
	since := s.now().AddDate(-inboxKept, 0, 0)
	var rows []inbox.Row
	token := ""
	for range announcedPages {
		page, err := s.mail.MyOrgMail(bounded, "", token)
		if err != nil {
			return nil, err
		}
		for _, m := range page.Mail {
			if m.SentAt.Before(since) {
				continue
			}
			id := inbox.AnnouncementID(m.ID)
			rows = append(rows, inbox.Row{
				ID: id, Org: m.Organization, OrgName: m.OrganizationName, At: m.SentAt,
				Kind: "mail", Link: id, Of: inbox.Subject{Type: "announcement", ID: m.ID},
				From:  &inbox.Sender{ID: "orgmail:" + m.Organization, Name: m.SenderName, Standing: "in_org"},
				Title: inbox.FirstLine(m.Subject), Line: inbox.FirstLine(m.Body), Body: m.Body,
				Turn: inbox.TurnNone, Reply: "none", Preview: "read",
			})
		}
		token = page.NextPageToken
		older := slices.ContainsFunc(page.Mail, func(m account.OrgMail) bool { return m.SentAt.Before(since) })
		if token == "" || older {
			break
		}
	}
	marks, err := s.marks.Marks(ctx)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		m := marks[rows[i].ID]
		rows[i].Read, rows[i].Done = m.Read, m.Done
		if !m.Later.IsZero() {
			rows[i].Later = &m.Later
		}
	}
	return rows, nil
}
