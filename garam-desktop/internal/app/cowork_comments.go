package app

import (
	"cmp"
	"context"
	"slices"
	"unicode/utf16"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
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

// shared answers what this PC records of the page's copy, if it has
// one.
func (s *CoworkCommentService) shared(ctx context.Context, page string) (document.ShareState, bool, error) {
	states, err := s.shares.states.Shared(ctx)
	if err != nil {
		return document.ShareState{}, false, err
	}
	state, ok := states[page]
	return state, ok, nil
}

// onCopy says whether the comment id of a page of this PC is kept on
// its copy: the page is shared and this PC does not answer for it.
func (s *CoworkCommentService) onCopy(ctx context.Context, page, id string) (bool, error) {
	_, shared, err := s.shared(ctx, page)
	if err != nil || !shared {
		return false, err
	}
	held, err := s.shares.own.HoldsComment(ctx, page, id)
	return !held, err
}

func (s *CoworkCommentService) changed(page string) {
	s.shares.emit(CoworkChanged, CoworkNamed{Node: page})
}

// CoworkComments answers one page of the conversations q picks. A
// shared page of this PC answers this PC's own, marked as not shared,
// with the first page of its copy's.
func (s *CoworkCommentService) CoworkComments(ctx context.Context, on document.CommentedPage, q document.CommentQuery) (document.CommentList, error) {
	if !personal(on) {
		return s.shares.copies.ListComments(ctx, on, q)
	}
	_, shared, err := s.shared(ctx, on.Page)
	if err != nil {
		return document.CommentList{}, err
	}
	if !shared {
		return s.shares.own.Conversations(ctx, on.Page, q)
	}
	held := false
	if q.Thread != "" {
		if held, err = s.shares.own.HoldsComment(ctx, on.Page, q.Thread); err != nil {
			return document.CommentList{}, err
		}
		if !held {
			return s.copyComments(ctx, on, q)
		}
	}
	mine, err := s.shares.own.Conversations(ctx, on.Page, q)
	if err != nil {
		return document.CommentList{}, err
	}
	for i := range mine.Threads {
		mine.Threads[i].Unshared = true
	}
	if held {
		return mine, nil
	}
	out, err := s.copyComments(ctx, on, q)
	if err != nil {
		return document.CommentList{}, err
	}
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

// copyComments reads the copy's conversations with their places in the
// body of the page on this PC, which the screen shows.
func (s *CoworkCommentService) copyComments(ctx context.Context, on document.CommentedPage, q document.CommentQuery) (document.CommentList, error) {
	out, err := s.shares.copies.ListComments(ctx, on, q)
	if err != nil {
		return document.CommentList{}, err
	}
	list, err := s.shares.own.Conversations(ctx, on.Page, document.CommentQuery{})
	if err != nil {
		return document.CommentList{}, err
	}
	version := list.Version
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
	out.Version = version
	return out, nil
}

// AddCoworkComment comments as the person: a reply goes where its
// conversation is, and a new conversation on a shared page goes on its
// copy.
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
	s.shares.mu.Lock()
	defer s.shares.mu.Unlock()
	state, shared, err := s.shared(ctx, on.Page)
	if err != nil {
		return document.Comment{}, err
	}
	if shared && draft.Thread != "" {
		held, err := s.shares.own.HoldsComment(ctx, on.Page, draft.Thread)
		if err != nil {
			return document.Comment{}, err
		}
		shared = !held
	}
	if !shared {
		return s.shares.own.AddComment(ctx, participant.OwnerID, on.Page, draft)
	}
	if draft.Place != nil {
		// The copy takes the words the writer sees before they are
		// commented on.
		if err := s.shares.sync(ctx, on.Page, state); err != nil {
			return document.Comment{}, err
		}
		if _, still, err := s.shared(ctx, on.Page); err != nil || !still {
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

// ChangeCoworkComment changes a comment's words, or resolves or reopens
// its conversation.
func (s *CoworkCommentService) ChangeCoworkComment(ctx context.Context, on document.CommentedPage, id string, change document.CommentChange) (document.Comment, error) {
	if !personal(on) {
		return s.shares.copies.ChangeComment(ctx, on, id, change)
	}
	s.shares.mu.Lock()
	defer s.shares.mu.Unlock()
	remote, err := s.onCopy(ctx, on.Page, id)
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
	s.shares.mu.Lock()
	defer s.shares.mu.Unlock()
	remote, err := s.onCopy(ctx, on.Page, id)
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
