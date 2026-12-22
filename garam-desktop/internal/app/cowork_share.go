package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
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
	SetOrgCoworkShares(ctx context.Context, org, id string, shares []document.ShareDraft) (document.PageSharing, error)
	PublishOrgCoworkNode(ctx context.Context, org, id string) (document.PageSharing, error)
	UnpublishOrgCoworkNode(ctx context.Context, org, id string) (document.PageSharing, error)
	CommentOrgCoworkNode(ctx context.Context, org, id, body string) (document.PageSharing, error)
	ExportOrgCoworkNode(ctx context.Context, org, id string, format document.ExportFormat) (document.ExportFile, error)
}

// Sharing answers who a page of the organization is shared with, its
// public link and what is said about it.
func (s *OrgCoworkService) Sharing(ctx context.Context, org, id string) (document.PageSharing, error) {
	return s.cowork.OrgCoworkSharing(ctx, org, id)
}

// SetShares sets who a page of the organization is shared with.
func (s *OrgCoworkService) SetShares(ctx context.Context, org, id string, shares []document.ShareDraft) (document.PageSharing, error) {
	return s.cowork.SetOrgCoworkShares(ctx, org, id, shares)
}

// Publish publishes a page of the organization at a public link.
func (s *OrgCoworkService) Publish(ctx context.Context, org, id string) (document.PageSharing, error) {
	return s.cowork.PublishOrgCoworkNode(ctx, org, id)
}

// Unpublish takes a page of the organization off its public link.
func (s *OrgCoworkService) Unpublish(ctx context.Context, org, id string) (document.PageSharing, error) {
	return s.cowork.UnpublishOrgCoworkNode(ctx, org, id)
}

// Comment comments on a page of the organization.
func (s *OrgCoworkService) Comment(ctx context.Context, org, id, body string) (document.PageSharing, error) {
	return s.cowork.CommentOrgCoworkNode(ctx, org, id, body)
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
	CommentSharedCopy(ctx context.Context, source, body string) error
	CoworkRecipients(ctx context.Context) ([]document.Recipient, error)
	Me(ctx context.Context) (account.Person, error)
	CommentCalls
}

var (
	_ SharedCopies     = (*account.Client)(nil)
	_ OrgCoworkSharing = (*account.Client)(nil)
)

// ShareStates keeps, on this PC, what it last sent or took in of each
// shared personal page.
type ShareStates interface {
	Shared(ctx context.Context) (map[string]document.ShareState, error)
	Keep(ctx context.Context, id string, s document.ShareState) error
	Forget(ctx context.Context, id string) error
}

// syncEvery is how often this PC brings the shared personal pages in
// step when nothing asks it to sooner.
const syncEvery = 30 * time.Second

// CoworkShareService shares the personal space's pages through their
// copies on the platform and exports them, and keeps the copies in
// step while the app runs.
type CoworkShareService struct {
	nodes  document.NodeStore
	copies SharedCopies
	states ShareStates
	own    OwnComments
	emit   func(event string, data any)
	wake   chan struct{}
	// mu keeps a sync and a change of who a page is shared with apart.
	mu sync.Mutex
}

// NewCoworkShareService returns the service over the personal Cowork,
// the platform's copies, this PC's record of them and the comments it
// keeps, which sends the page each change a sync makes through emit.
func NewCoworkShareService(nodes document.NodeStore, copies SharedCopies, states ShareStates, own OwnComments, emit func(event string, data any)) *CoworkShareService {
	return &CoworkShareService{nodes: nodes, copies: copies, states: states, own: own, emit: emit, wake: make(chan struct{}, 1)}
}

// page reads a personal page that is shared and exported.
func (s *CoworkShareService) page(ctx context.Context, id string) (document.Node, error) {
	n, err := s.nodes.Node(ctx, id)
	if err != nil {
		return document.Node{}, err
	}
	return n, document.Shareable(n)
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
	out := document.PageSharing{Shares: []document.Share{}, Comments: []document.Comment{}, Recipients: recipients}
	states, err := s.states.Shared(ctx)
	if err != nil {
		return document.PageSharing{}, err
	}
	if _, shared := states[id]; !shared {
		return out, nil
	}
	c, err := s.copies.SharedCopy(ctx, id)
	if errorx.KindOf(err) == errorx.KindNotFound {
		return out, s.gone(ctx, id)
	}
	if err != nil {
		return document.PageSharing{}, err
	}
	list, err := s.copies.SharedCopies(ctx)
	if err != nil {
		return document.PageSharing{}, err
	}
	synced := c.SyncedAt
	out.Shared, out.SyncedAt, out.Shares, out.Comments = true, &synced, c.Shares, c.Comments
	out.Bytes, out.Limit = list.Bytes, list.Limit
	return out, nil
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
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(shares) == 0 {
		return false, s.unshare(ctx, n.ID)
	}
	states, err := s.states.Shared(ctx)
	if err != nil {
		return false, err
	}
	earlier := false
	if _, shared := states[n.ID]; !shared {
		if earlier, err = s.commented(ctx, n.ID); err != nil {
			return false, err
		}
		if err := s.makeCopy(ctx, n); err != nil {
			return false, err
		}
	}
	_, err = s.copies.SetSharedCopyShares(ctx, n.ID, shares)
	return earlier, err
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
	c, err := s.copies.PutSharedCopy(ctx, n.ID, n.Name, n.Body, 0)
	if errors.Is(err, document.ErrCopyVersion) || errorx.KindOf(err) == errorx.KindAborted {
		var kept document.SharedCopy
		if kept, err = s.copies.SharedCopy(ctx, n.ID); err != nil {
			return err
		}
		if kept.Name == n.Name && kept.Body == n.Body {
			c = kept
		} else if c, err = s.copies.PutSharedCopy(ctx, n.ID, n.Name, n.Body, kept.Version); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	return s.states.Keep(ctx, n.ID, document.ShareState{Version: c.Version, Name: c.Name, Body: c.Body})
}

// CommentCoworkPage comments on a shared personal page as its owner.
func (s *CoworkShareService) CommentCoworkPage(ctx context.Context, id, body string) (document.PageSharing, error) {
	if err := s.copies.CommentSharedCopy(ctx, id, body); err != nil {
		return document.PageSharing{}, err
	}
	return s.CoworkSharing(ctx, id)
}

// ExportCoworkPage answers a personal page as a file to save.
func (s *CoworkShareService) ExportCoworkPage(ctx context.Context, id string, format document.ExportFormat) (document.ExportFile, error) {
	n, err := s.page(ctx, id)
	if err != nil {
		return document.ExportFile{}, err
	}
	return document.Export(n.Name, n.Body, format)
}

// touch asks for a sync soon.
func (s *CoworkShareService) touch() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// SyncCoworkShares brings every shared personal page and its copy in
// step: what a recipient wrote comes down into the page, merged into
// what the owner wrote since, and what the page holds goes up. A page
// deleted for good stops being shared; one in the trash waits.
func (s *CoworkShareService) SyncCoworkShares(ctx context.Context) error {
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
	s.mu.Lock()
	defer s.mu.Unlock()
	states, err := s.states.Shared(ctx)
	if err != nil {
		return err
	}
	state, shared := states[id]
	if !shared {
		return nil
	}
	return s.sync(ctx, id, state)
}

// sync brings one shared page and its copy in step. s.mu is held.
func (s *CoworkShareService) sync(ctx context.Context, id string, state document.ShareState) error {
	n, err := s.nodes.Node(ctx, id)
	if errors.Is(err, document.ErrUnknownNode) {
		// A page without a title is no node either, and neither is one
		// whose file did not open: their copies stay.
		deleted, err := s.own.PageDeleted(ctx, id)
		if err != nil || !deleted {
			return err
		}
		if err := s.copies.DeleteSharedCopy(ctx, id, nil); err != nil {
			return err
		}
		return s.states.Forget(ctx, id)
	}
	if err != nil {
		return err
	}
	if document.InTrash(n.Path) {
		return nil
	}
	c, err := s.copies.SharedCopy(ctx, id)
	if errorx.KindOf(err) == errorx.KindNotFound {
		return s.gone(ctx, id)
	}
	if err != nil {
		return err
	}
	if c.CommentsState != nil {
		news, err := s.own.CopyState(ctx, id, *c.CommentsState)
		if err != nil {
			return err
		}
		if news {
			s.emit(CoworkChanged, CoworkNamed{Node: id})
		}
	}
	if c.Version != state.Version {
		// A recipient wrote. Where both changed the same place, the
		// recipient's text is the page's and the owner's stays the
		// version before it in the page's history.
		merged, ok := document.MergeShared(state.Body, n.Body, c.Body)
		if !ok {
			merged = c.Body
		}
		if merged != n.Body {
			if n, err = s.nodes.ChangeNode(ctx, participant.OwnerID, id, document.NodeChange{Body: &merged, Version: n.Version}); err != nil {
				return err
			}
			s.emit(CoworkChanged, CoworkNamed{Node: id})
		}
		state = document.ShareState{Version: c.Version, Name: c.Name, Body: c.Body}
	}
	if n.Name != state.Name || n.Body != state.Body {
		put, err := s.copies.PutSharedCopy(ctx, id, n.Name, n.Body, state.Version)
		if errors.Is(err, document.ErrCopyVersion) {
			// A recipient wrote since the read: the next sync takes it in.
			s.touch()
			return s.states.Keep(ctx, id, state)
		}
		if err != nil {
			return err
		}
		state = document.ShareState{Version: put.Version, Name: put.Name, Body: put.Body}
	}
	return s.states.Keep(ctx, id, state)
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
