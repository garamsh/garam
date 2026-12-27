package app

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// Ending a page's last share takes it from its recipients, brings what
// they left on the copy to this PC, and only then deletes the copy
// (ADR-0379 decision 8). Each step leaves every conversation in one
// place at least, and done again it keeps none twice.

// unshareTries is how often a copy that is being written on is read
// before the share is left for the person to end again.
const unshareTries = 5

// errCopyMoved says the copy changed while its conversations were read.
var errCopyMoved = errors.New("the shared page changed while it was read")

// unshare ends the sharing of the page id, recorded as state where it
// is shared. Where it fails after the recipients are gone, the copy and
// the record of it stay. The page is held, and the account is the
// sharer's.
func (s *CoworkShareService) unshare(ctx context.Context, id string, state document.ShareState, shared bool) error {
	_, err := s.copies.SetSharedCopyShares(ctx, id, nil)
	if errorx.KindOf(err) == errorx.KindNotFound {
		return s.ended(ctx, id, state)
	}
	if err != nil {
		return err
	}
	err = s.bringHome(ctx, id, state, shared)
	// Signed out, the screen asks for the sign-in, not for a retry.
	if err != nil && errorx.KindOf(err) != errorx.KindUnauthenticated {
		return errorx.WrapWithCode(err, "cowork.comments_not_home",
			"no one else reads the page now, but its comments did not all come to this PC", nil,
			errorx.KindFailedPrecondition)
	}
	if err != nil {
		return err
	}
	// A copy found gone on the way was this account's answer only if the
	// account still is.
	return s.ended(ctx, id, state)
}

// gone keeps that the page has no copy any more. The page is held.
func (s *CoworkShareService) gone(ctx context.Context, id string) error {
	if err := s.own.CopyGone(ctx, id); err != nil {
		return err
	}
	return s.states.Forget(ctx, id)
}

// bringHome takes in the copy's last words, keeps its conversations on
// this PC and deletes the copy, reading again where it was written on
// meanwhile.
func (s *CoworkShareService) bringHome(ctx context.Context, id string, state document.ShareState, shared bool) error {
	for range unshareTries {
		c, err := s.copies.SharedCopy(ctx, id)
		if errorx.KindOf(err) == errorx.KindNotFound {
			return nil
		}
		if err != nil {
			return err
		}
		if shared {
			n, err := s.pages.PageNode(ctx, id)
			if err != nil {
				return err
			}
			if _, state, err = s.takeIn(ctx, n, state, c); err != nil {
				return err
			}
			if err := s.states.Keep(ctx, id, state); err != nil {
				return err
			}
		}
		threads, revision, err := s.copied(ctx, c)
		if errors.Is(err, errCopyMoved) {
			continue
		}
		if err != nil {
			return err
		}
		// Others' words come home with the page and its conversations.
		if err := s.marks.MarkItems(ctx, []string{id}, message.MarkOutside); err != nil {
			return err
		}
		if err := s.own.BringHome(ctx, id, inward(c.Body), threads); err != nil {
			return err
		}
		err = s.copies.DeleteSharedCopy(ctx, id, &revision)
		if !errors.Is(err, document.ErrCopyComments) {
			return err
		}
	}
	return document.ErrCopyComments
}

// copied reads every conversation on the copy c, open and resolved, and
// the revision they were read at. A server that keeps no conversations
// is ErrUnsupported: its copy is not deleted.
func (s *CoworkShareService) copied(ctx context.Context, c document.SharedCopy) ([]document.CopiedThread, int64, error) {
	on := document.CommentedPage{Page: c.Source}
	var threads []document.CommentThread
	var revision *int64
	for _, resolved := range []bool{false, true} {
		q := document.CommentQuery{Resolved: resolved}
		for {
			list, err := s.copies.ListComments(ctx, on, q)
			if err != nil {
				return nil, 0, err
			}
			if list.Threads == nil {
				return nil, 0, document.ErrUnsupported
			}
			if revision == nil {
				revision = &list.Revision
			}
			if list.Version != 0 && list.Version != c.Version {
				return nil, 0, errCopyMoved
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
				return nil, 0, errCopyMoved
			}
			if err != nil {
				return nil, 0, err
			}
			copied.Comments = append(copied.Comments, list.Comments...)
			if q.After = list.Next; q.After == "" {
				break
			}
		}
		out = append(out, copied)
	}
	return out, *revision, s.ownAuthor(ctx, out)
}

// ownAuthor writes what the person said on the copy as the owner of the
// page, which is who they are on this PC.
func (s *CoworkShareService) ownAuthor(ctx context.Context, threads []document.CopiedThread) error {
	if len(threads) == 0 {
		return nil
	}
	me, err := s.copies.Who(ctx)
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
