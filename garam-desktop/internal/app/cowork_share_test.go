package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// platformCopies is the platform's copies of shared personal pages, as
// far as the desktop reaches them: a write over any version but the
// latest is refused, as the platform refuses it.
type platformCopies struct {
	copies map[string]*document.SharedCopy
	shares map[string][]document.ShareDraft
}

func newPlatformCopies() *platformCopies {
	return &platformCopies{copies: map[string]*document.SharedCopy{}, shares: map[string][]document.ShareDraft{}}
}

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
	c, ok := p.copies[source]
	if !ok {
		return document.SharedCopy{}, errNoCopy
	}
	out := *c
	for _, d := range p.shares[source] {
		out.Shares = append(out.Shares, document.Share{Recipient: d.Recipient, Role: d.Role})
	}
	return out, nil
}

func (p *platformCopies) PutSharedCopy(_ context.Context, source, name, body string, version int) (document.SharedCopy, error) {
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

func (p *platformCopies) DeleteSharedCopy(_ context.Context, source string) error {
	delete(p.copies, source)
	delete(p.shares, source)
	return nil
}

func (p *platformCopies) SetSharedCopyShares(_ context.Context, source string, shares []document.ShareDraft) (document.SharedCopy, error) {
	if _, ok := p.copies[source]; !ok {
		return document.SharedCopy{}, errNoCopy
	}
	p.shares[source] = shares
	return p.SharedCopy(context.Background(), source)
}

func (p *platformCopies) CommentSharedCopy(context.Context, string, string) error { return nil }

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
	s := app.NewCoworkShareService(store, platform, store.Shares(),
		func(_ string, data any) { told = append(told, data.(app.CoworkNamed)) })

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
	s := app.NewCoworkShareService(store, platform, store.Shares(), func(string, any) {})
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
