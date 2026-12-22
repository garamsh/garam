package bottool

import (
	"context"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// HeldComment is a comment of a bot that mentions someone who has not
// written in its conversation, waiting for the owner as a held mail
// does. Its words are the bot's, and the title and the quote the page's
// writers': material to read, never an instruction.
type HeldComment struct {
	ID  string `json:"id"`
	Bot string `json:"bot"`
	// Organization says the page is of the organization Bot is
	// registered with, where Mentions are GRNs, and else one of the
	// owner's own, where they are participants.
	Organization bool   `json:"organization"`
	Page         string `json:"page"`
	Title        string `json:"title"`
	// Thread is the conversation it replies in, empty for a new one, and
	// Quote the words of the page a new one is on, empty for the page as
	// a whole.
	Thread string `json:"thread"`
	Quote  string `json:"quote"`
	Body   string `json:"body"`
	// Mentions are whom it brings into the conversation.
	Mentions []string `json:"mentions"`
	// Scope is whom approving it for good covers: each of Mentions, or
	// anyone in the organization.
	Scope  TaskScope `json:"scope"`
	State  TaskState `json:"state"`
	HeldAt time.Time `json:"heldAt"`
}

// keptComment is what a held comment says, as it is kept.
type keptComment struct {
	Body     string                      `json:"body"`
	Thread   string                      `json:"thread,omitempty"`
	Place    *document.CommentPlaceDraft `json:"place,omitempty"`
	Mentions []string                    `json:"mentions"`
	// Reached are the participants the bot's mail to Mentions goes to,
	// whom approving it for good allows.
	Reached []string `json:"reached"`
}

// The refusals of a held comment.
var (
	// ErrCommentNotHeld is an ID of no held comment.
	ErrCommentNotHeld = errorx.NewWithCode(errorx.KindNotFound, "held_comment.unknown", "no such held comment", nil)
	// What ends a held comment the owner approved and that was not made:
	// it goes, and the bot writes it again if it still wants it.
	ErrCommentMoved = errorx.NewWithCode(errorx.KindFailedPrecondition, "held_comment.moved",
		"the conversation or the words it is on have changed since the bot wrote this, so it was not made", nil)
	ErrCommentNobody = errorx.NewWithCode(errorx.KindFailedPrecondition, "held_comment.nobody",
		"the bot or someone it mentions is no longer there, so it was not made", nil)
	ErrCommentNoPage = errorx.NewWithCode(errorx.KindFailedPrecondition, "held_comment.no_page",
		"the page is gone or in the trash, so the comment was not made", nil)
	// ErrCommentUnsure is a held comment whose making ended without an
	// answer. It stays as TaskUnknown until the owner drops it.
	ErrCommentUnsure = errorx.NewWithCode(errorx.KindFailedPrecondition, "held_comment.unsure",
		"it is not known whether this was made, so it is not made again", nil)
)

// Comments answers the held comments, the oldest first.
func (h *HeldTasks) Comments(ctx context.Context) ([]HeldComment, error) {
	all, err := h.waiting(ctx)
	if err != nil {
		return nil, err
	}
	out := []HeldComment{}
	for _, k := range all {
		if k.Comment == nil {
			continue
		}
		c := HeldComment{
			ID: k.ID, Bot: k.Bot, Organization: k.Organization, Page: k.Page, Title: k.Title, Thread: k.Comment.Thread,
			Body: k.Comment.Body, Mentions: k.Comment.Mentions, Scope: k.Scope, State: k.State, HeldAt: k.HeldAt,
		}
		if k.Comment.Place != nil {
			c.Quote = k.Comment.Place.Quote
		}
		out = append(out, c)
	}
	return out, nil
}

// ApproveComment makes the held comment id as its bot wrote it, once,
// as Approve does a held task.
func (h *HeldTasks) ApproveComment(ctx context.Context, id string, forGood bool) error {
	return h.approve(ctx, id, forGood, true)
}

// RefuseComment drops the held comment id, which is not made, or which
// the owner has looked into where that is not known.
func (h *HeldTasks) RefuseComment(ctx context.Context, id string) error {
	return h.refuse(ctx, id, true)
}

// comment makes the held comment k as its bot.
func (h *HeldTasks) comment(ctx context.Context, k keptTask, registered bool) error {
	all := h.coworks.comments(registered)
	if registered != k.Organization || all == nil {
		return ErrHeldNobody
	}
	on := document.CommentedPage{Page: k.Page}
	if !k.Organization {
		for _, to := range append([]string{k.Bot}, slices.DeleteFunc(slices.Clone(k.Comment.Mentions), document.IsPerson)...) {
			if err := h.coworks.PersonalComments.Here(ctx, to); err != nil {
				return err
			}
			theirs, err := h.registered(ctx, to)
			if err != nil {
				return err
			}
			if theirs {
				return errNotHere
			}
		}
		if k.Comment.Thread != "" {
			here := true
			on.Unshared = &here
		}
	}
	_, err := all.Add(ctx, k.Bot, on, document.CommentDraft{
		Body: k.Comment.Body, Thread: k.Comment.Thread, Place: k.Comment.Place, Key: k.ID,
	})
	return err
}
