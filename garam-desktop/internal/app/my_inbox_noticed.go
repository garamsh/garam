package app

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// PageNotices is what comments on this PC's pages tell the owner.
// document.TaskService over the personal Cowork is it.
type PageNotices interface {
	Notices(ctx context.Context, who string) ([]document.TaskNotice, error)
	ReadNotices(ctx context.Context, who string, ids []string, upTo string) error
}

// WithPageNotices has the Inbox list the comments on this PC's pages
// that tell the owner, which garam never sees.
func WithPageNotices(pages PageNotices) MyInboxOption {
	return func(s *MyInboxService) { s.pages = pages }
}

// noticeRows are the rows of those comments made since the time given. A
// notice of a task is left out: the task's own rows tell it.
func (s *MyInboxService) noticeRows(ctx context.Context, since time.Time) ([]inbox.Row, error) {
	if s.pages == nil {
		return nil, nil
	}
	notices, err := s.pages.Notices(ctx, participant.OwnerID)
	if err != nil {
		return nil, err
	}
	var rows []inbox.Row
	for _, n := range notices {
		if n.Comment == "" || n.At.Before(since) {
			continue
		}
		link := "page/" + n.Page + "#comment=" + n.Thread
		rows = append(rows, inbox.Row{
			ID: inbox.NoticeID(n.ID), At: n.At, Kind: "event", Link: link,
			Of: inbox.Subject{
				Type: "comment", ID: n.Comment, Mentioned: n.Kind == document.NoticeMentioned,
			},
			From: &inbox.Sender{
				ID: n.By.ID, Name: n.By.Name, Bot: !document.IsPerson(n.By.ID), Standing: "unknown",
			},
			Title: n.Title, Turn: inbox.TurnNone, Reply: "page", Preview: "read", Read: n.Read,
		})
	}
	return rows, nil
}
