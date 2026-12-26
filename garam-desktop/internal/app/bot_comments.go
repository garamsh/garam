package app

import (
	"context"
	"regexp"
	"sync/atomic"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// BotCommentPages are the owner's pages a bot may read what is said
// about: none of the bots' memory.
type BotCommentPages interface {
	TaskPage(ctx context.Context, id string) (document.TaskPage, error)
}

// BotComments is what this PC's bots read and write about the owner's
// pages. A bot reads both what this PC keeps and what is said on a
// page's shared copy, and writes on this PC alone: the copy holds its
// owner's name, and a bot's words there would read as theirs
// (ADR-0382).
type BotComments struct {
	pages    BotCommentPages
	own      OwnComments
	tasks    *document.TaskService
	people   participant.Service
	comments atomic.Pointer[CoworkCommentService]
}

var _ bottool.OwnersComments = (*BotComments)(nil)

// NewBotComments returns the comments of pages, kept in own, with the
// notices tasks answers and the names of people. They are reached once
// Through is told.
func NewBotComments(
	pages BotCommentPages, own OwnComments, tasks *document.TaskService, people participant.Service,
) *BotComments {
	return &BotComments{pages: pages, own: own, tasks: tasks, people: people}
}

// Through has b read and write through s, which the owner's screens go
// through too, so a share does not begin or end under a bot's comment.
func (b *BotComments) Through(s *CoworkCommentService) { b.comments.Store(s) }

// errStarting is a call before the app has started.
var errStarting = errorx.New(errorx.KindUnavailable, "the app is still starting")

// open answers the page and what reads what is said about it.
func (b *BotComments) open(ctx context.Context, page string) (*CoworkCommentService, document.TaskPage, error) {
	p, err := b.pages.TaskPage(ctx, page)
	if err != nil {
		return nil, document.TaskPage{}, err
	}
	if p.Trashed {
		return nil, document.TaskPage{}, document.ErrTrashed
	}
	s := b.comments.Load()
	if s == nil {
		return nil, document.TaskPage{}, errStarting
	}
	return s, p, nil
}

// Title implements bottool.Comments.
func (b *BotComments) Title(ctx context.Context, _, page string) (string, error) {
	_, p, err := b.open(ctx, page)
	return p.Title, err
}

// commentID is what names a conversation. The one a bot names on a copy
// is sent, so it is held to what an ID is and carries no words.
var commentID = regexp.MustCompile(`^[0-9A-Za-z:_-]{1,64}$`)

// List implements bottool.Comments.
func (b *BotComments) List(
	ctx context.Context, _ string, on document.CommentedPage, q document.CommentQuery,
) (document.CommentList, error) {
	s, _, err := b.open(ctx, on.Page)
	if err != nil {
		return document.CommentList{}, err
	}
	if q.Thread != "" && !commentID.MatchString(q.Thread) {
		return document.CommentList{}, document.ErrUnknownComment
	}
	out, err := s.CoworkComments(ctx, on, q)
	if err != nil {
		return document.CommentList{}, err
	}
	for i := range out.Threads {
		b.named(ctx, &out.Threads[i].First)
	}
	for i := range out.Comments {
		b.named(ctx, &out.Comments[i])
	}
	return out, nil
}

// named gives c the name of the participant that wrote it, where this
// PC kept none.
func (b *BotComments) named(ctx context.Context, c *document.Comment) {
	if c.Name != "" {
		return
	}
	if p, err := b.people.Resolve(ctx, c.Author); err == nil {
		c.Name = p.Name
	}
}

// Blocks implements bottool.Comments.
func (b *BotComments) Blocks(ctx context.Context, _, page string) ([]document.CommentBlock, error) {
	_, p, err := b.open(ctx, page)
	if err != nil {
		return nil, err
	}
	return document.CommentBlocks(p.Version, p.Body), nil
}

// here refuses the conversation id where it is on the page's copy. The
// page is held.
func here(ctx context.Context, s *CoworkCommentService, on document.CommentedPage, id string) error {
	_, shared, err := s.shares.state(ctx, on.Page)
	if err != nil {
		return err
	}
	remote, err := s.onCopy(ctx, on, id, shared)
	if err == nil && remote {
		return bottool.ErrOnCopy
	}
	return err
}

// Add implements bottool.Comments. What a bot says is kept on this PC,
// on a page that is shared too.
func (b *BotComments) Add(
	ctx context.Context, bot string, on document.CommentedPage, d document.CommentDraft,
) (document.Comment, error) {
	s, _, err := b.open(ctx, on.Page)
	if err != nil {
		return document.Comment{}, err
	}
	defer s.shares.lock(on.Page)()
	if d.Thread != "" {
		if err := here(ctx, s, on, d.Thread); err != nil {
			return document.Comment{}, err
		}
	}
	out, err := b.own.AddComment(ctx, bot, on.Page, d)
	if err != nil {
		return document.Comment{}, err
	}
	out.Unshared = true
	s.changed(on.Page)
	return out, nil
}

// Resolve implements bottool.Comments.
func (b *BotComments) Resolve(
	ctx context.Context, bot string, on document.CommentedPage, id string, resolved bool,
) error {
	s, _, err := b.open(ctx, on.Page)
	if err != nil {
		return err
	}
	defer s.shares.lock(on.Page)()
	if err := here(ctx, s, on, id); err != nil {
		return err
	}
	if _, err := b.own.ChangeComment(ctx, bot, on.Page, id, document.CommentChange{Resolved: &resolved}); err != nil {
		return err
	}
	s.changed(on.Page)
	return nil
}

// Commented implements bottool.OwnersComments. A page that is gone
// holds none.
func (b *BotComments) Commented(ctx context.Context, page, key string) (bool, error) {
	ok, err := b.own.HoldsComment(ctx, page, key)
	if errorx.KindOf(err) == errorx.KindNotFound {
		return false, nil
	}
	return ok, err
}

// Here implements bottool.OwnersComments.
func (b *BotComments) Here(ctx context.Context, who string) error {
	_, err := b.people.Resolve(ctx, who)
	return err
}

// maxNotices is how many notices a bot is answered at once.
const maxNotices = 50

// Notices implements bottool.Comments.
func (b *BotComments) Notices(ctx context.Context, bot string, unread bool) ([]document.TaskNotice, bool, error) {
	all, err := b.tasks.Notices(ctx, bot)
	if err != nil {
		return nil, false, err
	}
	out := []document.TaskNotice{}
	for _, n := range all {
		if unread && n.Read {
			continue
		}
		if len(out) == maxNotices {
			return out, true, nil
		}
		out = append(out, n)
	}
	return out, false, nil
}

// ReadNotices implements bottool.Comments.
func (b *BotComments) ReadNotices(ctx context.Context, bot string, ids []string) error {
	return b.tasks.ReadNotices(ctx, bot, ids, "")
}
