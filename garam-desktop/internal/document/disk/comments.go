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
	// Coming is what was last read from the copy, kept apart until the
	// copy is gone: till then the copy shows it, and what this PC holds
	// is left as it is.
	Coming []conversation `json:"coming,omitempty"`
	// Gone names the comments deleted here, so that words for one are
	// never taken for words for the copy.
	Gone []string `json:"gone,omitempty"`
	// Notices is what the comments made here told whom. It holds no word
	// of them.
	Notices []commentNotice `json:"notices,omitempty"`
}

// conversation is one, its first comment first.
type conversation struct {
	Comments []document.Comment `json:"comments"`
	Quote    *cowork.Quote      `json:"quote,omitempty"`
	// Span is nil where the words were already gone when the
	// conversation was brought from a copy.
	Span   *cowork.Span `json:"span,omitempty"`
	LastAt time.Time    `json:"lastAt"`
}

func (c conversation) id() string { return c.Comments[0].ID }

// clone is c with nothing shared that a change writes to.
func (c *conversations) clone() *conversations {
	out := *c
	out.Threads, out.Coming = cloned(c.Threads), cloned(c.Coming)
	out.Gone = slices.Clone(c.Gone)
	out.Notices = slices.Clone(c.Notices)
	return &out
}

func cloned(threads []conversation) []conversation {
	out := slices.Clone(threads)
	for i, t := range out {
		out[i].Comments = slices.Clone(t.Comments)
		if t.Span != nil {
			out[i].Span = ptr(*t.Span)
		}
	}
	return out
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
	c := &conversations{}
	if err == nil {
		err = json.Unmarshal(data, c)
	}
	if err != nil {
		return nil, errorx.WrapWithCode(err, document.CodeDamagedComments,
			"the page's comments do not open", nil, errorx.KindFailedPrecondition)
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
	for _, t := range slices.Concat(out.Threads, out.Coming) {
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
	if err == nil && len(c.Threads)+len(c.Coming) > 0 && c.Body != p.Body {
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
		if t.Comments[0].Resolved == nil {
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
func (s *Store) Conversations(_ context.Context, id string, q document.CommentQuery) (document.CommentList, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.CommentList{}, err
	}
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

// HoldsComment says whether the comment id is this PC's: one it holds,
// or held and deleted.
func (s *Store) HoldsComment(_ context.Context, pageID, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return false, err
	}
	_, c, err := s.opened(pageID)
	if err != nil {
		return false, err
	}
	_, _, ok := c.find(id)
	return ok || slices.Contains(c.Gone, id), nil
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
	if d.Block != "" {
		within, err := s.block(p, d.Block)
		if err != nil {
			return cowork.Span{}, cowork.Quote{}, err
		}
		hint.Within = &within
	}
	span, q, err := cowork.Pin(p.Body, q, hint)
	if errors.Is(err, cowork.ErrPlaceGone) {
		err = document.ErrPlaceGone
	}
	return span, q, err
}

// block is where the line id names is in p's body now.
func (s *Store) block(p page.Page, id string) (cowork.Span, error) {
	version, ok := document.BlockVersion(id)
	if !ok {
		return cowork.Span{}, document.ErrPlaceGone
	}
	body := p.Body
	if version != p.Version {
		v, err := s.pageVersion(p.ID, version)
		if errors.Is(err, document.ErrUnknownVersion) {
			return cowork.Span{}, document.ErrPlaceGone
		}
		if err != nil {
			return cowork.Span{}, err
		}
		body = v.Body
	}
	span, ok := document.BlockSpan(document.CommentBlocks(version, body), id)
	if !ok {
		return cowork.Span{}, document.ErrPlaceGone
	}
	return cowork.Carry(span, document.Runs(body, p.Body)), nil
}

// open counts the conversations that are not resolved.
func (c *conversations) open() int {
	n := 0
	for _, t := range c.Threads {
		if t.Comments[0].Resolved == nil {
			n++
		}
	}
	return n
}

// AddComment keeps a comment of author on the page: a reply, or the
// first of a conversation.
func (s *Store) AddComment(_ context.Context, author, id string, d document.CommentDraft) (document.Comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.Comment{}, err
	}
	p, c, err := s.opened(id)
	if err != nil {
		return document.Comment{}, err
	}
	if err := cowork.CheckComment(d.Body); err != nil {
		return document.Comment{}, err
	}
	if d.Key != "" {
		if i, j, ok := c.find(d.Key); ok {
			m := c.Threads[i].Comments[j]
			m.Thread = c.Threads[i].id()
			return m, nil
		}
		if slices.Contains(c.Gone, d.Key) {
			return document.Comment{}, document.ErrUnknownComment
		}
	}
	m := document.Comment{
		ID: cmp.Or(d.Key, uuid.NewString()), Author: author, Bot: author != participant.OwnerID, Body: d.Body, At: s.now().UTC(),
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
		c.tell(i, len(c.Threads[i].Comments)-1)
	} else {
		if c.open() >= cowork.MaxThreads {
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
		c.tell(len(c.Threads)-1, 0)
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
	if err := s.vault.Locked(); err != nil {
		return document.Comment{}, err
	}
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
		was := m.Body
		m.Body, m.EditedAt = *change.Body, ptr(s.now().UTC())
		c.retell(i, j, was)
	case change.Resolved != nil && change.Body == nil:
		if j != 0 {
			return document.Comment{}, document.ErrThread
		}
		if !*change.Resolved && m.Resolved != nil && c.open() >= cowork.MaxThreads {
			return document.Comment{}, document.ErrThreads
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
	if err := s.vault.Locked(); err != nil {
		return err
	}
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
	c.Notices = slices.DeleteFunc(c.Notices, func(n commentNotice) bool { return n.Comment == id })
	if j == 0 {
		t.Comments[0].Body, t.Comments[0].Deleted = "", true
	} else {
		t.Comments = slices.Delete(t.Comments, j, j+1)
		c.Gone = append(c.Gone, id)
	}
	if len(t.Comments) == 1 && t.Comments[0].Deleted {
		c.Gone = append(c.Gone, t.id())
		c.Threads = slices.Delete(c.Threads, i, i+1)
	}
	c.Revision++
	return s.save(pageID, c)
}

// BringHome keeps the conversations read from the page's copy, whose
// body is copyBody, with their places carried to the page's. They are
// set beside this PC's own until CopyGone, and doing it again replaces
// them, so nothing is held twice.
func (s *Store) BringHome(_ context.Context, id, copyBody string, threads []document.CopiedThread) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return err
	}
	p, c, err := s.opened(id)
	if err != nil {
		return err
	}
	c.Coming = nil
	for _, t := range threads {
		if len(t.Comments) == 0 {
			continue
		}
		kept := conversation{Comments: slices.Clone(t.Comments), LastAt: t.Thread.LastAt}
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
		c.Coming = append(c.Coming, kept)
	}
	c.Revision++
	return s.save(id, c)
}

// merge adds what came from the copy to what this PC holds, comment by
// comment, dropping none of either. Of a comment both hold, the later
// words stay.
func (c *conversations) merge() {
	for _, in := range c.Coming {
		i := slices.IndexFunc(c.Threads, func(t conversation) bool { return t.id() == in.id() })
		if i < 0 {
			c.Threads = append(c.Threads, in)
			continue
		}
		t := &c.Threads[i]
		resolved := cmp.Or(t.Comments[0].Resolved, in.Comments[0].Resolved)
		for _, m := range in.Comments {
			j := slices.IndexFunc(t.Comments, func(own document.Comment) bool { return own.ID == m.ID })
			switch {
			case j < 0:
				t.Comments = append(t.Comments, m)
			case saidAt(m).After(saidAt(t.Comments[j])):
				t.Comments[j] = m
			}
		}
		t.Comments[0].Resolved = resolved
		slices.SortStableFunc(t.Comments[1:], func(a, b document.Comment) int { return a.At.Compare(b.At) })
		if in.LastAt.After(t.LastAt) {
			t.LastAt = in.LastAt
		}
		if t.Span == nil && in.Span != nil {
			t.Span, t.Quote = in.Span, in.Quote
		}
	}
	c.Coming = nil
}

// saidAt is when the words of m were last written.
func saidAt(m document.Comment) time.Time {
	if m.EditedAt != nil {
		return *m.EditedAt
	}
	return m.At
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// CopyStays drops what was read from a copy that is shared again: it is
// read afresh when the sharing next ends.
func (s *Store) CopyStays(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return err
	}
	_, c, err := s.opened(id)
	if errors.Is(err, document.ErrUnknownNode) {
		return nil
	}
	if err != nil || len(c.Coming) == 0 {
		return err
	}
	c.Coming = nil
	return s.save(id, c)
}

// SetAsideComments moves comments that do not open out of the page's
// way, their file kept as it is, so that the page starts with none.
func (s *Store) SetAsideComments(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return err
	}
	if _, err := s.pageByID(id); err != nil {
		return err
	}
	_, err := s.load(id)
	if err == nil {
		return document.ErrCommentsReadable
	}
	if !document.Coded(err, document.CodeDamagedComments) {
		return err
	}
	return s.vault.SetCommentsAside(id, s.now().UTC().Format("20060102T150405.000000000"))
}

// CopyState keeps what the page's copy says of its comments, and says
// whether that is news.
func (s *Store) CopyState(_ context.Context, id string, state document.CommentsState) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return false, err
	}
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

// CopyGone keeps that the page has no copy any more: what was read from
// it is the page's own from here.
func (s *Store) CopyGone(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return err
	}
	_, c, err := s.opened(id)
	if errors.Is(err, document.ErrUnknownNode) {
		return nil
	}
	if err != nil || c.Copy == nil && len(c.Coming) == 0 {
		return err
	}
	// The revision answered stays past what it was with the copy's.
	if c.Copy != nil {
		c.Revision += c.Copy.Revision + 1
		c.Copy = nil
	}
	c.merge()
	return s.save(id, c)
}

// PageDeleted says whether the page id is deleted for good: no page
// and no file of one. A page that only did not open is not.
func (s *Store) PageDeleted(_ context.Context, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return false, err
	}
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
	if err := s.vault.Locked(); err != nil {
		return "", err
	}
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
