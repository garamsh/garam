package app

import (
	"cmp"
	"context"
	"slices"
	"unicode/utf16"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// The comments of a Cowork page (ADR-0379). An organization's page and
// one shared with the person keep them on the platform. The person's
// own page keeps them on this PC; while it is shared, conversations
// begin on its copy and the page shows both. A comment wakes no bot.

// CommentCalls are the platform's comments of a page, as the signed-in
// account reaches them: on names an organization's page, one shared
// with the person, or with neither the copy of the person's own page.
type CommentCalls interface {
	ListComments(ctx context.Context, on document.CommentedPage, q document.CommentQuery) (document.CommentList, error)
	AddComment(ctx context.Context, on document.CommentedPage, draft document.CommentDraft) (document.Comment, error)
	ChangeComment(ctx context.Context, on document.CommentedPage, id string, change document.CommentChange) (document.Comment, error)
	DeleteComment(ctx context.Context, on document.CommentedPage, id string) error
}

// OwnComments are the conversations this PC keeps on the person's own
// pages.
type OwnComments interface {
	Conversations(ctx context.Context, page string, q document.CommentQuery) (document.CommentList, error)
	HoldsComment(ctx context.Context, page, id string) (bool, error)
	AddComment(ctx context.Context, author, page string, draft document.CommentDraft) (document.Comment, error)
	ChangeComment(ctx context.Context, who, page, id string, change document.CommentChange) (document.Comment, error)
	DeleteComment(ctx context.Context, who, page, id string) error
	BringHome(ctx context.Context, page, copyBody string, threads []document.CopiedThread) error
	CopyStays(ctx context.Context, page string) error
	SetAsideComments(ctx context.Context, page string) error
	CopyState(ctx context.Context, page string, state document.CommentsState) (bool, error)
	CopyGone(ctx context.Context, page string) error
	PageText(ctx context.Context, page string, version int) (string, error)
	PageDeleted(ctx context.Context, page string) (bool, error)
}

// CoworkCommentService reads and writes the comments of a Cowork page
// for the person.
type CoworkCommentService struct{ shares *CoworkShareService }

// NewCoworkCommentService returns the service over what shares keeps
// and calls.
func NewCoworkCommentService(shares *CoworkShareService) *CoworkCommentService {
	return &CoworkCommentService{shares: shares}
}

// personal says whether on is a page of this PC.
func personal(on document.CommentedPage) bool { return on.Space == "" && on.Share == "" }

// onCopy says whether the comment id of a page of this PC is kept on
// its copy, as the caller states it in on.Unshared. A caller that does
// not know, or states what is not so, is answered ErrUnknownComment:
// nothing is guessed, so no words this PC holds are sent for want of a
// comment here.
func (s *CoworkCommentService) onCopy(ctx context.Context, on document.CommentedPage, id string, shared bool) (bool, error) {
	if on.Unshared == nil {
		return false, document.ErrUnknownComment
	}
	held, err := s.shares.own.HoldsComment(ctx, on.Page, id)
	if err != nil {
		return false, err
	}
	if *on.Unshared != held || !*on.Unshared && !shared {
		return false, document.ErrUnknownComment
	}
	return !held, nil
}

// copyOf refuses to read the page's copy for an account that does not
// share it.
func (s *CoworkCommentService) copyOf(ctx context.Context, page string) error {
	defer s.shares.lock(page)()
	state, shared, err := s.shares.state(ctx, page)
	if err != nil || !shared {
		return err
	}
	_, err = s.shares.sharer(ctx, page, state)
	return err
}

func (s *CoworkCommentService) changed(page string) {
	s.shares.emit(CoworkChanged, CoworkNamed{Node: page})
}

// CoworkComments answers one page of the conversations q picks. Those
// this PC holds of its own page are marked as not shared, and a shared
// page answers them with the first page of its copy's. Where one of the
// two cannot be read, the other is answered and says so. Reading one
// conversation, on.Unshared says which it is.
func (s *CoworkCommentService) CoworkComments(ctx context.Context, on document.CommentedPage, q document.CommentQuery) (document.CommentList, error) {
	if !personal(on) {
		return s.shares.copies.ListComments(ctx, on, q)
	}
	_, shared, err := s.shares.state(ctx, on.Page)
	if err != nil {
		return document.CommentList{}, err
	}
	remote := false
	if q.Thread != "" {
		remote, err = s.onCopy(ctx, on, q.Thread, shared)
		// Reading sends no words, so what the caller states is enough
		// where the comments here do not open.
		if document.Coded(err, document.CodeDamagedComments) && shared && !*on.Unshared {
			remote, err = true, nil
		}
		if err != nil {
			return document.CommentList{}, err
		}
	}
	mine := document.CommentList{Threads: []document.CommentThread{}, Comments: []document.Comment{}}
	var ownUnread *document.Unread
	if !remote {
		own, err := s.shares.own.Conversations(ctx, on.Page, q)
		switch {
		case err == nil:
			mine = own
		case shared && q.Thread == "" && document.Coded(err, document.CodeDamagedComments):
			ownUnread = unread(err)
		default:
			return document.CommentList{}, err
		}
		for i := range mine.Threads {
			mine.Threads[i].Unshared = true
		}
		if q.Thread != "" && len(mine.Threads) == 0 {
			return document.CommentList{}, document.ErrUnknownComment
		}
		if !shared || q.Thread != "" {
			return mine, nil
		}
	}
	out, err := s.readCopy(ctx, on, q)
	if err != nil {
		if remote || q.After != "" || ownUnread != nil {
			return document.CommentList{}, err
		}
		mine.CopyUnread = unread(err)
		return mine, nil
	}
	if remote {
		return out, nil
	}
	out.OwnUnread = ownUnread
	out.Revision += mine.Revision
	if q.After != "" {
		return out, nil
	}
	out.Threads = append(out.Threads, mine.Threads...)
	slices.SortStableFunc(out.Threads, func(a, b document.CommentThread) int { return b.LastAt.Compare(a.LastAt) })
	out.Comments = append(out.Comments, mine.Comments...)
	slices.SortStableFunc(out.Comments, func(a, b document.Comment) int {
		return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// unread says why err left a part of a list out.
func unread(err error) *document.Unread {
	code, params, _ := errorx.CodeOf(err)
	return &document.Unread{Code: code, Account: params["account"], Status: statusOf(err)}
}

func (s *CoworkCommentService) readCopy(ctx context.Context, on document.CommentedPage, q document.CommentQuery) (document.CommentList, error) {
	if err := s.copyOf(ctx, on.Page); err != nil {
		return document.CommentList{}, err
	}
	return s.copyComments(ctx, on, q)
}

// SetAsideCoworkComments moves a page's comments that do not open out
// of the way, for a person who confirms it. Their file is kept.
func (s *CoworkCommentService) SetAsideCoworkComments(ctx context.Context, page string) error {
	defer s.shares.lock(page)()
	if err := s.shares.own.SetAsideComments(ctx, page); err != nil {
		return err
	}
	s.changed(page)
	return nil
}

// copyComments reads the copy's conversations with their places in the
// body of the page on this PC, which the screen shows.
func (s *CoworkCommentService) copyComments(ctx context.Context, on document.CommentedPage, q document.CommentQuery) (document.CommentList, error) {
	out, err := s.shares.copies.ListComments(ctx, on, q)
	if err != nil {
		return document.CommentList{}, err
	}
	n, err := s.shares.pages.PageNode(ctx, on.Page)
	if err != nil {
		return document.CommentList{}, err
	}
	placed := slices.ContainsFunc(out.Threads, func(t document.CommentThread) bool {
		return t.Place != nil && t.Place.Start != nil
	})
	if placed {
		c, err := s.shares.copies.SharedCopy(ctx, on.Page)
		if err != nil {
			return document.CommentList{}, err
		}
		body, err := s.shares.own.PageText(ctx, on.Page, 0)
		if err != nil {
			return document.CommentList{}, err
		}
		for _, t := range out.Threads {
			if t.Place == nil || t.Place.Start == nil || t.Place.End == nil {
				continue
			}
			// Offsets in a body since replaced say nothing of this one.
			at, ok := cowork.Span{}, false
			if out.Version == 0 || out.Version == c.Version {
				span, quote := document.CarriedPlace(c.Body, body, *t.Place)
				at, ok = cowork.Hold(body, span, quote)
			}
			t.Place.Start, t.Place.End = nil, nil
			if ok {
				t.Place.Start, t.Place.End = &at.Start, &at.End
			}
		}
	}
	out.Version = n.Version
	return out, nil
}

// AddCoworkComment comments as the person: a reply goes where on says
// its conversation is, and a new conversation on a shared page goes on
// its copy.
func (s *CoworkCommentService) AddCoworkComment(ctx context.Context, on document.CommentedPage, draft document.CommentDraft) (document.Comment, error) {
	if !personal(on) {
		return s.shares.copies.AddComment(ctx, on, draft)
	}
	out, err := s.add(ctx, on, draft)
	if err != nil {
		return document.Comment{}, err
	}
	s.changed(on.Page)
	return out, nil
}

func (s *CoworkCommentService) add(ctx context.Context, on document.CommentedPage, draft document.CommentDraft) (document.Comment, error) {
	// A share does not begin or end under a comment on its way.
	defer s.shares.lock(on.Page)()
	state, shared, err := s.shares.state(ctx, on.Page)
	if err != nil {
		return document.Comment{}, err
	}
	remote := shared
	switch {
	case draft.Thread != "":
		if remote, err = s.onCopy(ctx, on, draft.Thread, shared); err != nil {
			return document.Comment{}, err
		}
		if remote {
			if state, err = s.shares.sharer(ctx, on.Page, state); err != nil {
				return document.Comment{}, err
			}
		}
	case shared:
		state, err = s.shares.sharer(ctx, on.Page, state)
		// A page whose copy this account cannot have takes new comments
		// here, which sends nothing.
		switch {
		case document.Coded(err, document.CodeOtherAccount), document.Coded(err, document.CodeCopyMissing):
			remote = false
		case err != nil:
			return document.Comment{}, err
		case on.Unshared != nil && *on.Unshared:
			return document.Comment{}, document.ErrUnknownComment
		}
	}
	if !remote {
		out, err := s.shares.own.AddComment(ctx, participant.OwnerID, on.Page, draft)
		out.Unshared = err == nil
		return out, err
	}
	if draft.Place != nil {
		// The copy takes the words the writer sees before they are
		// commented on.
		if err := s.shares.sync(ctx, on.Page, state); err != nil {
			return document.Comment{}, err
		}
		if _, still, err := s.shares.state(ctx, on.Page); err != nil || !still {
			return document.Comment{}, cmp.Or(err, error(document.ErrPlaceGone))
		}
		place, err := s.onCopyBody(ctx, on.Page, *draft.Place)
		if err != nil {
			return document.Comment{}, err
		}
		draft.Place = &place
	}
	return s.shares.copies.AddComment(ctx, on, draft)
}

// onCopyBody is the place d, named in a version of this PC's page, as
// the copy's body and version have it.
func (s *CoworkCommentService) onCopyBody(ctx context.Context, page string, d document.CommentPlaceDraft) (document.CommentPlaceDraft, error) {
	if d.At == nil {
		d.Version = 0
		return d, nil
	}
	shown, err := s.shares.own.PageText(ctx, page, d.Version)
	if err != nil {
		return d, err
	}
	c, err := s.shares.copies.SharedCopy(ctx, page)
	if err != nil {
		return d, err
	}
	end := *d.At + len(utf16.Encode([]rune(d.Quote)))
	at := cowork.Carry(cowork.Span{Start: *d.At, End: end}, document.Runs(shown, c.Body)).Start
	d.At, d.Version = &at, c.Version
	return d, nil
}

// side is onCopy for a write of the comment id: one on the copy is the
// sharer's to make. The page is held.
func (s *CoworkCommentService) side(ctx context.Context, on document.CommentedPage, id string) (bool, error) {
	state, shared, err := s.shares.state(ctx, on.Page)
	if err != nil {
		return false, err
	}
	remote, err := s.onCopy(ctx, on, id, shared)
	if err != nil || !remote {
		return false, err
	}
	_, err = s.shares.sharer(ctx, on.Page, state)
	return err == nil, err
}

// ChangeCoworkComment changes a comment's words, or resolves or reopens
// its conversation.
func (s *CoworkCommentService) ChangeCoworkComment(ctx context.Context, on document.CommentedPage, id string, change document.CommentChange) (document.Comment, error) {
	if !personal(on) {
		return s.shares.copies.ChangeComment(ctx, on, id, change)
	}
	defer s.shares.lock(on.Page)()
	remote, err := s.side(ctx, on, id)
	if err != nil {
		return document.Comment{}, err
	}
	var out document.Comment
	if remote {
		out, err = s.shares.copies.ChangeComment(ctx, on, id, change)
	} else {
		out, err = s.shares.own.ChangeComment(ctx, participant.OwnerID, on.Page, id, change)
	}
	if err != nil {
		return document.Comment{}, err
	}
	s.changed(on.Page)
	return out, nil
}

// DeleteCoworkComment deletes a comment.
func (s *CoworkCommentService) DeleteCoworkComment(ctx context.Context, on document.CommentedPage, id string) error {
	if !personal(on) {
		return s.shares.copies.DeleteComment(ctx, on, id)
	}
	defer s.shares.lock(on.Page)()
	remote, err := s.side(ctx, on, id)
	if err != nil {
		return err
	}
	if remote {
		err = s.shares.copies.DeleteComment(ctx, on, id)
	} else {
		err = s.shares.own.DeleteComment(ctx, participant.OwnerID, on.Page, id)
	}
	if err != nil {
		return err
	}
	s.changed(on.Page)
	return nil
}
