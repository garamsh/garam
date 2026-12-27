package app_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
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
	// going runs while the store is told that a copy is gone.
	going func()
}

func (f *failingHome) CopyGone(ctx context.Context, page string) error {
	if f.going != nil {
		f.going()
	}
	return f.Store.CopyGone(ctx, page)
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
	marks    marks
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
	d := &desk{
		root: filepath.Join(t.TempDir(), "cowork"), ring: &pagetest.Keyring{},
		platform: newPlatformCopies(), marks: marks{},
	}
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
	d.shares = app.NewCoworkShareService(store, d.platform, store.Shares(), d.home, d.marks, func(string, any) {})
	d.comments = app.NewCoworkCommentService(d.shares)
}

func (d *desk) on() document.CommentedPage { return document.CommentedPage{Page: d.page.ID} }

// mine and theirs are the page as a caller names it for a conversation
// this PC alone holds, and for one of the copy.
func (d *desk) mine() document.CommentedPage   { return d.side(true) }
func (d *desk) theirs() document.CommentedPage { return d.side(false) }

func (d *desk) side(unshared bool) document.CommentedPage {
	on := d.on()
	on.Unshared = &unshared
	return on
}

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
	on := d.on()
	if draft.Thread != "" {
		on = d.mine()
	}
	out, err := d.comments.AddCoworkComment(t.Context(), on, draft)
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

	delete(d.marks, d.page.ID)

	require.NoError(t, d.unshare(t))

	assert.True(t, d.marks[d.page.ID].Outside(), "what others wrote comes home marked")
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
	// Both wrote since the last sync: the recipient after the words, the
	// owner before them.
	body := "Mine.\nThe pelican lands at dawn."
	_, err := d.home.ChangePage(t.Context(), participant.OwnerID, d.page.ID,
		document.CoworkPageEdit{Body: &body, Version: d.page.Version})
	require.NoError(t, err)
	d.platform.write(d.page.ID, "The pelican lands at dawn.\nBob's.")

	require.NoError(t, d.unshare(t))

	got, err := d.home.Conversations(t.Context(), d.page.ID, document.CommentQuery{})
	require.NoError(t, err)
	assert.Equal(t, 10, *got.Threads[0].Place.Start)
	assert.Equal(t, 17, *got.Threads[0].Place.End)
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
	_, err := d.comments.ChangeCoworkComment(t.Context(), d.mine(), mine.ID, document.CommentChange{Body: &body})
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

func TestAPageWithoutATitleIsSharedSyncedAndTakenBack(t *testing.T) {
	d := newDesk(t, "body")
	untitled, body := "", "written untitled"
	p, err := d.home.ChangePage(t.Context(), participant.OwnerID, d.page.ID,
		document.CoworkPageEdit{Title: &untitled, Version: d.page.Version})
	require.NoError(t, err)

	d.share(t)
	_, err = d.home.ChangePage(t.Context(), participant.OwnerID, d.page.ID,
		document.CoworkPageEdit{Body: &body, Version: p.Version})
	require.NoError(t, err)
	require.NoError(t, d.shares.SyncCoworkShares(t.Context()))

	assert.Equal(t, body, d.platform.copies[d.page.ID].Body)
	assert.Equal(t, "Untitled", d.platform.copies[d.page.ID].Name)
	d.platform.write(d.page.ID, "written untitled, then by bob")
	require.NoError(t, d.unshare(t))
	assert.Empty(t, d.platform.copies)
	got, err := d.home.Page(t.Context(), d.page.ID)
	require.NoError(t, err)
	assert.Equal(t, "written untitled, then by bob", *got.Body)
}

func TestAServerWithoutConversationsKeepsTheCopy(t *testing.T) {
	answers := map[string]func(d *desk){
		"no route":    func(d *desk) { d.platform.before = failsOn("list", document.ErrUnsupported) },
		"no list yet": func(d *desk) { d.platform.flat = true },
	}
	for name, old := range answers {
		t.Run(name, func(t *testing.T) {
			d := newDesk(t, "body")
			d.share(t)
			old(d)

			err := d.unshare(t)

			assert.True(t, document.Coded(err, "cowork.comments_not_home"), "%v", err)
			assert.Contains(t, d.platform.copies, d.page.ID)
			assert.NotContains(t, strings.Join(d.platform.sent, "\n"), "delete[")
		})
	}
}

// A comment written before sharing is deleted while the page is shared,
// and then saved from an editor, or replied to from a box, that was
// still open.
func TestWordsForADeletedCommentOfThisPCNeverLeaveIt(t *testing.T) {
	d := newDesk(t, "body")
	mine := d.add(t, document.CommentDraft{Body: "SECRET-first"})
	d.share(t)
	bobs := d.platform.say(d.page.ID, "", bob, "theirs", nil)
	require.NoError(t, d.comments.DeleteCoworkComment(t.Context(), d.mine(), mine.ID))

	body := "SECRET-stale"
	unknown := func(err error) {
		t.Helper()
		assert.ErrorIs(t, err, document.ErrUnknownComment)
	}
	for _, on := range []document.CommentedPage{d.mine(), d.theirs(), d.on()} {
		_, err := d.comments.ChangeCoworkComment(t.Context(), on, mine.ID, document.CommentChange{Body: &body})
		unknown(err)
		_, err = d.comments.AddCoworkComment(t.Context(), on, document.CommentDraft{Body: body, Thread: mine.ID})
		unknown(err)
		unknown(d.comments.DeleteCoworkComment(t.Context(), on, mine.ID))
		_, err = d.comments.CoworkComments(t.Context(), on, document.CommentQuery{Thread: mine.ID})
		unknown(err)
	}

	assert.NotContains(t, strings.Join(d.platform.sent, "\n"), "SECRET")
	// The control: a comment of the copy, stated as one, is written there.
	said := "to bob"
	_, err := d.comments.ChangeCoworkComment(t.Context(), d.theirs(), bobs.ID, document.CommentChange{Body: &said})
	require.NoError(t, err)
	_, err = d.comments.AddCoworkComment(t.Context(), d.theirs(), document.CommentDraft{Body: said, Thread: bobs.ID})
	require.NoError(t, err)
	assert.Contains(t, strings.Join(d.platform.sent, "\n"), said)
}

func TestASideThatIsNotSoIsRefused(t *testing.T) {
	d := newDesk(t, "body")
	mine := d.add(t, document.CommentDraft{Body: "SECRET"})
	d.share(t)
	bobs := d.platform.say(d.page.ID, "", bob, "theirs", nil)

	body := "SECRET-edit"
	_, err := d.comments.ChangeCoworkComment(t.Context(), d.theirs(), mine.ID, document.CommentChange{Body: &body})
	assert.ErrorIs(t, err, document.ErrUnknownComment, "this PC's, stated as the copy's")
	_, err = d.comments.ChangeCoworkComment(t.Context(), d.mine(), bobs.ID, document.CommentChange{Body: &body})
	assert.ErrorIs(t, err, document.ErrUnknownComment, "the copy's, stated as this PC's")
	_, err = d.comments.AddCoworkComment(t.Context(), d.mine(), document.CommentDraft{Body: body})
	assert.ErrorIs(t, err, document.ErrUnknownComment, "a new one of a page no longer this PC's alone")
	assert.NotContains(t, strings.Join(d.platform.sent, "\n"), "SECRET")
}

func TestAServerThatStopsAnsweringHoldsUpNoOtherPage(t *testing.T) {
	d := newDesk(t, "body")
	d.share(t)
	other, err := d.home.CreatePage(t.Context(), participant.OwnerID, "", "")
	require.NoError(t, err)
	stuck, release := make(chan struct{}), make(chan struct{})
	d.platform.before = func(call string) error {
		if call == "read" {
			close(stuck)
			<-release
		}
		return nil
	}
	synced := make(chan error)
	go func() { synced <- d.shares.SyncCoworkShares(t.Context()) }()
	<-stuck

	added := make(chan error)
	go func() {
		_, err := d.comments.AddCoworkComment(t.Context(),
			document.CommentedPage{Page: other.ID}, document.CommentDraft{Body: "meanwhile"})
		added <- err
	}()

	select {
	case err := <-added:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Error("the comment waited on another page's server call")
		defer func() { <-added }()
	}
	close(release)
	require.NoError(t, <-synced)
}

// Nothing else is done on a page while the store takes in that its copy
// is gone.
func TestACopyFoundGoneIsTakenInWithThePageHeld(t *testing.T) {
	d := newDesk(t, "body")
	d.share(t)
	delete(d.platform.copies, d.page.ID)
	added := make(chan error)
	ran := false
	d.home.going = func() {
		ran = true
		go func() {
			_, err := d.comments.AddCoworkComment(t.Context(), d.on(), document.CommentDraft{Body: "meanwhile"})
			added <- err
		}()
		select {
		case <-added:
			t.Error("a comment was made while the share was ending")
			go func() { added <- nil }()
		case <-time.After(200 * time.Millisecond):
		}
	}

	_, err := d.shares.CoworkSharing(t.Context(), d.page.ID)

	require.NoError(t, err)
	require.True(t, ran)
	require.NoError(t, <-added)
}

func TestDamagedCommentsStopNeitherTheBodyNorTheRecipientsLoss(t *testing.T) {
	d := talk(t)
	file := d.commentsFile(t)
	require.NoError(t, os.WriteFile(file, []byte("damaged"), 0o600))
	d.start(t)
	d.platform.write(d.page.ID, "by bob")

	require.NoError(t, d.shares.SyncCoworkShares(t.Context()))

	got, err := d.home.Page(t.Context(), d.page.ID)
	require.NoError(t, err)
	assert.Equal(t, "by bob", *got.Body)
	err = d.unshare(t)
	assert.True(t, document.Coded(err, "cowork.comments_not_home"), "%v", err)
	assert.Empty(t, d.platform.shares[d.page.ID], "no one else reads it")
	assert.Equal(t, everything, d.onPlatform(), "the copy is kept")
	left, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, "damaged", string(left))
}

// commentsFile is where the page's comments are kept.
func (d *desk) commentsFile(t *testing.T) string {
	t.Helper()
	var found []string
	require.NoError(t, filepath.WalkDir(d.root, func(path string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() && strings.Contains(e.Name(), "comments") {
			found = append(found, path)
		}
		return err
	}))
	require.Len(t, found, 1)
	return found[0]
}

// The recipients are gone before anything is read, so nothing is said
// on the copy while it comes home, and its body's last words come too.
func TestEndingAShareTakesItFromTheRecipientsFirst(t *testing.T) {
	d := talk(t)
	d.platform.write(d.page.ID, "The pelican lands at dusk.")
	var calls []string
	d.platform.before = func(call string) error {
		calls = append(calls, call)
		return nil
	}

	require.NoError(t, d.unshare(t))

	require.NotEmpty(t, calls)
	assert.Equal(t, "share", calls[0])
	assert.Equal(t, "delete", calls[len(calls)-1])
	got, err := d.home.Page(t.Context(), d.page.ID)
	require.NoError(t, err)
	assert.Equal(t, "The pelican lands at dusk.", *got.Body)
}

func TestAShareWhoseRecipientsStayIsLeftAsItWas(t *testing.T) {
	d := talk(t)
	d.platform.before = failsOn("share", errors.New("stopped here"))

	require.Error(t, d.unshare(t))

	assert.Len(t, d.platform.shares[d.page.ID], 1)
	assert.Equal(t, everything, d.onPlatform())
	assert.NotContains(t, strings.Join(d.platform.sent, "\n"), "delete[")
}

func TestAnotherAccountLeavesASharedPageAlone(t *testing.T) {
	stranger := account.Person{ID: "grn:user:other", Name: "other"}
	for name, gone := range map[string]bool{"the copy is there": false, "the copy is gone": true} {
		t.Run(name, func(t *testing.T) {
			d := talk(t)
			d.platform.who = stranger
			if gone {
				delete(d.platform.copies, d.page.ID)
			}
			before := len(d.platform.sent)
			other := func(err error) {
				t.Helper()
				assert.True(t, document.Coded(err, "cowork.other_account"), "%v", err)
				var coded interface{ Params() map[string]string }
				if errors.As(err, &coded) {
					assert.Equal(t, "me", coded.Params()["account"])
				}
			}

			other(d.shares.SyncCoworkShares(t.Context()))
			other(d.unshare(t))
			_, err := d.shares.CoworkSharing(t.Context(), d.page.ID)
			other(err)
			// What this PC holds of the page is still read and added to.
			list, err := d.comments.CoworkComments(t.Context(), d.on(), document.CommentQuery{})
			require.NoError(t, err)
			require.NotNil(t, list.CopyUnread)
			assert.Equal(t, "cowork.other_account", list.CopyUnread.Code)
			assert.Equal(t, "me", list.CopyUnread.Account)
			assert.Empty(t, list.Threads)
			said, err := d.comments.AddCoworkComment(t.Context(), d.on(), document.CommentDraft{Body: "words"})
			require.NoError(t, err)
			assert.True(t, said.Unshared)
			list, err = d.comments.CoworkComments(t.Context(), d.on(), document.CommentQuery{})
			require.NoError(t, err)
			require.Len(t, list.Threads, 1)
			assert.True(t, list.Threads[0].Unshared)
			assert.Equal(t, said.ID, list.Threads[0].First.ID)

			assert.Len(t, d.platform.sent, before, "the copy is not reached for")
			states, err := d.home.Shares().Shared(t.Context())
			require.NoError(t, err)
			assert.Len(t, states, 1)
		})
	}
}

func TestAShareKeptWithoutAnAccountTakesTheOneThatReadsTheCopy(t *testing.T) {
	d := talk(t)
	forget := func() {
		states, err := d.home.Shares().Shared(t.Context())
		require.NoError(t, err)
		state := states[d.page.ID]
		state.Account, state.AccountName = "", ""
		require.NoError(t, d.home.Shares().Keep(t.Context(), d.page.ID, state))
	}
	account := func() string {
		states, err := d.home.Shares().Shared(t.Context())
		require.NoError(t, err)
		require.Contains(t, states, d.page.ID)
		return states[d.page.ID].Account
	}

	forget()
	d.platform.who.ID = "grn:user:other"
	err := d.shares.SyncCoworkShares(t.Context())
	assert.True(t, document.Coded(err, "cowork.copy_missing"), "%v", err)
	assert.Empty(t, account(), "and the page stays shared")

	d.platform.who = owner
	require.NoError(t, d.shares.SyncCoworkShares(t.Context()))
	assert.Equal(t, owner.ID, account())
}

func TestAnAccountChangedBetweenTwoReadsKeepsTheShare(t *testing.T) {
	d := talk(t)
	// A share kept before accounts were.
	state := d.state(t)
	state.Account, state.AccountName = "", ""
	require.NoError(t, d.home.Shares().Keep(t.Context(), d.page.ID, state))
	reads := 0
	d.platform.before = func(call string) error {
		if call != "read" {
			return nil
		}
		if reads++; reads == 1 {
			return nil
		}
		d.platform.who = account.Person{ID: "grn:user:other", Name: "other"}
		return errNoCopy
	}

	_, err := d.shares.CoworkSharing(t.Context(), d.page.ID)

	assert.True(t, document.Coded(err, "cowork.other_account"), "%v", err)
	d.shared(t, 1)
}

// A share that did not finish leaves a copy with no recipient, which
// takes no sync, and the person then deletes words of the page.
func TestSharingAgainPutsTheBodyBeforeAnyoneIsGivenIt(t *testing.T) {
	stops := map[string]func(t *testing.T, d *desk){
		"a first share": func(t *testing.T, d *desk) {
			d.platform.before = failsOn("share", errors.New("stopped here"))
			_, err := d.shares.SetCoworkShares(t.Context(), d.page.ID, []document.ShareDraft{{Recipient: bob}})
			require.Error(t, err)
		},
		"ending a share": func(t *testing.T, d *desk) {
			d.share(t)
			d.platform.before = failsOn("delete", errors.New("stopped here"))
			require.Error(t, d.unshare(t))
		},
	}
	for name, stop := range stops {
		t.Run(name, func(t *testing.T) {
			d := newDesk(t, "Keep this. SECRET.")
			stop(t, d)
			body := "Keep this."
			p, err := d.home.Page(t.Context(), d.page.ID)
			require.NoError(t, err)
			_, err = d.home.ChangePage(t.Context(), participant.OwnerID, d.page.ID,
				document.CoworkPageEdit{Body: &body, Version: p.Version})
			require.NoError(t, err)
			require.NoError(t, d.shares.SyncCoworkShares(t.Context()))

			// A body that does not go up is given to no one.
			d.platform.before = failsOn("put", errors.New("stopped here"))
			_, err = d.shares.SetCoworkShares(t.Context(), d.page.ID, []document.ShareDraft{{Recipient: bob}})
			require.Error(t, err)
			assert.Empty(t, d.platform.shares[d.page.ID])

			var calls []string
			d.platform.before = func(call string) error {
				if call == "put" || call == "share" {
					calls = append(calls, call+" "+d.platform.copies[d.page.ID].Body)
				}
				return nil
			}
			d.share(t)

			assert.Equal(t, []string{"put Keep this. SECRET.", "share Keep this."}, calls)
		})
	}
}

func TestABodyThatDoesNotGoUpHoldsBackNewReadersAlone(t *testing.T) {
	const carol, dan = "grn:acme:iam:user/carol", "grn:acme:iam:user/dan"
	d := newDesk(t, "body")
	to := func(who ...string) error {
		drafts := []document.ShareDraft{}
		for _, r := range who {
			drafts = append(drafts, document.ShareDraft{Recipient: r})
		}
		_, err := d.shares.SetCoworkShares(t.Context(), d.page.ID, drafts)
		return err
	}
	readers := func() []string {
		var out []string
		for _, s := range d.platform.shares[d.page.ID] {
			out = append(out, s.Recipient+" "+string(s.Role))
		}
		return out
	}
	require.NoError(t, to(bob, carol))
	body := "written since"
	p, err := d.home.Page(t.Context(), d.page.ID)
	require.NoError(t, err)
	_, err = d.home.ChangePage(t.Context(), participant.OwnerID, d.page.ID,
		document.CoworkPageEdit{Body: &body, Version: p.Version})
	require.NoError(t, err)
	d.platform.before = failsOn("put", errors.New("too large"))

	require.NoError(t, to(bob))
	assert.Equal(t, []string{bob + " "}, readers(), "a reader is taken off")
	_, err = d.shares.SetCoworkShares(t.Context(), d.page.ID, []document.ShareDraft{{Recipient: bob, Role: "viewer"}})
	require.NoError(t, err)
	assert.Equal(t, []string{bob + " viewer"}, readers(), "and a role changed")

	require.Error(t, to(bob, dan))
	require.Error(t, to(dan))
	assert.Equal(t, []string{bob + " viewer"}, readers(), "no one new is given an old body")
}

func TestARecipientsWriteDuringASharingIsTakenInAndTheBodyPutAgain(t *testing.T) {
	d := newDesk(t, "one\n\ntwo\n")
	d.share(t)
	body := "one, mine\n\ntwo\n"
	_, err := d.home.ChangePage(t.Context(), participant.OwnerID, d.page.ID,
		document.CoworkPageEdit{Body: &body, Version: d.page.Version})
	require.NoError(t, err)
	wrote := false
	d.platform.before = func(call string) error {
		if call == "put" && !wrote {
			wrote = true
			d.platform.write(d.page.ID, "one\n\ntwo, theirs\n")
		}
		return nil
	}

	_, err = d.shares.SetCoworkShares(t.Context(), d.page.ID,
		[]document.ShareDraft{{Recipient: bob}, {Recipient: "grn:acme:iam:user/carol"}})

	require.NoError(t, err)
	assert.Equal(t, "one, mine\n\ntwo, theirs\n", d.platform.copies[d.page.ID].Body)
	assert.Len(t, d.platform.shares[d.page.ID], 2)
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

func TestAShareWhoseCopyNoAccountHasIsForgottenOnlyWhenAsked(t *testing.T) {
	d := talk(t)
	// A share kept before accounts were, its copy gone.
	state := d.state(t)
	state.Account, state.AccountName = "", ""
	require.NoError(t, d.home.Shares().Keep(t.Context(), d.page.ID, state))
	delete(d.platform.copies, d.page.ID)

	list, err := d.comments.CoworkComments(t.Context(), d.on(), document.CommentQuery{})
	require.NoError(t, err)
	require.NotNil(t, list.CopyUnread)
	assert.Equal(t, "cowork.copy_missing", list.CopyUnread.Code)
	said := d.addOn(t, d.on(), document.CommentDraft{Body: "here"})
	assert.True(t, said.Unshared)
	require.Error(t, d.shares.SyncCoworkShares(t.Context()))
	d.shared(t, 1)

	require.NoError(t, d.shares.ForgetCoworkShare(t.Context(), d.page.ID))

	d.shared(t, 0)
	assert.Equal(t, []string{"here"}, d.kept(t))
}

func TestAShareWithACopyIsNotForgotten(t *testing.T) {
	d := talk(t)

	assert.ErrorIs(t, d.shares.ForgetCoworkShare(t.Context(), d.page.ID), document.ErrShareKept)
	d.platform.who = account.Person{ID: "grn:user:other", Name: "other"}
	err := d.shares.ForgetCoworkShare(t.Context(), d.page.ID)

	assert.True(t, document.Coded(err, "cowork.other_account"), "%v", err)
	d.shared(t, 1)
}

func TestAnAccountChangedUnderACallLosesNoShare(t *testing.T) {
	calls := map[string]struct {
		on  string
		run func(t *testing.T, d *desk) error
	}{
		"reading who it is shared with": {"read", func(t *testing.T, d *desk) error {
			_, err := d.shares.CoworkSharing(t.Context(), d.page.ID)
			return err
		}},
		"syncing":               {"read", func(t *testing.T, d *desk) error { return d.shares.SyncCoworkShares(t.Context()) }},
		"taking the recipients": {"share", func(t *testing.T, d *desk) error { return d.unshare(t) }},
		"bringing home":         {"read", func(t *testing.T, d *desk) error { return d.unshare(t) }},
		"deleting a trashed page's copy": {"delete", func(t *testing.T, d *desk) error {
			require.NoError(t, d.home.TrashPage(t.Context(), participant.OwnerID, d.page.ID))
			require.NoError(t, d.home.PurgePage(t.Context(), d.page.ID))
			return d.shares.SyncCoworkShares(t.Context())
		}},
	}
	for name, c := range calls {
		t.Run(name, func(t *testing.T) {
			d := talk(t)
			d.platform.before = func(call string) error {
				if call != c.on {
					return nil
				}
				d.platform.who = account.Person{ID: "grn:user:other", Name: "other"}
				return errNoCopy
			}
			// A delete answered not found is taken for done.
			if c.on == "delete" {
				d.platform.before = func(call string) error {
					if call == c.on {
						d.platform.who = account.Person{ID: "grn:user:other", Name: "other"}
					}
					return nil
				}
			}

			err := c.run(t, d)

			assert.True(t, document.Coded(err, "cowork.other_account"), "%v", err)
			d.shared(t, 1)
		})
	}
}

func TestADeletedCommentStaysDeletedWhenAShareEndsAgain(t *testing.T) {
	d := talk(t)
	d.platform.before = failsOn("delete", errors.New("stopped here"))
	require.Error(t, d.unshare(t))
	d.platform.before = nil
	d.share(t)
	// Gone from the copy, as its writer deleting it leaves it.
	said := d.platform.said[d.page.ID]
	d.platform.said[d.page.ID] = said[:1]
	d.platform.revisions[d.page.ID]++
	// The copy goes before anything reads it again.
	delete(d.platform.copies, d.page.ID)
	require.NoError(t, d.shares.SyncCoworkShares(t.Context()))

	d.shared(t, 0)
	assert.Empty(t, d.kept(t), "what was read before is not brought back")
}

func TestDamagedCommentsLeaveTheCopysListAndAreSetAsideWhenAsked(t *testing.T) {
	d := talk(t)
	first := d.platform.said[d.page.ID][0].Thread.ID
	file := d.commentsFile(t)
	require.NoError(t, os.WriteFile(file, []byte("damaged"), 0o600))
	d.start(t)

	list, err := d.comments.CoworkComments(t.Context(), d.on(), document.CommentQuery{})
	require.NoError(t, err)
	require.NotNil(t, list.OwnUnread)
	assert.Equal(t, "cowork.comments_damaged", list.OwnUnread.Code)
	require.Len(t, list.Threads, 1)
	_, err = d.comments.CoworkComments(t.Context(), d.theirs(), document.CommentQuery{Thread: first})
	require.NoError(t, err)
	body := "edited"
	_, err = d.comments.ChangeCoworkComment(t.Context(), d.theirs(), first, document.CommentChange{Body: &body})
	assert.True(t, document.Coded(err, "cowork.comments_damaged"), "%v", err)

	require.Error(t, d.unshare(t))
	puts := d.count("put")
	mine := "written after access was taken"
	p, err := d.home.Page(t.Context(), d.page.ID)
	require.NoError(t, err)
	_, err = d.home.ChangePage(t.Context(), participant.OwnerID, d.page.ID,
		document.CoworkPageEdit{Body: &mine, Version: p.Version})
	require.NoError(t, err)
	require.NoError(t, d.shares.SyncCoworkShares(t.Context()))
	assert.Equal(t, puts, d.count("put"), "no one reads the copy")

	require.NoError(t, d.comments.SetAsideCoworkComments(t.Context(), d.page.ID))

	var aside []byte
	require.NoError(t, filepath.WalkDir(d.root, func(path string, e fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".damaged") {
			aside, err = os.ReadFile(path)
		}
		return err
	}))
	assert.Equal(t, "damaged", string(aside))
	d.start(t)
	require.NoError(t, d.unshare(t))
	assert.Equal(t, everything, d.kept(t))

	// Deleting the page for good takes what was set aside with it.
	require.NoError(t, d.home.TrashPage(t.Context(), participant.OwnerID, d.page.ID))
	require.NoError(t, d.home.PurgePage(t.Context(), d.page.ID))
	require.NoError(t, filepath.WalkDir(d.root, func(path string, _ fs.DirEntry, err error) error {
		assert.NotContains(t, path, d.page.ID)
		return err
	}))
}

func TestCommentsThatOpenAreNotSetAside(t *testing.T) {
	d := talk(t)
	d.add(t, document.CommentDraft{Body: "four"})
	require.NoError(t, d.unshare(t))

	err := d.comments.SetAsideCoworkComments(t.Context(), d.page.ID)

	assert.ErrorIs(t, err, document.ErrCommentsReadable)
	assert.NotEmpty(t, d.kept(t))
}

// state is what is kept of the page's sharing.
func (d *desk) state(t *testing.T) document.ShareState {
	t.Helper()
	states, err := d.home.Shares().Shared(t.Context())
	require.NoError(t, err)
	require.Contains(t, states, d.page.ID)
	return states[d.page.ID]
}

// shared asserts how many pages are kept as shared.
func (d *desk) shared(t *testing.T, n int) {
	t.Helper()
	states, err := d.home.Shares().Shared(t.Context())
	require.NoError(t, err)
	assert.Len(t, states, n)
}

// count is how many calls of the name this PC made.
func (d *desk) count(name string) int {
	n := 0
	for _, sent := range d.platform.sent {
		if strings.HasPrefix(sent, name+"[") {
			n++
		}
	}
	return n
}

func (d *desk) addOn(t *testing.T, on document.CommentedPage, draft document.CommentDraft) document.Comment {
	t.Helper()
	out, err := d.comments.AddCoworkComment(t.Context(), on, draft)
	require.NoError(t, err)
	return out
}

// A comment a person writes, whomever it mentions or answers, is a
// comment and nothing more: no task is made of it and no bot is called
// but by its notice (garam#3296).
func TestCoworkCommentService_StartsNoTaskOrRun(t *testing.T) {
	t.Run("on a personal page", func(t *testing.T) {
		d := newDesk(t, "words")
		tasks := document.NewTaskService(d.home.Store, ownerAndBots{}, nil, time.Now)
		asked, err := d.home.AddComment(t.Context(), "bot", d.page.ID, document.CommentDraft{Body: "which?"})
		require.NoError(t, err)

		d.add(t, document.CommentDraft{Body: "[@bot](person:bot) look"})
		d.add(t, document.CommentDraft{Body: "[@bot](person:bot) do it", Thread: asked.Thread})

		noTasks(t, tasks, d.page.ID)
		// The control: the mention and the reply did reach the bot.
		told, err := tasks.Notices(t.Context(), "bot")
		require.NoError(t, err)
		assert.Len(t, told, 2)
	})

	t.Run("on an organization's page", func(t *testing.T) {
		d := newDesk(t, "words")
		tasks := document.NewTaskService(d.home.Store, ownerAndBots{}, nil, time.Now)
		on := document.CommentedPage{Space: "acme", Page: "p1"}

		_, err := d.comments.AddCoworkComment(t.Context(), on, document.CommentDraft{Body: "[@bot](person:bot) look"})
		require.NoError(t, err)

		require.Len(t, d.platform.sent, 1, "the comment is the one call made")
		assert.Contains(t, d.platform.sent[0], "person:bot")
		noTasks(t, tasks, "")
	})
}

// noTasks fails where the bot or the owner has a task, on page too where
// one is named.
func noTasks(t *testing.T, tasks *document.TaskService, page string) {
	t.Helper()
	for _, who := range []string{participant.OwnerID, "bot"} {
		list, err := tasks.Tasks(t.Context(), who)
		require.NoError(t, err)
		assert.Empty(t, list.Tasks, who)
		if page != "" {
			on, err := tasks.PageTasks(t.Context(), who, page)
			require.NoError(t, err)
			assert.Empty(t, on, who)
		}
	}
}

func TestCoworkShareService_SaysSignedOutWhetherThisPCSharesAPage(t *testing.T) {
	d := newDesk(t, "words")
	before, err := d.shares.CoworkShared(t.Context(), d.page.ID)
	require.NoError(t, err)
	d.share(t)
	d.platform.before = func(string) error { return errors.New("offline") }

	after, err := d.shares.CoworkShared(t.Context(), d.page.ID)

	require.NoError(t, err)
	assert.False(t, before)
	assert.True(t, after)
}
