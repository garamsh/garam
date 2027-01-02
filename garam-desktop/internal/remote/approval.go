package remote

import (
	"context"
	"crypto"
	"errors"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

const (
	// askEvery is how often either side asks garam for the other's part.
	askEvery = time.Second
	// joinGrace is how much longer than the approval a new device waits
	// for the entry that adds it, which the other may sign at the last.
	joinGrace = 30 * time.Second
	// endLimit bounds telling garam that an approval is over.
	endLimit = 10 * time.Second
)

// Side is which of the two devices this PC is.
type Side string

// The sides of an approval.
const (
	SideListed Side = "listed"
	SideNew    Side = "new"
)

// Step is what an approval waits for.
type Step string

// The steps of an approval.
const (
	// StepOther waits for the other device.
	StepOther Step = "other"
	// StepNumber waits for the person to type the other's number.
	StepNumber Step = "number"
	// StepConfirm waits for the person to confirm the other device.
	StepConfirm Step = "confirm"
	// StepList waits for the list to have the new device.
	StepList  Step = "list"
	StepDone  Step = "done"
	StepEnded Step = "ended"
)

// Approval is how an approval stands, for the screen (Section 6).
type Approval struct {
	// ID tells this approval from every other.
	ID   format.RandomID
	Side Side
	Way  format.Way
	Step Step
	// Code is the text of the QR code to show.
	Code string
	// Show is the number to show, never the one that is waited for.
	Show string
	// Other is the other device, once it was checked.
	Other *format.Device
	// Err is why it ended, where it is not done.
	Err error
	// Ends is when it is over.
	Ends time.Time
}

// approving is the approval under way. steps is held by whoever takes a
// step of it, and view is guarded by the service's mu.
type approving struct {
	id     format.RandomID
	cancel context.CancelFunc

	steps sync.Mutex
	// give are parts garam has yet to be given, the first one first. A
	// part given again with the same bytes is no change there.
	give []func(ctx context.Context) error
	// came takes the parts of the other device, nil where none is waited
	// for.
	came func(c format.Signed, hash format.Hash) error
	// wants says which part came waits for, by what garam carries.
	wants func(c Carried) (*format.Signed, *format.Hash)
	typed func(number string, tries *format.Tries) error
	// newcomer is the new device, on the listed one.
	newcomer format.Newcomer
	// sponsor and made are of the new device: who approves it, and what
	// it is.
	sponsor format.Sponsor
	made    made
	account string

	view Approval
	// seen is the latest time the clock showed at a step.
	seen time.Time
}

// Approve implements Service.
func (s *service) Approve(ctx context.Context, adds format.Kind, way format.Way) (Approval, error) {
	return s.approve(ctx, adds, way, "")
}

// approve is Approve, for the session asker alone where it is not empty.
func (s *service) approve(ctx context.Context, adds format.Kind, way format.Way, asker string) (Approval, error) {
	switch {
	case adds != format.KindPC && adds != format.KindPhone:
		return Approval{}, errorx.New(errorx.KindInvalidArgument, "a device is a PC or a phone")
	case way != format.WayNumbers && (way != format.WayQR || adds != format.KindPhone):
		return Approval{}, ErrWay
	}
	if err := s.ready(ctx); err != nil {
		return Approval{}, err
	}
	if err := s.known(ctx); err != nil {
		return Approval{}, err
	}
	s.drop()
	d, err := s.newest(ctx)
	if err != nil {
		return Approval{}, err
	}
	self, _ := d.self()
	self.KeyDocument = d.document(d.Device, self)
	identity, err := s.identity(ctx, d.Own)
	if err != nil {
		return Approval{}, err
	}
	as := format.AsListed{List: d.list, Device: self, Identity: identity, Adds: adds}
	a := &approving{account: d.Account, view: Approval{Side: SideListed, Way: way}}
	if way == format.WayQR {
		err = s.showAsListed(a, as)
	} else {
		err = s.numbersAsListed(ctx, a, as)
	}
	if err != nil {
		return Approval{}, err
	}
	if err := s.relay.BeginApproval(ctx, a.id, adds, way, asker); err != nil {
		return Approval{}, err
	}
	return s.start(ctx, a), nil
}

func (s *service) showAsListed(a *approving, as format.AsListed) error {
	own, showing, err := as.ShowCode(s.now())
	if err != nil {
		return err
	}
	a.id, a.view.Code = showing.ApprovalID(), showing.Code()
	s.giveOffer(a, PartListedOffer, own)
	a.waitFor(func(c Carried) (*format.Signed, *format.Hash) { return c.NewOffer, c.Proof }, func(offer format.Signed, proof format.Hash) error {
		newcomer, err := showing.Offer(offer, proof, s.now())
		if err != nil {
			return err
		}
		s.found(a, newcomer, "")
		return nil
	})
	return nil
}

func (s *service) numbersAsListed(ctx context.Context, a *approving, as format.AsListed) error {
	tries, err := s.repository.Tries(ctx)
	if err != nil {
		return err
	}
	begun, err := as.BeginNumbers(s.now(), &tries)
	if err != nil {
		return err
	}
	a.id = begun.ApprovalID()
	a.waitFor(func(c Carried) (*format.Signed, *format.Hash) { return &format.Signed{}, c.Commitment }, func(_ format.Signed, commitment format.Hash) error {
		own, committed, err := begun.Commitment(commitment, s.now())
		if err != nil {
			return err
		}
		s.giveOffer(a, PartListedOffer, own)
		a.waitFor(func(c Carried) (*format.Signed, *format.Hash) { return c.NewOffer, &format.Hash{} }, func(offer format.Signed, _ format.Hash) error {
			typing, err := committed.Offer(offer, s.now())
			if err != nil {
				return err
			}
			a.typed = func(number string, tries *format.Tries) error {
				second, newcomer, err := typing.Typed(number, s.now(), tries)
				if err == nil {
					s.found(a, newcomer, second)
				}
				return err
			}
			s.show(a, func(v *Approval) { v.Step, v.Code = StepNumber, "" })
			return nil
		})
		return nil
	})
	return nil
}

// found has the person of the listed device confirm the new one.
func (s *service) found(a *approving, newcomer format.Newcomer, show string) {
	other := newcomer.Device()
	a.newcomer = newcomer
	s.show(a, func(v *Approval) { v.Step, v.Code, v.Show, v.Other = StepConfirm, "", show, &other })
}

// Join implements Service.
func (s *service) Join(ctx context.Context, name string, role format.Role) (Approval, error) {
	if err := checkNamed(name, role); err != nil {
		return Approval{}, err
	}
	if err := s.ready(ctx); err != nil {
		return Approval{}, err
	}
	if err := s.known(ctx); err != nil {
		return Approval{}, err
	}
	act := Act{Kind: ActJoin}
	leaves, err := s.leaves(ctx)
	if err != nil {
		return Approval{}, err
	}
	if len(leaves) > 0 {
		act = Act{Kind: ActLeave, Leaves: leaves}
	}
	ctx, _, done := s.errand(ctx)
	defer done()
	if err := s.confirmer.Confirm(ctx, act); err != nil {
		return Approval{}, err
	}
	if _, err := s.freshly(ctx, func(_ Standing, same bool) bool { return same }); err != nil {
		return Approval{}, err
	}
	s.drop()
	a, err := s.join(ctx, name, role, act.Kind)
	if err != nil {
		return Approval{}, err
	}
	view := s.start(ctx, a)
	// Taken back while the other's part was being made.
	if err := ctx.Err(); err != nil {
		s.drop()
		return Approval{}, err
	}
	return view, nil
}

func (s *service) join(ctx context.Context, name string, role format.Role, confirmed ActKind) (*approving, error) {
	s.change.Lock()
	defer s.change.Unlock()
	at, err := s.relay.Standing(ctx)
	if err != nil {
		return nil, err
	}
	if begun, err := s.adopt(ctx, at); err != nil {
		return nil, err
	} else if begun {
		s.look()
		return nil, ErrBegun
	}
	d, err := s.load(ctx)
	if err != nil && !none(err) {
		return nil, err
	}
	if err == nil && at.List != nil && d.Account == at.Account && d.list.ID() == at.List.ID {
		return nil, ErrBegun
	}
	if err == nil && confirmed != ActLeave {
		// It came into a list while the person was asked.
		return nil, ErrListMoved
	}
	open, err := s.forPC(ctx)
	if err != nil {
		return nil, err
	}
	// Where the listed device shows a code this PC has no camera to scan
	// it.
	if open.Way != format.WayNumbers && (open.Way != format.WayQR || open.ListedOffer != nil) {
		return nil, ErrWay
	}
	tries, err := s.repository.Tries(ctx)
	if err != nil {
		return nil, err
	}
	m, err := s.make(ctx, at.Account, name, role)
	if err != nil {
		return nil, err
	}
	a := &approving{id: open.ID, account: at.Account, made: m, view: Approval{Side: SideNew, Way: open.Way}}
	as := format.AsNew{Account: at.Account, Device: m.device, Identity: m.identity}
	if open.Way == format.WayQR {
		err = s.showAsNew(a, as)
	} else {
		err = s.numbersAsNew(a, as, &tries)
	}
	if err == nil {
		err = s.repository.Identify(ctx, m.folder, m.device.ID(), nil)
	}
	if err != nil {
		s.abandon(ctx, m.folder)
		return nil, err
	}
	return a, nil
}

func (s *service) showAsNew(a *approving, as format.AsNew) error {
	own, showing, err := as.ShowCode(a.id, s.now())
	if err != nil {
		return err
	}
	a.view.Code = showing.Code()
	s.giveOffer(a, PartNewOffer, own)
	a.waitFor(func(c Carried) (*format.Signed, *format.Hash) { return c.ListedOffer, c.Proof }, func(offer format.Signed, proof format.Hash) error {
		sponsor, err := showing.Offer(offer, proof, s.now())
		if err == nil {
			s.sponsored(a, sponsor)
		}
		return err
	})
	return nil
}

func (s *service) numbersAsNew(a *approving, as format.AsNew, tries *format.Tries) error {
	commitment, committed, err := as.BeginNumbers(a.id, s.now(), tries)
	if err != nil {
		return err
	}
	a.give = append(a.give, func(ctx context.Context) error {
		return s.relay.GiveHash(ctx, a.id, PartCommitment, commitment)
	})
	a.waitFor(func(c Carried) (*format.Signed, *format.Hash) { return c.ListedOffer, &format.Hash{} }, func(offer format.Signed, _ format.Hash) error {
		own, first, typing, err := committed.Offer(offer, s.now())
		if err != nil {
			return err
		}
		s.giveOffer(a, PartNewOffer, own)
		a.typed = func(number string, tries *format.Tries) error {
			sponsor, err := typing.Typed(number, s.now(), tries)
			if err == nil {
				s.sponsored(a, sponsor)
			}
			return err
		}
		s.show(a, func(v *Approval) { v.Step, v.Code, v.Show = StepNumber, "", first })
		return nil
	})
	return nil
}

// sponsored has the person of the new device confirm the listed one.
func (s *service) sponsored(a *approving, sponsor format.Sponsor) {
	other := sponsor.Device()
	a.sponsor = sponsor
	s.show(a, func(v *Approval) { v.Step, v.Code, v.Other = StepConfirm, "", &other })
}

func (a *approving) waitFor(wants func(Carried) (*format.Signed, *format.Hash), came func(format.Signed, format.Hash) error) {
	a.wants, a.came = wants, came
}

func (s *service) giveOffer(a *approving, part Part, offer format.Signed) {
	a.give = append(a.give, func(ctx context.Context) error { return s.relay.GiveOffer(ctx, a.id, part, offer) })
}

// show changes what the screen is told of a.
func (s *service) show(a *approving, change func(*Approval)) Approval {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(&a.view)
	return a.view
}

func (s *service) viewOf(a *approving) Approval { return s.show(a, func(*Approval) {}) }

// Approval implements Service.
func (s *service) Approval() *Approval {
	a := s.ours()
	if a == nil {
		return nil
	}
	view := s.viewOf(a)
	return &view
}

func (s *service) current() *approving {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.approving
}

// ours is the approval of who is signed in, nil where there is none of
// theirs.
func (s *service) ours() *approving {
	a := s.current()
	if a == nil {
		return nil
	}
	if own, err := s.own(a.account); err != nil || !own {
		return nil
	}
	return a
}

// forgetApproval ends the approval there is and tells of it no more.
func (s *service) forgetApproval() {
	s.drop()
	s.mu.Lock()
	s.approving, s.window = nil, nil
	s.mu.Unlock()
}

// start has a followed until it is done or over, also after the call
// that began it.
func (s *service) start(ctx context.Context, a *approving) Approval {
	lasts := format.ApprovalLasts
	view := s.show(a, func(v *Approval) { v.ID, v.Step, v.Ends = a.id, StepOther, s.now().Add(lasts) })
	a.seen = view.Ends.Add(-lasts)
	if a.view.Side == SideNew {
		lasts += joinGrace
	}
	ctx, a.cancel = context.WithTimeout(context.WithoutCancel(ctx), lasts)
	s.mu.Lock()
	s.approving = a
	s.mu.Unlock()
	go s.pursue(ctx, a)
	return view
}

func (s *service) pursue(ctx context.Context, a *approving) {
	defer a.cancel()
	every := time.NewTicker(askEvery)
	defer every.Stop()
	for !s.ask(ctx, a) {
		select {
		case <-ctx.Done():
			a.steps.Lock()
			s.over(a, format.ErrEnded)
			a.steps.Unlock()
			return
		case <-every.C:
		}
	}
}

// ask takes a as far as garam's answer lets it, and says whether it is
// over.
func (s *service) ask(ctx context.Context, a *approving) bool {
	a.steps.Lock()
	defer a.steps.Unlock()
	view := s.viewOf(a)
	switch {
	case view.Step == StepDone || view.Step == StepEnded:
		return true
	case s.late(a):
		return s.over(a, format.ErrEnded)
	case view.Side == SideNew && view.Step == StepList:
		return s.joined(ctx, a)
	}
	for len(a.give) > 0 {
		if err := a.give[0](ctx); err != nil {
			return !unsure(err) && s.over(a, err)
		}
		a.give = a.give[1:]
	}
	carried, err := s.relay.OpenApproval(ctx)
	if errors.Is(err, ErrNoApproval) || err == nil && carried.ID != a.id {
		return s.over(a, format.ErrEnded)
	}
	if err != nil {
		return !unsure(err) && s.over(a, err)
	}
	if a.came == nil {
		return false
	}
	offer, hash := a.wants(carried)
	if offer == nil || hash == nil {
		return false
	}
	came := a.came
	a.came = nil
	if err := came(*offer, *hash); err != nil {
		return s.over(a, err)
	}
	return false
}

// late says whether the time of a is over. A clock that went back ends
// it too, since it no longer tells how much passed. steps is held.
func (s *service) late(a *approving) bool {
	now, view := s.now(), s.viewOf(a)
	ends := view.Ends
	if view.Side == SideNew && view.Step == StepList {
		ends = ends.Add(joinGrace)
	}
	back := now.Before(a.seen)
	a.seen = now
	return back || !now.Before(ends)
}

// over ends a for err, tells garam so and discards the device that was
// made for it. steps is held.
func (s *service) over(a *approving, err error) bool {
	var ended bool
	s.show(a, func(v *Approval) {
		if v.Step == StepDone || v.Step == StepEnded {
			ended = true
			return
		}
		v.Step, v.Err, v.Code, v.Show = StepEnded, err, "", ""
	})
	if ended {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), endLimit)
	defer cancel()
	if err := s.relay.EndApproval(ctx, a.id); err != nil {
		s.log.InfoContext(ctx, "garam was not told that an approval is over", "err", err)
	}
	if a.made.folder != "" {
		s.change.Lock()
		defer s.change.Unlock()
		s.abandon(ctx, a.made.folder)
	}
	return true
}

// drop ends the approval there is, for another or because the person
// says so.
func (s *service) drop() {
	a := s.current()
	if a == nil {
		return
	}
	a.cancel()
	a.steps.Lock()
	defer a.steps.Unlock()
	s.over(a, format.ErrEnded)
}

// CancelApproval implements Service.
func (s *service) CancelApproval(context.Context) error {
	if err := s.takeBack(); err != nil {
		return err
	}
	s.drop()
	return nil
}

// TypeNumber implements Service.
func (s *service) TypeNumber(ctx context.Context, id format.RandomID, number string) (Approval, error) {
	a := s.ours()
	if a == nil || a.id != id {
		return Approval{}, ErrNoApproval
	}
	a.steps.Lock()
	defer a.steps.Unlock()
	if s.viewOf(a).Step != StepNumber {
		return Approval{}, ErrApprovalStep
	}
	if s.late(a) {
		s.over(a, format.ErrEnded)
		return Approval{}, format.ErrEnded
	}
	tries, err := s.repository.Tries(ctx)
	if err != nil {
		return Approval{}, err
	}
	refused := a.typed(number, &tries)
	// Kept before the person learns whether it was right, so that ending
	// the app does not give another guess.
	if err := s.repository.KeepTries(ctx, tries); err != nil {
		s.over(a, err)
		return Approval{}, err
	}
	if refused != nil {
		s.over(a, refused)
		return Approval{}, refused
	}
	return s.viewOf(a), nil
}

// ConfirmApproval implements Service.
func (s *service) ConfirmApproval(ctx context.Context, id format.RandomID) (Approval, error) {
	a := s.ours()
	if a == nil || a.id != id {
		return Approval{}, ErrNoApproval
	}
	a.steps.Lock()
	view := s.viewOf(a)
	if view.Step != StepConfirm {
		a.steps.Unlock()
		return Approval{}, ErrApprovalStep
	}
	if s.late(a) {
		s.over(a, format.ErrEnded)
		a.steps.Unlock()
		return Approval{}, format.ErrEnded
	}
	view = s.show(a, func(v *Approval) { v.Step = StepList })
	// Begun before steps is free, so that a cancel finds it.
	ctx, e, done := s.errand(ctx)
	defer done()
	a.steps.Unlock()
	if view.Side == SideNew {
		return view, nil
	}
	err := s.sign(ctx, e, nil, func(device) (Act, error) {
		return Act{Kind: ActAdd, Devices: []format.Device{*view.Other}}, nil
	}, func(d device, approval crypto.Signer) (format.Signed, error) {
		if s.viewOf(a).Step != StepList {
			return format.Signed{}, format.ErrEnded
		}
		return d.list.SignAdd(a.newcomer, s.now(), approval)
	})
	a.steps.Lock()
	defer a.steps.Unlock()
	// The person took the confirmation back.
	if err != nil && s.viewOf(a).Step == StepEnded {
		err = format.ErrEnded
	}
	if errors.Is(err, format.ErrEnded) {
		s.over(a, err)
	}
	return s.show(a, func(v *Approval) {
		switch {
		case err == nil:
			v.Step, v.Show, v.Code = StepDone, "", ""
		case v.Step == StepList:
			// The person may confirm again within the time.
			v.Step = StepConfirm
		}
	}), err
}

// joined takes the list once it has this PC, as the approval has it.
// steps is held.
func (s *service) joined(ctx context.Context, a *approving) bool {
	entries, err := s.entriesWith(ctx, a)
	if err != nil {
		s.log.InfoContext(ctx, "this PC is not in the list of devices yet", "err", err)
		return false
	}
	s.change.Lock()
	err = s.list(ctx, a.made.folder, a.made.device, entries)
	s.change.Unlock()
	if err != nil {
		return s.over(a, err)
	}
	s.show(a, func(v *Approval) { v.Step, v.Show, v.Code = StepDone, "", "" })
	s.look()
	if err := s.relay.EndApproval(ctx, a.id); err != nil {
		s.log.InfoContext(ctx, "garam was not told that an approval is done", "err", err)
	}
	return true
}

func (s *service) entriesWith(ctx context.Context, a *approving) ([]format.Signed, error) {
	at, err := s.relay.Standing(ctx)
	switch {
	case err != nil:
		return nil, err
	case at.List == nil:
		return nil, ErrOtherList
	}
	entries, err := s.relay.Entries(ctx, at.List.ID, 0)
	if err != nil {
		return nil, err
	}
	list, err := format.ReadList(a.account, entries)
	if err != nil {
		return nil, err
	}
	if err := list.Joined(a.sponsor); err != nil {
		return nil, err
	}
	// It may have been removed again since.
	if _, ok := list.Device(a.made.device.ID()); !ok {
		return nil, format.ErrApprovalList
	}
	return entries, nil
}
