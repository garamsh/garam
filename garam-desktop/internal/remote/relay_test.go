package remote_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing/synctest"
	"time"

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
	claimed   map[string]format.Hash
	// revoked are the sessions of devices that were removed.
	revoked map[string]bool
	// recent are the sessions of a person who signed in just now.
	recent map[string]bool
	// other stands in for the account of whoever is signed in.
	other string
	// signIns is how often the person of each session signed in again,
	// which is a session of its own.
	signIns  map[string]int
	streams  map[format.Hash]chan remote.Event
	approval *remote.Carried
	adds     format.Kind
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
	// waiting is what each device is still to take, and sent every
	// envelope garam was given, in order.
	waiting map[format.Hash][]format.Envelope
	ended   map[format.Hash][]format.Envelope
	sent    []format.Envelope
	// woken is the recipient of each envelope that asked for a push.
	woken []format.Hash
	// full is a device whose box takes nothing.
	full format.Hash
	// asks are the streams for requests, by session, answered what a PC
	// answered to each and asker whom the last approval was begun for.
	asks     map[string]chan remote.Asked
	answered map[string]remote.Answer
	asker    string
	// skew is how far garam's clock is from the devices'.
	skew time.Duration
}

func newGaram() *garam {
	return &garam{
		documents: map[format.Hash]format.Signed{},
		claimed:   map[string]format.Hash{}, signIns: map[string]int{}, revoked: map[string]bool{}, recent: map[string]bool{}, streams: map[format.Hash]chan remote.Event{},
		calls: map[string]int{}, answer: map[string]func() error{}, after: map[string]func() error{},
		waiting: map[format.Hash][]format.Envelope{}, ended: map[format.Hash][]format.Envelope{},
		asks: map[string]chan remote.Asked{}, answered: map[string]remote.Answer{},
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

// count is every call but the stream for requests, which a PC with remote
// use off holds (ADR-0514).
func (g *garam) count() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	all := 0
	for name, n := range g.calls {
		if name != "follow asks" {
			all += n
		}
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
					g.revoked[session] = true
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
	if r.revoked[r.session] {
		return errorx.New(errorx.KindUnauthenticated, "the session ended")
	}
	return nil
}

// signIn is the person of the device signing in again.
func (r sessionOf) signIn() {
	r.set(func() {
		delete(r.revoked, r.session)
		delete(r.claimed, r.session)
		r.signIns[r.session]++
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
	return remote.Standing{Account: cmp.Or(r.other, r.account), Session: r.named(), List: r.at()}, nil
}

// named is the name of the session. mu is held.
func (r sessionOf) named() string { return fmt.Sprint(r.session, r.signIns[r.session]) }

func (r sessionOf) SignInAgain(_ context.Context, account string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("sign in"); err != nil {
		return err
	}
	if account != cmp.Or(r.other, r.account) {
		return remote.ErrOtherAccount
	}
	r.signIns[r.session]++
	delete(r.claimed, r.session)
	r.recent[r.session] = true
	return nil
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
		if !r.recent[r.session] {
			return remote.ErrSignInAgain
		}
	}
	list, err := format.ReadList(r.account, []format.Signed{entry})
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
		one := remote.Known{Device: id, Document: r.documents[id], Connected: r.streams[id] != nil}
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
	of, err := r.list.ReadClaim(claim, r.named())
	if err != nil || of != id {
		return errors.Join(err, errorx.New(errorx.KindInvalidArgument, "claim"))
	}
	if was, claimed := r.claimed[r.session]; claimed && was != id {
		return remote.ErrClaimed
	}
	r.claimed[r.session] = id
	return nil
}

func (r sessionOf) Follow(ctx context.Context, id format.Hash, on func(remote.Event) error) error {
	stream := make(chan remote.Event, 1024)
	r.mu.Lock()
	err := r.did("follow")
	if err == nil && r.claimed[r.session] != id {
		err = errorx.New(errorx.KindPermissionDenied, "other device")
	}
	if err == nil {
		r.streams[id] = stream
		stream <- remote.Event{Moved: r.at()}
		var later []format.Envelope
		for _, e := range r.waiting[id] {
			stream <- remote.Event{Envelope: &e}
			if head, _ := format.ReadHead(e); head.Class != format.ClassLive {
				later = append(later, e)
			}
		}
		r.waiting[id] = later
		for _, e := range r.ended[id] {
			stream <- remote.Event{Ended: &e}
		}
		stream <- remote.Event{Ready: r.ready(id)}
		// Each connected device is told that this one came; this one reads
		// who is on already, as garam says only what changes.
		for other, to := range r.streams {
			if other != id {
				to <- remote.Event{Present: &remote.Presence{Device: id, On: true}}
			}
		}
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
			for _, to := range r.streams {
				to <- remote.Event{Present: &remote.Presence{Device: id}}
			}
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

func (r sessionOf) FollowAsks(ctx context.Context, on func(remote.Asked) error) error {
	stream := make(chan remote.Asked, 16)
	r.mu.Lock()
	err := r.did("follow asks")
	if err == nil {
		r.asks[r.session] = stream
	}
	r.mu.Unlock()
	if err != nil {
		return err
	}
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.asks[r.session] == stream {
			delete(r.asks, r.session)
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case a := <-stream:
			if err := on(a); err != nil {
				return err
			}
		}
	}
}

func (r sessionOf) Answer(_ context.Context, ask string, answer remote.Answer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("answer"); err != nil {
		return err
	}
	r.answered[ask] = answer
	return nil
}

// ask sends a phone's request to the PC of a session, on whichever stream
// it holds, and gives its answer, "" where it holds none.
func (g *garam) ask(session string, a remote.Asked) remote.Answer {
	g.mu.Lock()
	if stream := g.asks[session]; stream != nil {
		stream <- a
	} else if stream := g.streams[g.claimed[session]]; stream != nil {
		stream <- remote.Event{Asked: &a}
	}
	g.mu.Unlock()
	synctest.Wait()
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.answered[a.ID]
}

func (r sessionOf) BeginApproval(_ context.Context, id format.RandomID, adds format.Kind, way format.Way, asker string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("begin approval"); err != nil {
		return err
	}
	r.approval, r.adds, r.asker = &remote.Carried{ID: id, Adds: adds, Way: way}, adds, asker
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

func (r sessionOf) Send(_ context.Context, e format.Envelope, wake bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("send"); err != nil {
		return err
	}
	head, err := format.ReadHead(e)
	if err != nil {
		return err
	}
	from, ok := r.list.Device(head.From)
	if !ok || r.claimed[r.session] != head.From {
		return errorx.New(errorx.KindPermissionDenied, "other device")
	}
	if _, ok := r.list.Device(head.To); !ok {
		return errorx.New(errorx.KindInvalidArgument, "recipient")
	}
	if head.To == r.full {
		return remote.ErrBoxFull
	}
	if err := e.CheckSignature(from); err != nil {
		return err
	}
	if wake {
		r.woken = append(r.woken, head.To)
	}
	r.carry(head, e)
	return r.done("send")
}

// carry holds an envelope for its recipient and gives it to its stream.
// mu is held.
func (g *garam) carry(head format.Head, e format.Envelope) {
	g.sent = append(g.sent, e)
	stream := g.streams[head.To]
	if stream != nil {
		stream <- remote.Event{Envelope: &e}
	}
	if head.Class == format.ClassLive && stream != nil {
		return
	}
	g.waiting[head.To] = append(slices.DeleteFunc(g.waiting[head.To], func(o format.Envelope) bool {
		other, _ := format.ReadHead(o)
		return other.From == head.From && other.Class == head.Class && (other.Number == head.Number || head.Class == format.ClassLatest)
	}), e)
}

func (r sessionOf) Taken(_ context.Context, id format.Hash, taken []remote.Name) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.did("taken"); err != nil {
		return err
	}
	for _, name := range taken {
		r.waiting[id] = slices.DeleteFunc(r.waiting[id], func(o format.Envelope) bool {
			head, _ := format.ReadHead(o)
			return head.From == name.From && head.Class == name.Class && head.Number == name.Number && *head.CiphertextHash == name.CiphertextHash
		})
	}
	return nil
}

// ready is what a stream says once all that waited was given. mu is
// held.
func (g *garam) ready(id format.Hash) *remote.Ready {
	ready := &remote.Ready{Now: time.Now().Add(g.skew), Kept: map[format.Hash]int64{}}
	for _, e := range slices.Concat(g.sent, g.ended[id]) {
		if head, _ := format.ReadHead(e); head.To == id && head.Class == format.ClassKept {
			ready.Kept[head.From] = max(ready.Kept[head.From], head.Number)
		}
	}
	return ready
}

func (g *garam) woke() []format.Hash {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.woken)
}
