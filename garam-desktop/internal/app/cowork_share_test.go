package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// platformCopies is the platform's copies of shared personal pages, as
// far as the desktop reaches them: a write over any version but the
// latest is refused, as the platform refuses it.
type platformCopies struct {
	copies map[string]*document.SharedCopy
	shares map[string][]document.ShareDraft
	// said is each copy's conversations and revisions its comments'
	// revision.
	said      map[string][]document.CopiedThread
	revisions map[string]int64
	// sent is everything this PC sent, as the JSON of each call.
	sent []string
	// before is asked ahead of each call by its name, and an error it
	// answers is the call's.
	before func(call string) error
	// flat answers a list with no conversations, as a server before them.
	flat bool
	// who is signed in; the copies are the owner's alone.
	who account.Person
}

func newPlatformCopies() *platformCopies {
	return &platformCopies{
		copies: map[string]*document.SharedCopy{}, shares: map[string][]document.ShareDraft{},
		said: map[string][]document.CopiedThread{}, revisions: map[string]int64{},
		who: owner,
	}
}

// call records what a call sends and asks before.
func (p *platformCopies) call(name string, sent ...any) error {
	data, err := json.Marshal(sent)
	if err != nil {
		return err
	}
	p.sent = append(p.sent, name+string(data))
	if p.before != nil {
		return p.before(name)
	}
	return nil
}

var owner = account.Person{ID: "grn:user:owner", Name: "me"}

var errNoCopy = errorx.New(errorx.KindNotFound, "this page is not shared")

func (p *platformCopies) SharedCopies(context.Context) (document.SharedCopies, error) {
	out := document.SharedCopies{Limit: 100 << 20}
	for _, c := range p.copies {
		out.Copies = append(out.Copies, *c)
		out.Bytes += int64(len(c.Body))
	}
	return out, nil
}

func (p *platformCopies) SharedCopy(_ context.Context, source string) (document.SharedCopy, error) {
	if err := p.call("read", source); err != nil {
		return document.SharedCopy{}, err
	}
	c, ok := p.copies[source]
	if !ok || p.who.ID != owner.ID {
		return document.SharedCopy{}, errNoCopy
	}
	return p.copyOf(source, c), nil
}

func (p *platformCopies) copyOf(source string, c *document.SharedCopy) document.SharedCopy {
	out := *c
	out.CommentsState = &document.CommentsState{Revision: p.revisions[source]}
	for _, t := range p.said[source] {
		if t.Thread.First.Resolved == nil {
			out.CommentsState.Open++
		}
	}
	for _, d := range p.shares[source] {
		out.Shares = append(out.Shares, document.Share{Recipient: d.Recipient, Role: d.Role})
	}
	return out
}

func (p *platformCopies) PutSharedCopy(_ context.Context, source, name, body string, version int) (document.SharedCopy, error) {
	if err := p.call("put", source, name, body); err != nil {
		return document.SharedCopy{}, err
	}
	c, ok := p.copies[source]
	switch {
	case !ok && version != 0:
		return document.SharedCopy{}, errNoCopy
	case !ok:
		c = &document.SharedCopy{Source: source, Version: 0}
		p.copies[source] = c
	case version != c.Version:
		return document.SharedCopy{}, document.ErrCopyVersion
	}
	c.Name, c.Body, c.Version, c.Editor = name, body, c.Version+1, "owner"
	return *c, nil
}

// write is a recipient's edit of the copy.
func (p *platformCopies) write(source, body string) {
	c := p.copies[source]
	c.Body, c.Version, c.Editor = body, c.Version+1, "grn:acme/iam/user/bob"
}

func (p *platformCopies) DeleteSharedCopy(_ context.Context, source string, revision *int64) error {
	if err := p.call("delete", source, revision); err != nil {
		return err
	}
	if revision != nil && *revision != p.revisions[source] {
		return document.ErrCopyComments
	}
	delete(p.copies, source)
	delete(p.shares, source)
	delete(p.said, source)
	return nil
}

func (p *platformCopies) SetSharedCopyShares(_ context.Context, source string, shares []document.ShareDraft) (document.SharedCopy, error) {
	if _, ok := p.copies[source]; !ok {
		return document.SharedCopy{}, errNoCopy
	}
	if err := p.call("share", source, shares); err != nil {
		return document.SharedCopy{}, err
	}
	p.shares[source] = shares
	return p.copyOf(source, p.copies[source]), nil
}

func (p *platformCopies) Who(context.Context) (account.Person, error) {
	return p.who, nil
}

// say puts a comment on the copy, in the thread named or in a new one.
func (p *platformCopies) say(source, thread, author, body string, place *document.CommentPlace) document.Comment {
	p.revisions[source]++
	m := document.Comment{
		ID: fmt.Sprintf("remote-%d", p.revisions[source]), Thread: thread, Author: author, Body: body,
		At: time.Date(2027, 1, 1, 0, int(p.revisions[source]), 0, 0, time.UTC),
	}
	for i, t := range p.said[source] {
		if t.Thread.ID == thread {
			p.said[source][i].Comments = append(t.Comments, m)
			p.said[source][i].Thread.LastAt = m.At
			return m
		}
	}
	m.Thread = m.ID
	p.said[source] = append(p.said[source], document.CopiedThread{
		Thread:   document.CommentThread{ID: m.ID, First: m, Count: 1, LastAt: m.At, Place: place},
		Comments: []document.Comment{m},
	})
	return m
}

// ListComments answers one conversation or comment a page, so that a
// reader has to follow the tokens.
func (p *platformCopies) ListComments(_ context.Context, on document.CommentedPage, q document.CommentQuery) (document.CommentList, error) {
	if err := p.call("list", on, q); err != nil {
		return document.CommentList{}, err
	}
	c, ok := p.copies[on.Page]
	if !ok {
		return document.CommentList{}, errNoCopy
	}
	out := document.CommentList{Threads: []document.CommentThread{}, Version: c.Version, Revision: p.revisions[on.Page]}
	var picked []document.CopiedThread
	for _, t := range p.said[on.Page] {
		if q.Thread == t.Thread.ID || q.Thread == "" && (t.Thread.First.Resolved != nil) == q.Resolved {
			picked = append(picked, t)
		}
	}
	if p.flat {
		return document.CommentList{Version: c.Version}, nil
	}
	at, _ := strconv.Atoi(q.After)
	n := len(picked)
	if q.Thread != "" {
		if n == 0 {
			return document.CommentList{}, document.ErrUnknownComment
		}
		n = len(picked[0].Comments)
		out.Threads = append(out.Threads, picked[0].Thread)
		out.Comments = []document.Comment{picked[0].Comments[at]}
	} else if at < n {
		thread := picked[at].Thread
		if thread.Place != nil {
			place := *thread.Place
			thread.Place = &place
		}
		out.Threads = append(out.Threads, thread)
		out.Comments = append([]document.Comment{}, picked[at].Comments...)
	}
	if at+1 < n {
		out.Next = strconv.Itoa(at + 1)
	}
	return out, nil
}

func (p *platformCopies) AddComment(_ context.Context, on document.CommentedPage, d document.CommentDraft) (document.Comment, error) {
	if err := p.call("comment", on, d); err != nil {
		return document.Comment{}, err
	}
	var place *document.CommentPlace
	if d.Place != nil {
		start := *d.Place.At
		end := start + len(d.Place.Quote)
		place = &document.CommentPlace{Quote: d.Place.Quote, Start: &start, End: &end}
	}
	return p.say(on.Page, d.Thread, "grn:user:owner", d.Body, place), nil
}

func (p *platformCopies) ChangeComment(_ context.Context, on document.CommentedPage, id string, change document.CommentChange) (document.Comment, error) {
	if err := p.call("change", on, id, change); err != nil {
		return document.Comment{}, err
	}
	p.revisions[on.Page]++
	return document.Comment{ID: id}, nil
}

func (p *platformCopies) DeleteComment(_ context.Context, on document.CommentedPage, id string) error {
	p.revisions[on.Page]++
	return p.call("uncomment", on, id)
}

func (p *platformCopies) CoworkRecipients(context.Context) ([]document.Recipient, error) {
	return []document.Recipient{{ID: "grn:acme/iam/user/bob", Name: "Bob", Org: "acme"}}, nil
}

func TestCoworkShareService_KeepsTheCopyInStepAndTakesInWhatARecipientWrote(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	store, err := disk.Open(t.Context(), filepath.Join(dir, "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	platform := newPlatformCopies()
	var told []app.CoworkNamed
	theirs := marks{}
	s := app.NewCoworkShareService(store, platform, store.Shares(), store, theirs,
		func(_ string, data any) { told = append(told, data.(app.CoworkNamed)) })
	// The app syncs as it starts, before the person shares anything.
	require.NoError(t, s.SyncCoworkShares(ctx))

	body := "line one\nline two\n"
	page, err := store.CreateNode(ctx, participant.OwnerID, document.NodeDraft{Name: "Diary", Body: &body})
	require.NoError(t, err)
	drawer, err := store.CreateNode(ctx, participant.OwnerID, document.NodeDraft{Name: "Box", Type: document.NodeDrawer})
	require.NoError(t, err)
	_, err = s.SetCoworkShares(ctx, drawer.ID, []document.ShareDraft{{Recipient: "grn:acme/iam/user/bob"}})
	require.ErrorIs(t, err, document.ErrNotShareable)

	before, err := s.CoworkSharing(ctx, page.ID)
	require.NoError(t, err)
	assert.False(t, before.Shared)
	assert.Len(t, before.Recipients, 1)

	shared, err := s.SetCoworkShares(ctx, page.ID, []document.ShareDraft{{Recipient: "grn:acme/iam/user/bob", Role: document.RoleEdit}})
	require.NoError(t, err)
	assert.True(t, shared.Shared)
	require.Len(t, shared.Shares, 1)
	assert.Equal(t, body, platform.copies[page.ID].Body, "sharing keeps a copy of the page")

	// The owner writes on this PC; a sync sends it up.
	owner := "line one, by the owner\nline two\n"
	page, err = store.ChangeNode(ctx, participant.OwnerID, page.ID, document.NodeChange{Body: &owner, Version: page.Version})
	require.NoError(t, err)
	require.NoError(t, s.SyncCoworkShares(ctx))
	assert.Equal(t, owner, platform.copies[page.ID].Body)

	assert.False(t, theirs[page.ID].Outside(), "a page only the owner wrote bears no mark")

	// A recipient writes the other line while the owner writes too: both
	// are kept.
	platform.write(page.ID, "line one, by the owner\nline two, by bob\n")
	mine := "line zero\nline one, by the owner\nline two\n"
	page, err = store.ChangeNode(ctx, participant.OwnerID, page.ID, document.NodeChange{Body: &mine, Version: page.Version})
	require.NoError(t, err)
	require.NoError(t, s.SyncCoworkShares(ctx))
	got, err := store.Node(ctx, page.ID)
	require.NoError(t, err)
	assert.Equal(t, "line zero\nline one, by the owner\nline two, by bob\n", got.Body)
	assert.Equal(t, got.Body, platform.copies[page.ID].Body, "the merged page goes up")
	assert.True(t, theirs[page.ID].Outside(), "what a recipient wrote marks the page")
	assert.Equal(t, []app.CoworkNamed{{Node: page.ID}}, told)

	// The same place changed on both sides: the recipient's text is the
	// page's, and the owner's is the version before it.
	platform.write(page.ID, "line zero\nbob's\nline two, by bob\n")
	clash := "line zero\nowner's\nline two, by bob\n"
	_, err = store.ChangeNode(ctx, participant.OwnerID, page.ID, document.NodeChange{Body: &clash, Version: got.Version})
	require.NoError(t, err)
	require.NoError(t, s.SyncCoworkShares(ctx))
	got, err = store.Node(ctx, page.ID)
	require.NoError(t, err)
	assert.Equal(t, "line zero\nbob's\nline two, by bob\n", got.Body)

	file, err := s.ExportCoworkPage(ctx, page.ID, document.ExportMarkdown)
	require.NoError(t, err)
	assert.Equal(t, "Diary.md", file.Name)
	assert.Equal(t, "# Diary\n\n"+got.Body, file.Content)

	unshared, err := s.SetCoworkShares(ctx, page.ID, nil)
	require.NoError(t, err)
	assert.False(t, unshared.Shared)
	assert.Empty(t, platform.copies, "unsharing deletes the copy")
	require.NoError(t, s.SyncCoworkShares(ctx))
	assert.Empty(t, platform.copies, "a page no longer shared is not sent again")
}

func TestCoworkShareService_StopsSharingAPageDeletedForGood(t *testing.T) {
	ctx := t.Context()
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	platform := newPlatformCopies()
	s := app.NewCoworkShareService(store, platform, store.Shares(), store, &marks{}, func(string, any) {})
	page, err := store.CreateNode(ctx, participant.OwnerID, document.NodeDraft{Name: "Gone"})
	require.NoError(t, err)
	_, err = s.SetCoworkShares(ctx, page.ID, []document.ShareDraft{{Recipient: "grn:acme/iam/user/bob"}})
	require.NoError(t, err)

	_, err = store.TrashNode(ctx, participant.OwnerID, page.ID)
	require.NoError(t, err)
	require.NoError(t, s.SyncCoworkShares(ctx))
	assert.Len(t, platform.copies, 1, "a page in the trash keeps its copy")
	require.NoError(t, store.PurgeNode(ctx, page.ID))
	require.NoError(t, s.SyncCoworkShares(ctx))
	assert.Empty(t, platform.copies)
}

func TestCoworkShareService_MarksOnceThePagesAlreadyShared(t *testing.T) {
	ctx := t.Context()
	store, err := disk.Open(ctx, filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	platform := newPlatformCopies()
	page, err := store.CreateNode(ctx, participant.OwnerID, document.NodeDraft{Name: "Shared before"})
	require.NoError(t, err)
	before := app.NewCoworkShareService(store, platform, store.Shares(), store, marks{}, func(string, any) {})
	_, err = before.SetCoworkShares(ctx, page.ID, []document.ShareDraft{{Recipient: "grn:acme/iam/user/bob"}})
	require.NoError(t, err)

	kept := marks{}
	s := app.NewCoworkShareService(store, platform, store.Shares(), store, kept, func(string, any) {})
	require.NoError(t, s.SyncCoworkShares(ctx))
	assert.True(t, kept[page.ID].Outside())

	delete(kept, page.ID)
	require.NoError(t, s.SyncCoworkShares(ctx))
	assert.False(t, kept[page.ID].Outside(), "the pages are looked over once")
}

// marks is the marks of each item.
type marks map[string]message.Marks

func (m marks) MarkItems(_ context.Context, items []string, add message.Marks) error {
	for _, item := range items {
		m[item] |= add
	}
	return nil
}

func (m marks) ItemsMarked(_ context.Context, items []string) (message.Marks, error) {
	var all message.Marks
	for _, item := range items {
		all |= m[item]
	}
	return all, nil
}
