package app

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// Ending a page's last share deletes its copy and the conversations on
// it, so this PC reads them and keeps them first (ADR-0379 decision 8).
// Each step leaves them in one place at least, and done again it keeps
// none twice.

// unshareTries is how often a copy that is being written on is read
// before the share is left for the person to end again.
const unshareTries = 5

// errCopyMoved says the copy changed while its conversations were read.
var errCopyMoved = errors.New("the shared page changed while it was read")

// unshare brings the conversations of the page's copy home, and only
// then deletes the copy. Where it fails the copy and the sharing stay.
func (s *CoworkShareService) unshare(ctx context.Context, id string) error {
	err := s.bringHome(ctx, id)
	// Signed out, the screen asks for the sign-in, not for a retry.
	if err != nil && errorx.KindOf(err) != errorx.KindUnauthenticated {
		return errorx.WrapWithCode(err, "cowork.comments_not_home",
			"the page stays shared: its comments did not all come to this PC", nil, errorx.KindFailedPrecondition)
	}
	if err != nil {
		return err
	}
	return s.gone(ctx, id)
}

// gone keeps that the page has no copy any more.
func (s *CoworkShareService) gone(ctx context.Context, id string) error {
	if err := s.own.CopyGone(ctx, id); err != nil {
		return err
	}
	return s.states.Forget(ctx, id)
}

// bringHome keeps the copy's conversations on this PC and deletes the
// copy, reading again where it was written on meanwhile.
func (s *CoworkShareService) bringHome(ctx context.Context, id string) error {
	for range unshareTries {
		c, err := s.copies.SharedCopy(ctx, id)
		if errorx.KindOf(err) == errorx.KindNotFound {
			return nil
		}
		if err != nil {
			return err
		}
		threads, revision, err := s.copied(ctx, c)
		if errors.Is(err, errCopyMoved) {
			continue
		}
		if err != nil {
			return err
		}
		if err := s.own.BringHome(ctx, id, c.Body, threads); err != nil {
			return err
		}
		err = s.copies.DeleteSharedCopy(ctx, id, revision)
		if !errors.Is(err, document.ErrCopyComments) {
			return err
		}
	}
	return document.ErrCopyComments
}

// copied reads every conversation on the copy c, open and resolved, and
// the revision they were read at, nil from a server that keeps none.
func (s *CoworkShareService) copied(ctx context.Context, c document.SharedCopy) ([]document.CopiedThread, *int64, error) {
	on := document.CommentedPage{Page: c.Source}
	var threads []document.CommentThread
	var revision *int64
	for _, resolved := range []bool{false, true} {
		q := document.CommentQuery{Resolved: resolved}
		for {
			list, err := s.copies.ListComments(ctx, on, q)
			// A server from before conversations has the copy's comments
			// alone, which the copy itself answers.
			if document.Coded(err, document.CodeUnsupported) || err == nil && list.Threads == nil && len(c.Comments) > 0 {
				out := flat(c.Comments)
				return out, nil, s.ownAuthor(ctx, out)
			}
			if err != nil {
				return nil, nil, err
			}
			if list.Threads == nil {
				return nil, nil, nil
			}
			if revision == nil {
				revision = &list.Revision
			}
			if list.Version != 0 && list.Version != c.Version {
				return nil, nil, errCopyMoved
			}
			threads = append(threads, list.Threads...)
			if q.After = list.Next; q.After == "" {
				break
			}
		}
	}
	out := make([]document.CopiedThread, 0, len(threads))
	for _, t := range threads {
		copied := document.CopiedThread{Thread: t}
		q := document.CommentQuery{Thread: t.ID}
		for {
			list, err := s.copies.ListComments(ctx, on, q)
			if document.Coded(err, document.CodeUnknownComment) {
				return nil, nil, errCopyMoved
			}
			if err != nil {
				return nil, nil, err
			}
			copied.Comments = append(copied.Comments, list.Comments...)
			if q.After = list.Next; q.After == "" {
				break
			}
		}
		out = append(out, copied)
	}
	return out, revision, s.ownAuthor(ctx, out)
}

// flat makes each comment of a server without conversations one of its
// own, about the page as a whole.
func flat(comments []document.Comment) []document.CopiedThread {
	out := make([]document.CopiedThread, 0, len(comments))
	for _, m := range comments {
		out = append(out, document.CopiedThread{
			Thread:   document.CommentThread{ID: m.ID, First: m, Count: 1, LastAt: m.At},
			Comments: []document.Comment{m},
		})
	}
	return out
}

// ownAuthor writes what the person said on the copy as the owner of the
// page, which is who they are on this PC.
func (s *CoworkShareService) ownAuthor(ctx context.Context, threads []document.CopiedThread) error {
	if len(threads) == 0 {
		return nil
	}
	me, err := s.copies.Me(ctx)
	if err != nil {
		return err
	}
	mine := func(id *string) {
		if *id == me.ID {
			*id = participant.OwnerID
		}
	}
	for _, t := range threads {
		for i := range t.Comments {
			mine(&t.Comments[i].Author)
		}
		if t.Thread.First.Resolved != nil {
			mine(&t.Thread.First.Resolved.By.ID)
		}
	}
	return nil
}
