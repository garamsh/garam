package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

const bob = "grn:acme:iam:user/bob"

// failingHome is the store failing to keep what came from a copy.
type failingHome struct {
	*disk.Store
	err error
}

func (f *failingHome) BringHome(ctx context.Context, page, body string, threads []document.CopiedThread) error {
	if f.err != nil {
		return f.err
	}
	return f.Store.BringHome(ctx, page, body, threads)
}

// desk is one PC with a personal page, as it is after any number of
// starts of the app.
type desk struct {
	root     string
	ring     *pagetest.Keyring
	platform *platformCopies
	home     *failingHome
	shares   *app.CoworkShareService
	comments *app.CoworkCommentService
	page     document.CoworkPage
}

func newDesk(t *testing.T, body string) *desk {
	t.Helper()
	d := &desk{root: filepath.Join(t.TempDir(), "cowork"), ring: &pagetest.Keyring{}, platform: newPlatformCopies()}
	d.start(t)
	p, err := d.home.CreatePage(t.Context(), participant.OwnerID, "", "")
	require.NoError(t, err)
	title := "Plan"
	d.page, err = d.home.ChangePage(t.Context(), participant.OwnerID, p.ID,
		document.CoworkPageEdit{Title: &title, Body: &body, Version: p.Version})
	require.NoError(t, err)
	return d
}

// start opens what the PC keeps, as a start of the app does.
func (d *desk) start(t *testing.T) {
	t.Helper()
	store, err := disk.Open(t.Context(), d.root, d.ring, time.Now)
	require.NoError(t, err)
	d.home = &failingHome{Store: store}
	d.shares = app.NewCoworkShareService(store, d.platform, store.Shares(), d.home, func(string, any) {})
	d.comments = app.NewCoworkCommentService(d.shares)
}

func (d *desk) on() document.CommentedPage { return document.CommentedPage{Page: d.page.ID} }

func (d *desk) share(t *testing.T) document.PageSharing {
	t.Helper()
	out, err := d.shares.SetCoworkShares(t.Context(), d.page.ID, []document.ShareDraft{{Recipient: bob}})
	require.NoError(t, err)
	return out
}

func (d *desk) unshare(t *testing.T) error {
	t.Helper()
	_, err := d.shares.SetCoworkShares(t.Context(), d.page.ID, nil)
	return err
}

func (d *desk) add(t *testing.T, draft document.CommentDraft) document.Comment {
	t.Helper()
	out, err := d.comments.AddCoworkComment(t.Context(), d.on(), draft)
	require.NoError(t, err)
	return out
}

// kept is the words of every comment this PC holds on the page, sorted.
func (d *desk) kept(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, resolved := range []bool{false, true} {
		list, err := d.home.Conversations(t.Context(), d.page.ID, document.CommentQuery{Resolved: resolved})
		require.NoError(t, err)
		for _, m := range list.Comments {
			out = append(out, m.Body)
		}
	}
	slices.Sort(out)
	return out
}

// onPlatform is the words of every comment the copy holds, sorted.
func (d *desk) onPlatform() []string {
	var out []string
	for _, t := range d.platform.said[d.page.ID] {
		for _, m := range t.Comments {
			out = append(out, m.Body)
		}
	}
	slices.Sort(out)
	return out
}

// talk shares the page and has two conversations on the copy, one of
// them resolved, with a reply in the other.
func talk(t *testing.T) *desk {
	t.Helper()
	d := newDesk(t, "The pelican lands at dawn.")
	d.share(t)
	at := 4
	first := d.add(t, document.CommentDraft{Body: "one", Place: &document.CommentPlaceDraft{
		Quote: "pelican", At: &at, Version: d.page.Version,
	}})
	d.platform.say(d.page.ID, first.ID, bob, "two", nil)
	done := d.platform.say(d.page.ID, "", bob, "three", nil)
	threads := d.platform.said[d.page.ID]
	threads[len(threads)-1].Thread.First.Resolved = &document.CommentResolution{
		By: document.CommentPerson{ID: "grn:user:owner"}, At: done.At,
	}
	d.platform.revisions[d.page.ID]++
	return d
}

var everything = []string{"one", "three", "two"}

func TestEndingAShareBringsEveryConversationHome(t *testing.T) {
	d := talk(t)

	require.NoError(t, d.unshare(t))

	assert.Empty(t, d.platform.copies)
	assert.Equal(t, everything, d.kept(t))
	list, err := d.home.Conversations(t.Context(), d.page.ID, document.CommentQuery{})
	require.NoError(t, err)
	require.Len(t, list.Threads, 1)
	assert.Equal(t, 4, *list.Threads[0].Place.Start)
	assert.Equal(t, participant.OwnerID, list.Threads[0].First.Author, "the person is the page's owner here")
	assert.Equal(t, bob, list.Comments[1].Author)
	resolved, err := d.home.Conversations(t.Context(), d.page.ID, document.CommentQuery{Resolved: true})
	require.NoError(t, err)
	assert.Equal(t, participant.OwnerID, resolved.Threads[0].First.Resolved.By.ID)
	states, err := d.home.Shares().Shared(t.Context())
	require.NoError(t, err)
	assert.Empty(t, states)
}

func TestAPlaceFromTheCopyIsCarriedToThePCsBody(t *testing.T) {
	d := talk(t)
	// The recipient wrote before the words and this PC has not synced.
	d.platform.write(d.page.ID, "Early: The pelican lands at dawn.")
	list := d.platform.said[d.page.ID][0].Thread.Place
	*list.Start, *list.End = 11, 18

	require.NoError(t, d.unshare(t))

	got, err := d.home.Conversations(t.Context(), d.page.ID, document.CommentQuery{})
	require.NoError(t, err)
	assert.Equal(t, 4, *got.Threads[0].Place.Start)
	assert.Equal(t, 11, *got.Threads[0].Place.End)
}

func TestAShareThatDoesNotEndKeepsEveryConversation(t *testing.T) {
	stopped := errors.New("stopped here")
	stops := map[string]func(d *desk){
		"reading the list": func(d *desk) { d.platform.before = failsOn("list", stopped) },
		"reading the copy": func(d *desk) { d.platform.before = failsOn("read", stopped) },
		"saving here":      func(d *desk) { d.home.err = stopped },
		"deleting":         func(d *desk) { d.platform.before = failsOn("delete", stopped) },
	}
	for name, stop := range stops {
		t.Run(name, func(t *testing.T) {
			d := talk(t)
			stop(d)

			err := d.unshare(t)

			require.Error(t, err)
			assert.True(t, document.Coded(err, "cowork.comments_not_home"), "the person is told: %v", err)
			assert.Equal(t, everything, d.onPlatform(), "the copy is kept")
			states, err := d.home.Shares().Shared(t.Context())
			require.NoError(t, err)
			assert.Len(t, states, 1, "and the page stays shared")

			// The app starts again and the person ends the share again.
			d.platform.before = nil
			d.start(t)
			require.NoError(t, d.unshare(t))
			assert.Equal(t, everything, d.kept(t), "each conversation once")
		})
	}
}

// failsOn answers err to every call of the name.
func failsOn(name string, err error) func(string) error {
	return func(call string) error {
		if call == name {
			return err
		}
		return nil
	}
}

func TestADeleteWhoseAnswerIsLostKeepsEachConversationOnce(t *testing.T) {
	d := talk(t)
	d.platform.before = func(call string) error {
		if call != "delete" {
			return nil
		}
		delete(d.platform.copies, d.page.ID)
		return errors.New("the connection dropped")
	}
	require.Error(t, d.unshare(t))
	d.platform.before = nil
	d.start(t)
	require.NoError(t, d.shares.SyncCoworkShares(t.Context()))

	assert.Equal(t, everything, d.kept(t))
}

func TestACommentMadeWhileAShareEndsIsNotLost(t *testing.T) {
	d := talk(t)
	late := false
	d.platform.before = func(call string) error {
		if call == "delete" && !late {
			late = true
			d.platform.say(d.page.ID, "", bob, "late", nil)
		}
		return nil
	}

	require.NoError(t, d.unshare(t))

	assert.Empty(t, d.platform.copies)
	assert.Equal(t, []string{"late", "one", "three", "two"}, d.kept(t))
}

func TestCommentsMadeBeforeSharingNeverLeaveThePC(t *testing.T) {
	d := newDesk(t, "The pelican lands at dawn.")
	mine := d.add(t, document.CommentDraft{Body: "SECRET-first", Place: &document.CommentPlaceDraft{Quote: "lands"}})
	d.add(t, document.CommentDraft{Body: "SECRET-reply", Thread: mine.ID})

	shared := d.share(t)

	assert.True(t, shared.EarlierComments)
	// The conversation begun before stays on this PC while shared too.
	d.add(t, document.CommentDraft{Body: "SECRET-later", Thread: mine.ID})
	body := "SECRET-edit"
	_, err := d.comments.ChangeCoworkComment(t.Context(), d.on(), mine.ID, document.CommentChange{Body: &body})
	require.NoError(t, err)
	d.add(t, document.CommentDraft{Body: "for bob"})
	require.NoError(t, d.shares.SyncCoworkShares(t.Context()))
	list, err := d.comments.CoworkComments(t.Context(), d.on(), document.CommentQuery{})
	require.NoError(t, err)
	require.Len(t, list.Threads, 2)
	assert.NotEqual(t, list.Threads[0].Unshared, list.Threads[1].Unshared, "one is marked as this PC's alone")
	page, err := d.home.Page(t.Context(), d.page.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, page.CommentsState.Open)
	require.NoError(t, d.unshare(t))
	d.share(t)
	require.NoError(t, d.shares.SyncCoworkShares(t.Context()))

	all := strings.Join(d.platform.sent, "\n")
	assert.Contains(t, all, "for bob", "what was said on the copy was sent")
	assert.NotContains(t, all, "SECRET")
}

func TestAPageWithoutATitleKeepsItsCopy(t *testing.T) {
	d := talk(t)
	untitled := ""
	_, err := d.home.ChangePage(t.Context(), participant.OwnerID, d.page.ID,
		document.CoworkPageEdit{Title: &untitled, Version: d.page.Version})
	require.NoError(t, err)

	require.NoError(t, d.shares.SyncCoworkShares(t.Context()))

	assert.Equal(t, everything, d.onPlatform())
}

func TestAServerWithoutConversationsStillLetsAShareEnd(t *testing.T) {
	d := newDesk(t, "body")
	d.share(t)
	d.platform.copies[d.page.ID].Comments = []document.Comment{{ID: "c1", Author: bob, Body: "old", At: time.Now()}}
	d.platform.before = failsOn("list", document.ErrUnsupported)

	require.NoError(t, d.unshare(t))

	assert.Empty(t, d.platform.copies)
	assert.Equal(t, []string{"old"}, d.kept(t))
}

func TestAPlaceFollowsARecipientsMergedEdit(t *testing.T) {
	d := newDesk(t, "The pelican lands at dawn.")
	d.add(t, document.CommentDraft{Body: "mine", Place: &document.CommentPlaceDraft{Quote: "pelican"}})
	d.share(t)
	d.platform.write(d.page.ID, "Early, before anyone: The pelican lands at dawn.")

	require.NoError(t, d.shares.SyncCoworkShares(t.Context()))

	list, err := d.home.Conversations(t.Context(), d.page.ID, document.CommentQuery{})
	require.NoError(t, err)
	assert.Equal(t, 26, *list.Threads[0].Place.Start)
}

func TestTheCopysPlacesAreAnsweredInThePCsBody(t *testing.T) {
	d := talk(t)
	body := "Mine first. The pelican lands at dawn."
	_, err := d.home.ChangePage(t.Context(), participant.OwnerID, d.page.ID,
		document.CoworkPageEdit{Body: &body, Version: d.page.Version})
	require.NoError(t, err)

	list, err := d.comments.CoworkComments(t.Context(), d.on(), document.CommentQuery{})

	require.NoError(t, err)
	require.Len(t, list.Threads, 1)
	assert.Equal(t, 16, *list.Threads[0].Place.Start, "the copy has not the owner's words yet")
}
