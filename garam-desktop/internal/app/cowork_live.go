package app

import (
	"context"
	"sync"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// CoworkLiveUpdate names an update another editor or a bot made to the
// page or canvas a follow reads, as CoworkLiveNamed.
const CoworkLiveUpdate = "cowork-live-update"

// CoworkLiveEnded names a follow whose stream ended, as CoworkLiveEnd:
// the page takes the node's state again and follows anew.
const CoworkLiveEnded = "cowork-live-ended"

// CoworkLiveCursor tells where another person is in the page a follow
// reads, as CoworkLiveAt.
const CoworkLiveCursor = "cowork-live-cursor"

// CoworkLiveAt is a CoworkLiveCursor event.
type CoworkLiveAt struct {
	Follow string              `json:"follow"`
	Cursor document.LiveCursor `json:"cursor"`
}

// CoworkLiveNamed is a CoworkLiveUpdate event.
type CoworkLiveNamed struct {
	Follow   string `json:"follow"`
	Update   []byte `json:"update"`
	Revision int64  `json:"revision"`
}

// CoworkLiveEnd is a CoworkLiveEnded event.
type CoworkLiveEnd struct {
	Follow string `json:"follow"`
}

// OrgCoworkLive is an organization's pages and canvases edited live as
// the platform keeps them (ADR-0338): the editor's Yjs state is joined,
// its updates sent, and other editors' read from a stream.
type OrgCoworkLive interface {
	JoinOrgCoworkLive(ctx context.Context, org, id string) (document.LiveSync, error)
	PushOrgCoworkLive(ctx context.Context, org, id string, update []byte) (int64, error)
	CatchUpOrgCoworkLive(ctx context.Context, org, id string, stateVector []byte) (document.LiveSync, error)
	FollowOrgCoworkLive(ctx context.Context, org, id string, connected func(), on func(document.LiveSync), cursor func(document.LiveCursor)) error
	CursorOrgCoworkLive(ctx context.Context, org, id, connection string, at []byte) error
	Who(ctx context.Context) (account.Person, error)
}

var _ OrgCoworkLive = (*account.Client)(nil)

// OrgCoworkLiveService is the page's way to an organization's live
// editing. The Yjs state is the page's; this service holds the account's
// calls and the streams the page follows.
type OrgCoworkLiveService struct {
	live OrgCoworkLive
	emit func(event string, data any)

	mu      sync.Mutex
	follows map[string]*liveFollow
}

// liveFollow is one open stream. A name can be followed again while the
// stream it named before is still winding down, so the stream's own end
// finds its entry by this value and not by the name.
type liveFollow struct{ cancel context.CancelFunc }

// NewOrgCoworkLiveService returns the service over the organizations'
// live editing, which sends the page what a stream reads through emit.
func NewOrgCoworkLiveService(live OrgCoworkLive, emit func(event string, data any)) *OrgCoworkLiveService {
	return &OrgCoworkLiveService{live: live, emit: emit, follows: map[string]*liveFollow{}}
}

// Join answers the node's whole Yjs state and the revision it is at.
func (s *OrgCoworkLiveService) Join(ctx context.Context, org, id string) (document.LiveSync, error) {
	return s.live.JoinOrgCoworkLive(ctx, org, id)
}

// Push sends one update the editor made and answers the revision it
// was kept at. An update the platform cannot take is refused with the
// code cowork.live_update: the editor joins again.
func (s *OrgCoworkLiveService) Push(ctx context.Context, org, id string, update []byte) (int64, error) {
	return s.live.PushOrgCoworkLive(ctx, org, id, update)
}

// CatchUp answers what the node holds that the state vector does not.
func (s *OrgCoworkLiveService) CatchUp(ctx context.Context, org, id string, stateVector []byte) (document.LiveSync, error) {
	return s.live.CatchUpOrgCoworkLive(ctx, org, id, stateVector)
}

// Cursor tells the node's other readers where this screen is in it, or,
// with no position, that it is gone.
func (s *OrgCoworkLiveService) Cursor(ctx context.Context, org, id, connection string, at []byte) error {
	return s.live.CursorOrgCoworkLive(ctx, org, id, connection, at)
}

// Follow opens the node's stream as the follow the page names, and
// answers once it is open. Each update the stream reads reaches the page
// as a CoworkLiveUpdate, each place of another person as a
// CoworkLiveCursor; the stream's end, whatever ended it but an
// Unfollow, as a CoworkLiveEnded. The stream replays nothing, so the page
// joins or catches up after it is open and reads the revisions.
func (s *OrgCoworkLiveService) Follow(ctx context.Context, org, id, follow string) error {
	run, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.mu.Lock()
	if _, taken := s.follows[follow]; taken {
		s.mu.Unlock()
		cancel()
		return errorx.New(errorx.KindInvalidArgument, "the follow is already open")
	}
	mine := &liveFollow{cancel: cancel}
	s.follows[follow] = mine
	s.mu.Unlock()
	opened := make(chan error, 1)
	go func() {
		up := false
		// Who is signed in, read at the first place told: the person's
		// own screens are not drawn to them.
		me := ""
		err := s.live.FollowOrgCoworkLive(run, org, id, func() { up = true; opened <- nil }, func(u document.LiveSync) {
			s.emit(CoworkLiveUpdate, CoworkLiveNamed{Follow: follow, Update: u.Update, Revision: u.Revision})
		}, func(c document.LiveCursor) {
			if me == "" {
				who, err := s.live.Who(run)
				if err != nil {
					// Asked again at the next one, which comes in seconds.
					return
				}
				me = who.ID
			}
			if c.Person != me {
				s.emit(CoworkLiveCursor, CoworkLiveAt{Follow: follow, Cursor: c})
			}
		})
		select {
		case opened <- err:
		default:
		}
		s.mu.Lock()
		held := s.follows[follow] == mine
		if held {
			delete(s.follows, follow)
		}
		s.mu.Unlock()
		cancel()
		if held && up {
			s.emit(CoworkLiveEnded, CoworkLiveEnd{Follow: follow})
		}
	}()
	select {
	case err := <-opened:
		if err != nil {
			s.Unfollow(follow)
		}
		return err
	case <-ctx.Done():
		s.Unfollow(follow)
		return ctx.Err()
	}
}

// Unfollow closes a follow's stream. A follow already ended is let go.
func (s *OrgCoworkLiveService) Unfollow(follow string) {
	s.mu.Lock()
	open, ok := s.follows[follow]
	delete(s.follows, follow)
	s.mu.Unlock()
	if ok {
		open.cancel()
	}
}
