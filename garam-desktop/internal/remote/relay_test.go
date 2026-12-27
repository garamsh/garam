package remote_test

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

const account = "grn:acc-1"

// garam is a relay that answers by the rules of lib/remote, for every
// device of one account.
type garam struct {
	mu        sync.Mutex
	list      *format.List
	documents map[format.Hash]format.Signed
	leavings  map[format.Hash]format.Signed
	claimed   map[string]format.Hash
	// ended are the sessions of devices that were removed.
	ended    map[string]bool
	streams  map[format.Hash]chan remote.Event
	approval *remote.Carried
	// calls is the number of the calls of each kind.
	calls map[string]int
	// answer stands in for what a call answers, by its name.
	answer map[string]func() error
	// after is like answer, once the call was done.
	after map[string]func() error
	// served stands in for the entries that are given out.
	served func(after int64) []format.Signed
	// place stands in for where the list is said to stand.
	place *remote.Place
}

func newGaram() *garam {
	return &garam{
		documents: map[format.Hash]format.Signed{}, leavings: map[format.Hash]format.Signed{},
		claimed: map[string]format.Hash{}, ended: map[string]bool{}, streams: map[format.Hash]chan remote.Event{},
		calls: map[string]int{}, answer: map[string]func() error{}, after: map[string]func() error{},
	}
}

// did counts a call and answers what stands in for it. mu is held.
func (g *garam) did(name string) error {
	g.calls[name]++
	if answer := g.answer[name]; answer != nil {
		return answer()
	}
	return nil
}

func (g *garam) done(name string) error {
	if answer := g.after[name]; answer != nil {
		return answer()
	}
	return nil
}

func (g *garam) count() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	all := 0
	for _, n := range g.calls {
		all += n
	}
	return all
}

func (g *garam) counted(name string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls[name]
}

// connected is how many devices hold their stream.
func (g *garam) connected() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.streams)
}

// set changes what g answers.
func (g *garam) set(change func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	change()
}

func (g *garam) at() *remote.Place {
	if g.place != nil || g.list == nil {
		return g.place
	}
	hash, sequence := g.list.Newest()
	return &remote.Place{ID: g.list.ID(), Hash: hash, Sequence: sequence}
}

// tell sends an event to every stream. mu is held.
func (g *garam) tell(e remote.Event) {
	for _, stream := range g.streams {
		stream <- e
	}
}

// drop ends the stream of every device.
func (g *garam) drop() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for id, stream := range g.streams {
		close(stream)
		delete(g.streams, id)
	}
}

// taken adds an entry, however it came.
func (g *garam) taken(entry format.Signed) error {
	if err := g.list.Append(entry); err != nil {
		if errors.Is(err, format.ErrPrevious) {
			return remote.ErrListMoved
		}
		return err
	}
	for id := range g.documents {
		if _, ok := g.list.Device(id); !ok {
			delete(g.documents, id)
			for session, device := range g.claimed {
				if device == id {
					g.ended[session] = true
				}
			}
			if stream := g.streams[id]; stream != nil {
				close(stream)
				delete(g.streams, id)
			}
		}
	}
	for _, id := range g.list.Devices() {
		if _, ok := g.documents[id]; !ok {
			one, _ := g.list.Device(id)
			g.documents[id] = one.KeyDocument
		}
	}
	g.tell(remote.Event{Moved: g.at()})
	return nil
}

// sessionOf is garam as the session of one device calls it.
type sessionOf struct {
	*garam
	session string
	account string
}

func (g *garam) as(session string) sessionOf { return sessionOf{g, session, account} }

// did is garam's, which answers no session of a removed device.
func (r sessionOf) did(name string) error {
	if err := r.garam.did(name); err != nil {
		return err
	}
	if r.ended[r.session] {
		return errorx.New(errorx.KindUnauthenticated, "the session ended")
	}
	return nil
}

// signIn is the person of the device signing in again.
func (r sessionOf) signIn() {
	r.set(func() {
		delete(r.ended, r.session)
		delete(r.claimed, r.session)
	})
}

func (r sessionOf) Standing(ctx context.Context) (remote.Standing, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("standing"); err != nil {
		return remote.Standing{}, err
	}
	if err := ctx.Err(); err != nil {
		return remote.Standing{}, err
	}
	return remote.Standing{Account: r.account, Session: r.session, List: r.at()}, nil
}

func (r sessionOf) Begin(ctx context.Context, entry format.Signed, replaces *format.Hash) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("begin"); err != nil {
		return err
	}
	if r.list != nil {
		if last, _ := r.list.Newest(); replaces == nil || *replaces != last {
			return remote.ErrListMoved
		}
	}
	list, err := format.ReadList(r.account, []format.Signed{entry}, nil)
	if err != nil {
		return err
	}
	r.list = list
	clear(r.documents)
	self, _ := list.Device(list.Devices()[0])
	r.documents[self.ID()] = self.KeyDocument
	return r.done("begin")
}

func (r sessionOf) Entries(_ context.Context, list format.Hash, after int64) ([]format.Signed, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("entries"); err != nil {
		return nil, err
	}
	if r.served != nil {
		return r.served(after), nil
	}
	if list != r.list.ID() {
		return nil, remote.ErrOtherList
	}
	return r.list.Entries()[after:], nil
}

func (r sessionOf) Append(_ context.Context, _ format.Hash, entry format.Signed) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("append"); err != nil {
		return err
	}
	if err := r.taken(entry); err != nil {
		return err
	}
	return r.done("append")
}

func (r sessionOf) Known(context.Context) ([]remote.Known, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("known"); err != nil {
		return nil, err
	}
	var all []remote.Known
	for _, id := range r.list.Devices() {
		one := remote.Known{Device: id, Document: r.documents[id]}
		if leaving, ok := r.leavings[id]; ok {
			one.Leaving = &leaving
		}
		all = append(all, one)
	}
	return all, nil
}

func (r sessionOf) Publish(_ context.Context, id format.Hash, document format.Signed) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("publish"); err != nil {
		return err
	}
	if r.claimed[r.session] != id {
		return errorx.New(errorx.KindPermissionDenied, "other device")
	}
	held := r.documents[id]
	if slices.Equal(held.Document, document.Document) {
		return nil
	}
	of, _ := r.list.Device(id)
	if _, err := format.NextKeyDocument(held, document, r.account, of); err != nil {
		if errors.Is(err, format.ErrSequenceLow) || errors.Is(err, format.ErrSequenceSame) {
			return remote.ErrSequence
		}
		return err
	}
	r.documents[id] = document
	r.tell(remote.Event{Keys: true})
	return r.done("publish")
}

func (r sessionOf) Claim(_ context.Context, id format.Hash, claim format.Signed) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("claim"); err != nil {
		return err
	}
	of, err := r.list.ReadClaim(claim, r.session)
	if err != nil || of != id {
		return errors.Join(err, errorx.New(errorx.KindInvalidArgument, "claim"))
	}
	r.claimed[r.session] = id
	return nil
}

func (r sessionOf) Follow(ctx context.Context, id format.Hash, on func(remote.Event) error) error {
	stream := make(chan remote.Event, 64)
	r.mu.Lock()
	err := r.did("follow")
	if err == nil && r.claimed[r.session] != id {
		err = errorx.New(errorx.KindPermissionDenied, "other device")
	}
	if err == nil {
		r.streams[id] = stream
		stream <- remote.Event{Moved: r.at()}
		stream <- remote.Event{Ready: true}
	}
	r.mu.Unlock()
	if err != nil {
		return err
	}
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.streams[id] == stream {
			delete(r.streams, id)
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case e, open := <-stream:
			if !open {
				return nil
			}
			if err := on(e); err != nil {
				return err
			}
		}
	}
}

func (r sessionOf) BeginApproval(_ context.Context, id format.RandomID, way format.Way) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("begin approval"); err != nil {
		return err
	}
	r.approval = &remote.Carried{ID: id, Way: way}
	return nil
}

func (r sessionOf) OpenApproval(context.Context) (remote.Carried, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("open approval"); err != nil {
		return remote.Carried{}, err
	}
	if r.approval == nil {
		return remote.Carried{}, remote.ErrNoApproval
	}
	return *r.approval, nil
}

func (r sessionOf) GiveOffer(_ context.Context, id format.RandomID, part remote.Part, offer format.Signed) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("give " + string(part)); err != nil {
		return err
	}
	if r.approval == nil || r.approval.ID != id {
		return errorx.New(errorx.KindFailedPrecondition, "over")
	}
	if part == remote.PartNewOffer {
		r.approval.NewOffer = &offer
	} else {
		r.approval.ListedOffer = &offer
	}
	return nil
}

func (r sessionOf) GiveHash(_ context.Context, id format.RandomID, part remote.Part, hash format.Hash) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("give " + string(part)); err != nil {
		return err
	}
	if r.approval == nil || r.approval.ID != id {
		return errorx.New(errorx.KindFailedPrecondition, "over")
	}
	if part == remote.PartCommitment {
		r.approval.Commitment = &hash
	} else {
		r.approval.Proof = &hash
	}
	return nil
}

func (r sessionOf) EndApproval(_ context.Context, id format.RandomID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("end approval"); err != nil {
		return err
	}
	if r.approval != nil && r.approval.ID == id {
		r.approval = nil
	}
	return nil
}
