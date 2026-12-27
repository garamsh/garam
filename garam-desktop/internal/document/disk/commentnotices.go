package disk

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// What a comment on a page of this PC tells whom (ADR-0379 decision 8):
// one notice for each comment and participant, kept sealed beside the
// conversations.

type commentNotice struct {
	ID      string     `json:"id"`
	Who     string     `json:"who"`
	Comment string     `json:"comment"`
	Kind    string     `json:"kind"`
	By      string     `json:"by"`
	At      time.Time  `json:"at"`
	ReadAt  *time.Time `json:"readAt,omitempty"`
}

// mentioned is whom body mentions but writer, who is told nothing of
// their own words.
func mentioned(body, writer string) map[string]bool {
	out := map[string]bool{}
	for _, who := range document.Mentions(body) {
		if who != writer {
			out[who] = true
		}
	}
	return out
}

// answered is whom the comment j of conversation i answers: whoever has
// a comment before it there, but its writer.
func (c *conversations) answered(i, j int) map[string]bool {
	thread := c.Threads[i].Comments
	out := map[string]bool{}
	for _, m := range thread[:j] {
		if !m.Deleted && m.Author != thread[j].Author {
			out[m.Author] = true
		}
	}
	return out
}

func (c *conversations) notify(i, j int, who, kind string, at time.Time) {
	m := c.Threads[i].Comments[j]
	c.Notices = append(c.Notices, commentNotice{
		ID: uuid.NewString(), Who: who, Comment: m.ID, Kind: kind, By: m.Author, At: at,
	})
}

// tell tells of the new comment j of conversation i: a mention, or else
// a reply.
func (c *conversations) tell(i, j int) {
	m := c.Threads[i].Comments[j]
	told := mentioned(m.Body, m.Author)
	for who := range told {
		c.notify(i, j, who, document.NoticeMentioned, m.At)
	}
	for who := range c.answered(i, j) {
		if !told[who] {
			c.notify(i, j, who, document.NoticeReplied, m.At)
		}
	}
}

// retell follows the comment j of conversation i from the words was to
// those it has: whom they newly mention is told, and whom they dropped
// is not, but of a reply to them.
func (c *conversations) retell(i, j int, was string) {
	m := c.Threads[i].Comments[j]
	before, now := mentioned(was, m.Author), mentioned(m.Body, m.Author)
	replied := c.answered(i, j)
	c.Notices = slices.DeleteFunc(c.Notices, func(n commentNotice) bool {
		if n.Comment != m.ID {
			return false
		}
		newly := now[n.Who] && !before[n.Who]
		return newly || before[n.Who] && !now[n.Who] && !replied[n.Who]
	})
	for k, n := range c.Notices {
		if n.Comment == m.ID && before[n.Who] && !now[n.Who] {
			c.Notices[k].Kind = document.NoticeReplied
		}
	}
	for who := range now {
		if !before[who] {
			c.notify(i, j, who, document.NoticeMentioned, *m.EditedAt)
		}
	}
}

// CommentNotices implements document.TaskPages. A page whose comments do
// not open tells nothing.
func (s *Store) CommentNotices(_ context.Context, who string) ([]document.TaskNotice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	out := []document.TaskNotice{}
	memory := s.reservedID("memory")
	for _, p := range s.pages {
		if p.Reserved != "" || isTemplate(p) || s.within(p, memory) || s.trashed(p) {
			continue
		}
		c, err := s.load(p.ID)
		if err != nil {
			slog.Warn("a page's comments do not open", "page", p.ID, "error", err)
			continue
		}
		for _, n := range c.Notices {
			i, _, ok := c.find(n.Comment)
			if n.Who != who || !ok {
				continue
			}
			out = append(out, document.TaskNotice{
				ID: n.ID, Page: p.ID, Comment: n.Comment, Thread: c.Threads[i].id(), Title: p.Title,
				Kind: n.Kind, By: document.TaskPerson{ID: n.By}, At: n.At, Read: n.ReadAt != nil,
			})
		}
	}
	return out, nil
}

// ReadCommentNotices implements document.TaskPages.
func (s *Store) ReadCommentNotices(_ context.Context, who string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return err
	}
	for id := range s.pages {
		c, err := s.load(id)
		if err != nil {
			continue
		}
		out := c.clone()
		moved := false
		for k, n := range out.Notices {
			if n.Who == who && n.ReadAt == nil && slices.Contains(ids, n.ID) {
				out.Notices[k].ReadAt, moved = ptr(s.now().UTC()), true
			}
		}
		if moved {
			if err := s.save(id, out); err != nil {
				return err
			}
		}
	}
	return nil
}
