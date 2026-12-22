package disk

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"slices"
	"time"
	"unicode/utf16"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// A personal page's conversations are kept beside it, sealed under its
// key, by the platform's rules with participant IDs for GRNs (ADR-0379
// decision 12).

// conversations is what was said about one page.
type conversations struct {
	// Body is the body the places are offsets in. A write that did not
	// get to carry them is made up for from it at the next read.
	Body     string `json:"body"`
	Revision int64  `json:"revision"`
	// Copy is what the page's shared copy last said of its own comments,
	// nil where the page is not shared.
	Copy    *document.CommentsState `json:"copy,omitempty"`
	Threads []conversation          `json:"threads,omitempty"`
}

// conversation is one, its first comment first.
type conversation struct {
	Comments []document.Comment `json:"comments"`
	Quote    *cowork.Quote      `json:"quote,omitempty"`
	// Span is nil where the words were already gone when the
	// conversation was brought from a copy.
	Span   *cowork.Span `json:"span,omitempty"`
	LastAt time.Time    `json:"lastAt"`
	// Came marks one brought home from a copy that is still there, which
	// the copy shows in its place.
	Came bool `json:"came,omitempty"`
}

func (c conversation) id() string { return c.Comments[0].ID }

// clone is c with nothing shared that a change writes to.
func (c *conversations) clone() *conversations {
	out := *c
	out.Threads = slices.Clone(c.Threads)
	for i, t := range out.Threads {
		out.Threads[i].Comments = slices.Clone(t.Comments)
		if t.Span != nil {
			out.Threads[i].Span = ptr(*t.Span)
		}
	}
	return &out
}

// find answers where the comment id is: its conversation and its place
// in it.
func (c *conversations) find(id string) (int, int, bool) {
	for i, t := range c.Threads {
		for j, m := range t.Comments {
			if m.ID == id {
				return i, j, true
			}
		}
	}
	return 0, 0, false
}

// load answers what was said about the page id, empty where nothing
// was. A file that does not open is an error, so it is never written
// over.
func (s *Store) load(id string) (*conversations, error) {
	if c, ok := s.said[id]; ok {
		if c == nil {
			return &conversations{}, nil
		}
		return c, nil
	}
	data, err := s.vault.Comments(id)
	if errors.Is(err, fs.ErrNotExist) {
		s.said[id] = nil
		return &conversations{}, nil
	}
	if err != nil {
		return nil, errorx.Wrap(err, "open a page's comments")
	}
	c := &conversations{}
	if err := json.Unmarshal(data, c); err != nil {
		return nil, errorx.Wrap(err, "read a page's comments")
	}
	s.said[id] = c
	return c, nil
}

func (s *Store) save(id string, c *conversations) error {
	data, err := json.Marshal(c)
	if err != nil {
		return errorx.Wrap(err, "keep a page's comments")
	}
	if err := s.vault.PutComments(id, data); err != nil {
		return err
	}
	s.said[id] = c
	return nil
}

// carried is c with its places carried to body.
func carried(c *conversations, body string) *conversations {
	out := c.clone()
	if out.Body == body {
		return out
	}
	runs := document.Runs(out.Body, body)
	for _, t := range out.Threads {
		if t.Span != nil {
			*t.Span = cowork.Carry(*t.Span, runs)
		}
	}
	out.Body = body
	return out
}

// follow carries the places of p's comments to its body, at each write
// of the page. The page is written by now, so a failure is logged and
// the next read carries them.
func (s *Store) follow(p page.Page) {
	c, err := s.load(p.ID)
	if err == nil && len(c.Threads) > 0 && c.Body != p.Body {
		err = s.save(p.ID, carried(c, p.Body))
	}
	if err != nil {
		slog.Warn("the places of a page's comments were not carried", "page", p.ID, "error", err)
	}
}

// opened answers the page id and its comments, their places in the
// page's body.
func (s *Store) opened(id string) (page.Page, *conversations, error) {
	p, err := s.pageByID(id)
	if err != nil {
		return page.Page{}, nil, err
	}
	c, err := s.load(id)
	if err != nil {
		return page.Page{}, nil, err
	}
	return p, carried(c, p.Body), nil
}

// commentsState counts the page's conversations, those of its copy
// included. Comments that do not open leave the page without one.
func (s *Store) commentsState(id string) *document.CommentsState {
	c, err := s.load(id)
	if err != nil {
		slog.Warn("a page's comments do not open", "page", id, "error", err)
		return nil
	}
	out := document.CommentsState{Revision: c.Revision}
	for _, t := range c.Threads {
		if t.Comments[0].Resolved == nil && (c.Copy == nil || !t.Came) {
			out.Open++
		}
	}
	if c.Copy != nil {
		out.Open += c.Copy.Open
		out.Revision += c.Copy.Revision
	}
	return &out
}

// threadOf is t as the list answers it.
func threadOf(t conversation) document.CommentThread {
	out := document.CommentThread{ID: t.id(), First: t.Comments[0], LastAt: t.LastAt}
	out.First.Thread = t.id()
	for i, m := range t.Comments {
		if i == 0 || !m.Deleted {
			out.Count++
		}
	}
	if t.Quote != nil {
		out.Place = &document.CommentPlace{Quote: t.Quote.Text}
	}
	return out
}

// Conversations answers every conversation this PC holds on the page
// that q picks, the last said in first, and everything said in them.
// Those that came from a copy still there are left to the copy.
func (s *Store) Conversations(_ context.Context, id string, q document.CommentQuery) (document.CommentList, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, c, err := s.opened(id)
	if err != nil {
		return document.CommentList{}, err
	}
	out := document.CommentList{
		Threads: []document.CommentThread{}, Comments: []document.Comment{},
		Version: p.Version, Revision: c.Revision,
	}
	moved := false
	for i, t := range c.Threads {
		if c.Copy != nil && t.Came {
			continue
		}
		if q.Thread != "" && t.id() != q.Thread || q.Thread == "" && (t.Comments[0].Resolved != nil) != q.Resolved {
			continue
		}
		thread := threadOf(t)
		if t.Quote != nil && t.Span != nil {
			if at, ok := cowork.Hold(p.Body, *t.Span, *t.Quote); ok {
				thread.Place.Start, thread.Place.End = ptr(at.Start), ptr(at.End)
				if at != *t.Span {
					c.Threads[i].Span, moved = &at, true
				}
			}
		}
		out.Threads = append(out.Threads, thread)
		for _, m := range t.Comments {
			m.Thread = t.id()
			out.Comments = append(out.Comments, m)
		}
	}
	// A place found by its words is followed from there (decision 5).
	if moved {
		if err := s.save(id, c); err != nil {
			return document.CommentList{}, err
		}
	}
	slices.SortStableFunc(out.Threads, func(a, b document.CommentThread) int { return b.LastAt.Compare(a.LastAt) })
	slices.SortStableFunc(out.Comments, func(a, b document.Comment) int {
		return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// HoldsComment says whether this PC is the one to answer for the
// comment id: it holds it, and no copy still there does.
func (s *Store) HoldsComment(_ context.Context, pageID, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, c, err := s.opened(pageID)
	if err != nil {
		return false, err
	}
	i, _, ok := c.find(id)
	return ok && (c.Copy == nil || !c.Threads[i].Came), nil
}

// pin finds the words draft names in the page's body. An offset is in
// the version the writer was shown, and is carried from there.
func (s *Store) pin(p page.Page, d document.CommentPlaceDraft) (cowork.Span, cowork.Quote, error) {
	q := cowork.Quote{Text: d.Quote, Before: d.Before, After: d.After}
	hint := cowork.Hint{}
	if d.At != nil {
		at := cowork.Span{Start: *d.At, End: *d.At + len(utf16.Encode([]rune(d.Quote)))}
		if d.Version != 0 && d.Version != p.Version {
			v, err := s.pageVersion(p.ID, d.Version)
			if err != nil {
				return cowork.Span{}, cowork.Quote{}, err
			}
			at = cowork.Carry(at, document.Runs(v.Body, p.Body))
		}
		hint.At = &at.Start
	}
	span, q, err := cowork.Pin(p.Body, q, hint)
	if errors.Is(err, cowork.ErrPlaceGone) {
		err = document.ErrPlaceGone
	}
	return span, q, err
}

// AddComment keeps a comment of author on the page: a reply, or the
// first of a conversation.
func (s *Store) AddComment(_ context.Context, author, id string, d document.CommentDraft) (document.Comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, c, err := s.opened(id)
	if err != nil {
		return document.Comment{}, err
	}
	if err := cowork.CheckComment(d.Body); err != nil {
		return document.Comment{}, err
	}
	m := document.Comment{
		ID: uuid.NewString(), Author: author, Bot: author != participant.OwnerID, Body: d.Body, At: s.now().UTC(),
	}
	if d.Thread != "" {
		i, j, ok := c.find(d.Thread)
		switch {
		case !ok || j != 0:
			return document.Comment{}, document.ErrUnknownComment
		case d.Place != nil:
			return document.Comment{}, cowork.ErrPlace
		case c.Threads[i].Comments[0].Resolved != nil:
			return document.Comment{}, document.ErrThreadResolved
		case len(c.Threads[i].Comments) >= cowork.MaxThreadComments:
			return document.Comment{}, document.ErrThreads
		}
		c.Threads[i].Comments = append(c.Threads[i].Comments, m)
		c.Threads[i].LastAt = m.At
	} else {
		open := 0
		for _, t := range c.Threads {
			if t.Comments[0].Resolved == nil {
				open++
			}
		}
		if open >= cowork.MaxThreads {
			return document.Comment{}, document.ErrThreads
		}
		t := conversation{Comments: []document.Comment{m}, LastAt: m.At}
		if d.Place != nil {
			span, quote, err := s.pin(p, *d.Place)
			if err != nil {
				return document.Comment{}, err
			}
			t.Span, t.Quote = &span, &quote
		}
		c.Threads = append(c.Threads, t)
		d.Thread = m.ID
	}
	c.Revision++
	if err := s.save(id, c); err != nil {
		return document.Comment{}, err
	}
	m.Thread = d.Thread
	return m, nil
}

// ChangeComment changes the words of a comment of who, or resolves or
// reopens the conversation it began.
func (s *Store) ChangeComment(_ context.Context, who, pageID, id string, change document.CommentChange) (document.Comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, c, err := s.opened(pageID)
	if err != nil {
		return document.Comment{}, err
	}
	i, j, ok := c.find(id)
	if !ok {
		return document.Comment{}, document.ErrUnknownComment
	}
	m := &c.Threads[i].Comments[j]
	switch {
	case change.Body != nil && change.Resolved == nil:
		switch {
		case m.Deleted:
			return document.Comment{}, document.ErrUnknownComment
		case m.Author != who:
			return document.Comment{}, document.ErrCommentAuthor
		}
		if err := cowork.CheckComment(*change.Body); err != nil {
			return document.Comment{}, err
		}
		m.Body, m.EditedAt = *change.Body, ptr(s.now().UTC())
	case change.Resolved != nil && change.Body == nil:
		if j != 0 {
			return document.Comment{}, document.ErrThread
		}
		m.Resolved = nil
		if *change.Resolved {
			m.Resolved = &document.CommentResolution{
				By: document.CommentPerson{ID: who, Bot: who != participant.OwnerID}, At: s.now().UTC(),
			}
		}
	default:
		return document.Comment{}, document.ErrThread
	}
	out := *m
	out.Thread = c.Threads[i].id()
	c.Revision++
	return out, s.save(pageID, c)
}

// DeleteComment deletes a comment: the person deletes any on their own
// page and a bot its own. A first comment with replies stays, empty.
func (s *Store) DeleteComment(_ context.Context, who, pageID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, c, err := s.opened(pageID)
	if err != nil {
		return err
	}
	i, j, ok := c.find(id)
	if !ok || c.Threads[i].Comments[j].Deleted {
		return document.ErrUnknownComment
	}
	t := &c.Threads[i]
	if who != participant.OwnerID && t.Comments[j].Author != who {
		return document.ErrCommentAuthor
	}
	if j == 0 {
		t.Comments[0].Body, t.Comments[0].Deleted = "", true
	} else {
		t.Comments = slices.Delete(t.Comments, j, j+1)
	}
	if len(t.Comments) == 1 && t.Comments[0].Deleted {
		c.Threads = slices.Delete(c.Threads, i, i+1)
	}
	c.Revision++
	return s.save(pageID, c)
}

// BringHome keeps the conversations read from the page's copy, whose
// body is copyBody, with their places carried to the page's. Doing it
// again replaces what it kept, so nothing is held twice.
func (s *Store) BringHome(_ context.Context, id, copyBody string, threads []document.CopiedThread) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, c, err := s.opened(id)
	if err != nil {
		return err
	}
	coming := map[string]bool{}
	for _, t := range threads {
		coming[t.Thread.ID] = true
	}
	c.Threads = slices.DeleteFunc(c.Threads, func(t conversation) bool { return t.Came || coming[t.id()] })
	for _, t := range threads {
		if len(t.Comments) == 0 {
			continue
		}
		kept := conversation{Comments: slices.Clone(t.Comments), LastAt: t.Thread.LastAt, Came: true}
		// The first comment leads, which is what the conversation is
		// named by.
		slices.SortStableFunc(kept.Comments, func(a, b document.Comment) int {
			return cmp.Compare(btoi(a.ID != t.Thread.ID), btoi(b.ID != t.Thread.ID))
		})
		for i := range kept.Comments {
			kept.Comments[i].Thread, kept.Comments[i].Unreached = "", nil
		}
		kept.Comments[0].Resolved = t.Thread.First.Resolved
		if at := t.Thread.Place; at != nil {
			kept.Quote = &cowork.Quote{Text: at.Quote}
			if at.Start != nil && at.End != nil {
				span, quote := document.CarriedPlace(copyBody, p.Body, *at)
				kept.Span, kept.Quote = &span, &quote
			}
		}
		c.Threads = append(c.Threads, kept)
	}
	if c.Copy == nil {
		c.Copy = &document.CommentsState{}
	}
	c.Revision++
	return s.save(id, c)
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// CopyState keeps what the page's copy says of its comments, and says
// whether that is news.
func (s *Store) CopyState(_ context.Context, id string, state document.CommentsState) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, c, err := s.opened(id)
	if errors.Is(err, document.ErrUnknownNode) {
		return false, nil
	}
	if err != nil || c.Copy != nil && *c.Copy == state {
		return false, err
	}
	// A copy nothing was said on changes nothing a screen shows.
	var was document.CommentsState
	if c.Copy != nil {
		was = *c.Copy
	}
	c.Copy = &state
	return was != state, s.save(id, c)
}

// CopyGone keeps that the page has no copy any more: what came from it
// is the page's own from here.
func (s *Store) CopyGone(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, c, err := s.opened(id)
	if errors.Is(err, document.ErrUnknownNode) {
		return nil
	}
	if err != nil || c.Copy == nil && !slices.ContainsFunc(c.Threads, func(t conversation) bool { return t.Came }) {
		return err
	}
	// The revision answered stays past what it was with the copy's.
	if c.Copy != nil {
		c.Revision += c.Copy.Revision + 1
		c.Copy = nil
	}
	for i := range c.Threads {
		c.Threads[i].Came = false
	}
	return s.save(id, c)
}

// PageDeleted says whether the page id is deleted for good: no page
// and no file of one. A page that only did not open is not.
func (s *Store) PageDeleted(_ context.Context, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.pages[id]; ok {
		return false, nil
	}
	_, err := s.vault.Get(id)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	return false, err
}

// PageText is the body of the page id now, or as its version was where
// one is named.
func (s *Store) PageText(_ context.Context, id string, version int) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.pageByID(id)
	if err != nil {
		return "", err
	}
	if version == 0 || version == p.Version {
		return p.Body, nil
	}
	v, err := s.pageVersion(id, version)
	return v.Body, err
}
