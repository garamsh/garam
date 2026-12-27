package app

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// Sharing a Cowork page, publishing an organization's and exporting
// either (platform ADR-0299, mockup 14 screen 09). A personal page
// lives on this PC: sharing it keeps a copy of that page alone on the
// platform, which this PC brings in step while it is on, so its
// recipients read the last content sent while it is off. What a
// recipient allowed to edit wrote comes down the next time this PC
// syncs, merged into the page; unsharing deletes the copy.

// OrgCoworkSharing is the sharing of an organization's pages, as the
// signed-in account reaches it.
type OrgCoworkSharing interface {
	OrgCoworkSharing(ctx context.Context, org, id string) (document.PageSharing, error)
	OrgCoworkManagers(ctx context.Context, org, id string) (*document.PageManagers, error)
	SetOrgCoworkShares(ctx context.Context, org, id string, shares []document.ShareDraft, listedOnly *bool) (document.PageSharing, error)
	PublishOrgCoworkNode(ctx context.Context, org, id string) (document.PageSharing, error)
	UnpublishOrgCoworkNode(ctx context.Context, org, id string) (document.PageSharing, error)
	ExportOrgCoworkNode(ctx context.Context, org, id string, format document.ExportFormat) (document.ExportFile, error)
}

// Sharing answers who a page of the organization is shared with and its
// public link.
func (s *OrgCoworkService) Sharing(ctx context.Context, org, id string) (document.PageSharing, error) {
	return s.cowork.OrgCoworkSharing(ctx, org, id)
}

// Managers answers who manages a page of the organization.
func (s *OrgCoworkService) Managers(ctx context.Context, org, id string) (*document.PageManagers, error) {
	return s.cowork.OrgCoworkManagers(ctx, org, id)
}

// SetShares sets who a page of the organization is shared with, and,
// where listedOnly is given, whether only those listed reach it.
func (s *OrgCoworkService) SetShares(ctx context.Context, org, id string, shares []document.ShareDraft, listedOnly *bool) (document.PageSharing, error) {
	return s.cowork.SetOrgCoworkShares(ctx, org, id, shares, listedOnly)
}

// Publish publishes a page of the organization at a public link.
func (s *OrgCoworkService) Publish(ctx context.Context, org, id string) (document.PageSharing, error) {
	return s.cowork.PublishOrgCoworkNode(ctx, org, id)
}

// Unpublish takes a page of the organization off its public link.
func (s *OrgCoworkService) Unpublish(ctx context.Context, org, id string) (document.PageSharing, error) {
	return s.cowork.UnpublishOrgCoworkNode(ctx, org, id)
}

// Export answers a page of the organization as a file to save.
func (s *OrgCoworkService) Export(ctx context.Context, org, id string, format document.ExportFormat) (document.ExportFile, error) {
	return s.cowork.ExportOrgCoworkNode(ctx, org, id, format)
}

// SharedCopies are the copies the platform keeps of the person's
// shared personal pages, as the signed-in account reaches them.
type SharedCopies interface {
	SharedCopies(ctx context.Context) (document.SharedCopies, error)
	SharedCopy(ctx context.Context, source string) (document.SharedCopy, error)
	PutSharedCopy(ctx context.Context, source, name, body string, version int) (document.SharedCopy, error)
	DeleteSharedCopy(ctx context.Context, source string, commentsRevision *int64) error
	SetSharedCopyShares(ctx context.Context, source string, shares []document.ShareDraft) (document.SharedCopy, error)
	CoworkRecipients(ctx context.Context) ([]document.Recipient, error)
	Who(ctx context.Context) (account.Person, error)
	CommentCalls
}

var (
	_ SharedCopies     = (*account.Client)(nil)
	_ OrgCoworkSharing = (*account.Client)(nil)
)

// SharedPages are the pages of this PC that are shared and exported,
// found by ID.
type SharedPages interface {
	PageNode(ctx context.Context, id string) (document.Node, error)
	ChangePage(ctx context.Context, editor, id string, e document.CoworkPageEdit) (document.CoworkPage, error)
}

// ShareStates keeps, on this PC, what it last sent or took in of each
// shared personal page.
type ShareStates interface {
	Shared(ctx context.Context) (map[string]document.ShareState, error)
	Keep(ctx context.Context, id string, s document.ShareState) error
	Forget(ctx context.Context, id string) error
}

// ItemMarks keeps which pages bear the outside mark (ADR-0450
// decisions 9 and 13).
type ItemMarks interface {
	MarkItems(ctx context.Context, items []string, marks message.Marks) error
	ItemsMarked(ctx context.Context, items []string) (message.Marks, error)
}

// sharesMarked is the item whose mark says that the pages shared before
// marks were kept have been marked. No page has such an ID.
const sharesMarked = "pages-shared-before-marks"

// syncEvery is how often this PC brings the shared personal pages in
// step when nothing asks it to sooner.
const syncEvery = 30 * time.Second

// CoworkShareService shares the personal space's pages through their
// copies on the platform and exports them, and keeps the copies in
// step while the app runs.
type CoworkShareService struct {
	pages  SharedPages
	copies SharedCopies
	states ShareStates
	own    OwnComments
	marks  ItemMarks
	emit   func(event string, data any)
	wake   chan struct{}
	// locks keeps, for each page, a sync, a comment and a change of who
	// it is shared with apart. A page waits on no other's calls.
	locks sync.Map
}

// lock takes the page id, and answers what releases it.
func (s *CoworkShareService) lock(id string) func() {
	v, _ := s.locks.LoadOrStore(id, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// NewCoworkShareService returns the service over the personal Cowork,
// the platform's copies, this PC's record of them and the comments it
// keeps, which sends the page each change a sync makes through emit.
func NewCoworkShareService(pages SharedPages, copies SharedCopies, states ShareStates, own OwnComments, marks ItemMarks, emit func(event string, data any)) *CoworkShareService {
	return &CoworkShareService{pages: pages, copies: copies, states: states, own: own, marks: marks, emit: emit, wake: make(chan struct{}, 1)}
}

// page reads a personal page that is shared and exported.
func (s *CoworkShareService) page(ctx context.Context, id string) (document.Node, error) {
	n, err := s.pages.PageNode(ctx, id)
	if err != nil {
		return document.Node{}, err
	}
	return n, document.Shareable(n)
}

// CoworkShared says whether this PC shares the page id, by its own
// record: it asks nobody, so it answers signed out and offline.
func (s *CoworkShareService) CoworkShared(ctx context.Context, id string) (bool, error) {
	_, shared, err := s.state(ctx, id)
	return shared, err
}

// CoworkSharing answers who a personal page is shared with, who it may
// be shared with and what is said about it.
func (s *CoworkShareService) CoworkSharing(ctx context.Context, id string) (document.PageSharing, error) {
	if _, err := s.page(ctx, id); err != nil {
		return document.PageSharing{}, err
	}
	recipients, err := s.copies.CoworkRecipients(ctx)
	if err != nil {
		return document.PageSharing{}, err
	}
	out := document.PageSharing{Shares: []document.Share{}, Recipients: recipients}
	c, shared, err := s.read(ctx, id)
	if err != nil || !shared {
		return out, err
	}
	list, err := s.copies.SharedCopies(ctx)
	if err != nil {
		return document.PageSharing{}, err
	}
	synced := c.SyncedAt
	out.Shared, out.SyncedAt, out.Shares = true, &synced, c.Shares
	out.Bytes, out.Limit = list.Bytes, list.Limit
	return out, nil
}

// read answers the copy of the page id, if it is shared. A copy its own
// account no longer has ends the sharing.
func (s *CoworkShareService) read(ctx context.Context, id string) (document.SharedCopy, bool, error) {
	defer s.lock(id)()
	state, shared, err := s.state(ctx, id)
	if err != nil || !shared {
		return document.SharedCopy{}, false, err
	}
	if state, err = s.sharer(ctx, id, state); err != nil {
		return document.SharedCopy{}, false, err
	}
	c, err := s.copies.SharedCopy(ctx, id)
	if errorx.KindOf(err) == errorx.KindNotFound {
		return document.SharedCopy{}, false, s.ended(ctx, id, state)
	}
	return c, err == nil, err
}

// same refuses where the account that shares the page of state is no
// longer the one signed in, so that an answer got meanwhile is not
// taken to speak of the page's copy.
func (s *CoworkShareService) same(ctx context.Context, state document.ShareState) error {
	if state.Account == "" {
		return nil
	}
	me, err := s.copies.Who(ctx)
	if err == nil && me.ID != state.Account {
		err = document.ErrOtherAccount(state.AccountName)
	}
	return err
}

// ended is gone for a copy a server call just found gone, kept where
// the account changed under the call. The page is held.
func (s *CoworkShareService) ended(ctx context.Context, id string, state document.ShareState) error {
	if err := s.same(ctx, state); err != nil {
		return err
	}
	return s.gone(ctx, id)
}

// ForgetCoworkShare forgets that the page id is shared, for a person
// who confirms it: the one way out where no account this PC knows of
// has the copy. Comments that do not open stay as they are.
func (s *CoworkShareService) ForgetCoworkShare(ctx context.Context, id string) error {
	defer s.lock(id)()
	state, shared, err := s.state(ctx, id)
	if err != nil || !shared {
		return err
	}
	_, err = s.sharer(ctx, id, state)
	if err == nil {
		return document.ErrShareKept
	}
	if !document.Coded(err, document.CodeCopyMissing) {
		return err
	}
	if err := s.own.CopyGone(ctx, id); err != nil {
		if !document.Coded(err, document.CodeDamagedComments) {
			return err
		}
		slog.Warn("a forgotten share's comments do not open", "page", id, "error", err)
	}
	s.emit(CoworkChanged, CoworkNamed{Node: id})
	return s.states.Forget(ctx, id)
}

// state answers what this PC records of the page's copy, if it has one.
func (s *CoworkShareService) state(ctx context.Context, id string) (document.ShareState, bool, error) {
	states, err := s.states.Shared(ctx)
	if err != nil {
		return document.ShareState{}, false, err
	}
	state, ok := states[id]
	return state, ok, nil
}

// sharer refuses an account other than the one that shares the page id,
// so that what it is answered speaks of that page's copy. A state that
// names no account takes the one that reads the copy. The page is held.
func (s *CoworkShareService) sharer(ctx context.Context, id string, state document.ShareState) (document.ShareState, error) {
	me, err := s.copies.Who(ctx)
	if err != nil {
		return state, err
	}
	if state.Account != "" {
		if state.Account != me.ID {
			return state, document.ErrOtherAccount(state.AccountName)
		}
		return state, nil
	}
	_, err = s.copies.SharedCopy(ctx, id)
	if errorx.KindOf(err) == errorx.KindNotFound {
		return state, document.ErrCopyMissing
	}
	if err != nil {
		return state, err
	}
	state.Account, state.AccountName = me.ID, me.Name
	return state, s.states.Keep(ctx, id, state)
}

// SetCoworkShares sets who a personal page is shared with. The first
// share keeps a copy of the page on the platform, without the comments
// made before; sharing it with no one brings the copy's comments home
// and deletes it.
func (s *CoworkShareService) SetCoworkShares(ctx context.Context, id string, shares []document.ShareDraft) (document.PageSharing, error) {
	n, err := s.page(ctx, id)
	if err != nil {
		return document.PageSharing{}, err
	}
	earlier, err := s.change(ctx, n, shares)
	if err != nil {
		return document.PageSharing{}, err
	}
	out, err := s.CoworkSharing(ctx, id)
	out.EarlierComments = earlier
	return out, err
}

// change makes shares who the page n is shared with, and says whether
// this shared it for the first time over comments kept on this PC.
func (s *CoworkShareService) change(ctx context.Context, n document.Node, shares []document.ShareDraft) (bool, error) {
	defer s.lock(n.ID)()
	state, shared, err := s.state(ctx, n.ID)
	if err != nil {
		return false, err
	}
	if shared {
		if state, err = s.sharer(ctx, n.ID, state); err != nil {
			return false, err
		}
	}
	if len(shares) == 0 {
		return false, s.unshare(ctx, n.ID, state, shared)
	}
	earlier := false
	if !shared {
		if earlier, err = s.commented(ctx, n.ID); err != nil {
			return false, err
		}
		if err := s.makeCopy(ctx, n); err != nil {
			return false, err
		}
	} else if err := s.admit(ctx, n.ID, state, shares); err != nil {
		return false, err
	}
	if _, err := s.copies.SetSharedCopyShares(ctx, n.ID, shares); err != nil {
		return earlier, err
	}
	// Comments that do not open hold no share back.
	if err := s.own.CopyStays(ctx, n.ID); err != nil {
		slog.Warn("a shared page's earlier reading was not dropped", "page", n.ID, "error", err)
	}
	return earlier, nil
}

// admit readies the copy for shares. Where they give it to someone who
// does not read it now, the page as it stands is put there first,
// taking in what was written there, so that the new reader gets nothing
// since deleted here. Taking someone off or changing a role waits for
// no body. The page is held.
func (s *CoworkShareService) admit(ctx context.Context, id string, state document.ShareState, shares []document.ShareDraft) error {
	c, err := s.copies.SharedCopy(ctx, id)
	if err != nil {
		return err
	}
	added := slices.ContainsFunc(shares, func(d document.ShareDraft) bool {
		return !slices.ContainsFunc(c.Shares, func(have document.Share) bool { return have.Recipient == d.Recipient })
	})
	if !added {
		return nil
	}
	n, err := s.pages.PageNode(ctx, id)
	if err != nil {
		return err
	}
	if n, state, err = s.takeIn(ctx, n, state, c); err != nil {
		return err
	}
	state, err = s.push(ctx, id, n, state)
	// A recipient wrote since the read: take that in and try once more.
	if errors.Is(err, document.ErrCopyVersion) {
		if c, err = s.copies.SharedCopy(ctx, id); err == nil {
			if n, state, err = s.takeIn(ctx, n, state, c); err == nil {
				state, err = s.push(ctx, id, n, state)
			}
		}
	}
	// What was taken in stays taken in where the copy takes nothing.
	return errors.Join(err, s.states.Keep(ctx, id, state))
}

// push writes the page n over its copy where they differ, and answers
// what the copy then holds.
func (s *CoworkShareService) push(ctx context.Context, id string, n document.Node, state document.ShareState) (document.ShareState, error) {
	name := document.CopyName(n.Name)
	body, err := s.outward(ctx, n.Body)
	if err != nil || name == state.Name && body == state.Body {
		return state, err
	}
	put, err := s.copies.PutSharedCopy(ctx, id, name, body, state.Version)
	if err != nil {
		return state, err
	}
	state.Version, state.Name, state.Body = put.Version, put.Name, put.Body
	return state, nil
}

// commented says whether this PC holds a comment on the page.
func (s *CoworkShareService) commented(ctx context.Context, id string) (bool, error) {
	for _, resolved := range []bool{false, true} {
		list, err := s.own.Conversations(ctx, id, document.CommentQuery{Resolved: resolved})
		if err != nil || len(list.Threads) > 0 {
			return err == nil, err
		}
	}
	return false, nil
}

// makeCopy keeps the first copy of the page n. A copy this PC forgot,
// kept from before, is written over as it stands.
func (s *CoworkShareService) makeCopy(ctx context.Context, n document.Node) error {
	me, err := s.copies.Who(ctx)
	if err != nil {
		return err
	}
	name := document.CopyName(n.Name)
	body, err := s.outward(ctx, n.Body)
	if err != nil {
		return err
	}
	c, err := s.copies.PutSharedCopy(ctx, n.ID, name, body, 0)
	if errors.Is(err, document.ErrCopyVersion) || errorx.KindOf(err) == errorx.KindAborted {
		var kept document.SharedCopy
		if kept, err = s.copies.SharedCopy(ctx, n.ID); err != nil {
			return err
		}
		if kept.Name == name && kept.Body == body {
			c = kept
		} else if c, err = s.copies.PutSharedCopy(ctx, n.ID, name, body, kept.Version); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	return s.states.Keep(ctx, n.ID, document.ShareState{
		Version: c.Version, Name: c.Name, Body: c.Body, Account: me.ID, AccountName: me.Name,
	})
}

// ExportCoworkPage answers a personal page as a file to save.
func (s *CoworkShareService) ExportCoworkPage(ctx context.Context, id string, format document.ExportFormat) (document.ExportFile, error) {
	n, err := s.page(ctx, id)
	if err != nil {
		return document.ExportFile{}, err
	}
	return document.Export(document.CopyName(n.Name), n.Body, format)
}

// touch asks for a sync soon.
func (s *CoworkShareService) touch() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// markShared marks, once, the pages this PC already shares: what others
// wrote into them before marks were kept cannot be told apart.
func (s *CoworkShareService) markShared(ctx context.Context) error {
	done, err := s.marks.ItemsMarked(ctx, []string{sharesMarked})
	if err != nil || done != 0 {
		return err
	}
	shared, err := s.states.Shared(ctx)
	if err != nil {
		return err
	}
	return s.marks.MarkItems(ctx, append(slices.Collect(maps.Keys(shared)), sharesMarked), message.MarkOutside)
}

// SyncCoworkShares brings every shared personal page and its copy in
// step: what a recipient wrote comes down into the page, merged into
// what the owner wrote since, and what the page holds goes up. A page
// deleted for good stops being shared; one in the trash waits.
func (s *CoworkShareService) SyncCoworkShares(ctx context.Context) error {
	if err := s.markShared(ctx); err != nil {
		return err
	}
	states, err := s.states.Shared(ctx)
	if err != nil {
		return err
	}
	var first error
	for id := range states {
		if err := s.syncShared(ctx, id); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// syncShared syncs the page id if it is still shared.
func (s *CoworkShareService) syncShared(ctx context.Context, id string) error {
	defer s.lock(id)()
	state, shared, err := s.state(ctx, id)
	if err != nil || !shared {
		return err
	}
	return s.sync(ctx, id, state)
}

// sync brings one shared page and its copy in step. The page is held.
func (s *CoworkShareService) sync(ctx context.Context, id string, state document.ShareState) error {
	n, err := s.pages.PageNode(ctx, id)
	deleted := false
	if errors.Is(err, document.ErrUnknownNode) {
		// A page whose file did not open is no page here either: its
		// copy stays.
		if deleted, err = s.own.PageDeleted(ctx, id); err != nil || !deleted {
			return err
		}
	}
	if err != nil {
		return err
	}
	if !deleted && document.InTrash(n.Path) {
		return nil
	}
	if state, err = s.sharer(ctx, id, state); err != nil {
		return err
	}
	if deleted {
		if err := s.copies.DeleteSharedCopy(ctx, id, nil); err != nil {
			return err
		}
		if err := s.same(ctx, state); err != nil {
			return err
		}
		return s.states.Forget(ctx, id)
	}
	c, err := s.copies.SharedCopy(ctx, id)
	if errorx.KindOf(err) == errorx.KindNotFound {
		return s.ended(ctx, id, state)
	}
	if err != nil {
		return err
	}
	if c.CommentsState != nil {
		// Comments that do not open hold up no body.
		news, err := s.own.CopyState(ctx, id, *c.CommentsState)
		if err != nil {
			slog.Warn("a shared page's comments were not counted", "page", id, "error", err)
		}
		if news && err == nil {
			s.emit(CoworkChanged, CoworkNamed{Node: id})
		}
	}
	if n, state, err = s.takeIn(ctx, n, state, c); err != nil {
		return err
	}
	// A copy no one reads takes nothing more: its sharing is ending.
	if len(c.Shares) == 0 {
		return s.states.Keep(ctx, id, state)
	}
	state, err = s.push(ctx, id, n, state)
	if errors.Is(err, document.ErrCopyVersion) {
		// A recipient wrote since the read: the next sync takes it in.
		s.touch()
		err = nil
	}
	if err != nil {
		return err
	}
	return s.states.Keep(ctx, id, state)
}

// takeIn merges what was written on the copy c since state into the
// page n, and answers both as they stand then.
func (s *CoworkShareService) takeIn(ctx context.Context, n document.Node, state document.ShareState, c document.SharedCopy) (document.Node, document.ShareState, error) {
	if c.Version == state.Version {
		return n, state, nil
	}
	// A recipient wrote. Where both changed the same place, the
	// recipient's text is the page's and the owner's stays the version
	// before it in the page's history.
	theirs := inward(c.Body)
	merged, ok := document.MergeShared(inward(state.Body), n.Body, theirs)
	if !ok {
		merged = theirs
	}
	if merged != n.Body {
		// What another wrote comes into the page, so it is marked first
		// (ADR-0450 decision 9).
		if err := s.marks.MarkItems(ctx, []string{n.ID}, message.MarkOutside); err != nil {
			return n, state, err
		}
		p, err := s.pages.ChangePage(ctx, participant.OwnerID, n.ID, document.CoworkPageEdit{Body: &merged, Version: n.Version})
		if err != nil {
			return n, state, err
		}
		n.Body, n.Version = merged, p.Version
		s.emit(CoworkChanged, CoworkNamed{Node: n.ID})
	}
	state.Version, state.Name, state.Body = c.Version, c.Name, c.Body
	return n, state, nil
}

// CoworkShareSync runs the syncs of the shared personal pages, apart
// from the service the page calls.
type CoworkShareSync struct{ shares *CoworkShareService }

// NewCoworkShareSync returns the runner of shares' syncs.
func NewCoworkShareSync(shares *CoworkShareService) *CoworkShareSync {
	return &CoworkShareSync{shares: shares}
}

// Touch asks for a sync soon, as after the owner changed a page.
func (r *CoworkShareSync) Touch() { r.shares.touch() }

// Run syncs the shared personal pages every syncEvery and whenever
// Touch asks, until ctx ends; a failed sync, as while signed out or
// offline, is tried again at the next.
func (r *CoworkShareSync) Run(ctx context.Context, failed func(error)) {
	tick := time.NewTicker(syncEvery)
	defer tick.Stop()
	for {
		if err := r.shares.SyncCoworkShares(ctx); err != nil && ctx.Err() == nil {
			failed(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-r.shares.wake:
		}
	}
}
