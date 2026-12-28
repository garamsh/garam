package remote

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

const (
	// firstWait and longestWait are how long a lost connection waits
	// before it is opened anew (Section 11).
	firstWait   = time.Second
	longestWait = 30 * time.Second
	// asideWait is the wait where garam has nothing for this PC as things
	// stand: another account, another list or no remote use.
	asideWait = 15 * time.Minute
	// turnEvery is how often a connected PC looks at the age of its keys.
	turnEvery = time.Hour
	// lookEvery is how often a PC looks which bots its devices may know
	// of, also while it is not connected. What was said since the last look
	// before the daemon ended stays on the PC.
	lookEvery = 5 * time.Minute
	// dropEvery is how often it forgets the words it needs no more.
	dropEvery = 24 * time.Hour
	// steadyFor is how long a connection holds before the next loss counts
	// as the first again.
	steadyFor = time.Minute
)

// Run implements Service.
func (s *service) Run(ctx context.Context) {
	s.change.Lock()
	s.tidy(ctx)
	s.change.Unlock()
	var looking sync.WaitGroup
	defer looking.Wait()
	looking.Go(func() { s.keepLooking(ctx) })
	looking.Go(func() { s.keepSending(ctx) })
	failed := 0
	for ctx.Err() == nil {
		// Set before connect reads whether remote use is on, so that
		// turning it off ends whatever began.
		connection, hangUp := context.WithCancel(ctx)
		s.mu.Lock()
		s.hangUp = hangUp
		s.mu.Unlock()
		held, err := s.connect(connection)
		hangUp()
		if errorx.IsKind(err, errorx.KindUnauthenticated) {
			err = ErrSignedOut
		}
		s.mu.Lock()
		s.connected, s.problem = false, err
		if errors.Is(err, context.Canceled) {
			// This PC hung up itself.
			s.problem = nil
		}
		s.mu.Unlock()
		if held >= steadyFor {
			failed = 0
		}
		wait := pause(err, failed)
		failed++
		if wait > 0 && ctx.Err() == nil {
			s.log.InfoContext(ctx, "this PC is not connected for its owner's devices", "err", err, "again", wait)
		}
		if s.rest(ctx, wait) {
			failed = 0
		}
	}
}

// rest waits for wait, or with 0 for ever, and says whether it was
// woken.
func (s *service) rest(ctx context.Context, wait time.Duration) bool {
	var over <-chan time.Time
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		over = timer.C
	}
	select {
	case <-ctx.Done():
	case <-over:
	case <-s.wake:
		return true
	}
	return false
}

// pause is how long to wait after err, the failed-th in a row, and 0
// where only the person changes it.
func pause(err error, failed int) time.Duration {
	for _, one := range []error{ErrOff, ErrStopped, ErrKeyGone, ErrEarlierCopy, ErrNoKeyring, ErrSignedOut, ErrClaimed} {
		if errors.Is(err, one) {
			return 0
		}
	}
	for _, one := range []error{ErrOtherAccount, ErrOtherList, ErrUnserved} {
		if errors.Is(err, one) {
			return asideWait
		}
	}
	wait := min(firstWait<<min(failed, 5), longestWait)
	return wait + rand.N(wait/2)
}

// look has Run begin again by what is stored now, and ends the
// connection there is.
func (s *service) look() {
	s.mu.Lock()
	if s.hangUp != nil {
		s.hangUp()
	}
	s.mu.Unlock()
	s.Wake()
}

// tidy finishes what an earlier run or a locked keyring left: a device
// that was made for an approval nobody lived to see ends, and the keys of
// each one that ended are deleted. One that began a list stays for adopt.
// change is held.
func (s *service) tidy(ctx context.Context) {
	if !s.discarded {
		made, err := s.repository.Devices(ctx, StateMade)
		for _, one := range made {
			if one.Entry == nil {
				err = errors.Join(err, s.repository.End(ctx, one.Folder, time.Time{}))
			}
		}
		if err != nil {
			s.log.WarnContext(ctx, "a device that was not approved is not discarded yet", "err", err)
		}
		s.discarded = err == nil
	}
	s.sweep(ctx)
}

// connect opens the one connection and follows it to its end: the list
// first, then the key documents and only then what was sealed to this PC
// (Section 5.3). held is for how long after all that waited had come.
func (s *service) connect(ctx context.Context) (held time.Duration, err error) {
	use, err := s.repository.Use(ctx)
	if err != nil {
		return 0, err
	}
	// Nothing is asked of garam while remote use is off.
	if use.On {
		if err := s.known(ctx); err != nil {
			return 0, err
		}
	}
	d, err := s.begun(ctx)
	if err != nil {
		return 0, err
	}
	identity, err := s.identity(ctx, d.Own)
	if err != nil {
		return 0, err
	}
	at, err := s.relay.Standing(ctx)
	switch {
	case err != nil:
		return 0, err
	case at.Account != d.Account:
		return 0, ErrOtherAccount
	case at.List == nil:
		return 0, ErrOtherList
	}
	if err := s.take(ctx, *at.List); err != nil {
		return 0, err
	}
	claim, err := format.Claim{Account: d.Account, At: s.now().UnixMilli(), Device: d.Device, Session: at.Session}.Sign(identity)
	if err != nil {
		return 0, err
	}
	if err := s.relay.Claim(ctx, d.Device, claim); err != nil {
		return 0, err
	}
	if err := s.repository.Claimed(ctx, at.Session); err != nil {
		return 0, err
	}
	if err := s.learn(ctx); err != nil {
		return 0, err
	}

	var turning sync.WaitGroup
	defer turning.Wait()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var ready time.Time
	err = s.relay.Follow(ctx, d.Device, func(e Event) error {
		switch {
		case e.Moved != nil:
			return s.take(ctx, *e.Moved)
		case e.Keys:
			return s.learn(ctx)
		case e.Leaving != nil:
			return s.takeLeaving(ctx, *e.Leaving)
		case e.Envelope != nil:
			return s.receive(ctx, *e.Envelope, !ready.IsZero())
		case e.Ended != nil:
			return s.receiveEnded(ctx, *e.Ended)
		case e.Present != nil:
			return s.present(ctx, *e.Present)
		case e.Ready != nil && ready.IsZero():
			if err := s.arrived(ctx, *e.Ready); err != nil {
				return err
			}
			if err := s.presences(ctx); err != nil {
				return err
			}
			ready = s.now()
			s.mu.Lock()
			s.connected, s.problem = true, nil
			s.mu.Unlock()
			turning.Go(func() { s.keepTurning(ctx, cancel) })
		}
		return nil
	})
	if errors.Is(context.Cause(ctx), ErrEarlierCopy) {
		err = ErrEarlierCopy
	}
	if !ready.IsZero() {
		held = s.now().Sub(ready)
	}
	return held, err
}

// presences takes who is on as the connection opened: garam says on it
// only what changes after (Section 11).
func (s *service) presences(ctx context.Context) error {
	known, err := s.relay.Known(ctx)
	if err != nil {
		return err
	}
	for _, one := range known {
		if err := s.present(ctx, Presence{Device: one.Device, On: one.Connected}); err != nil {
			return err
		}
	}
	return nil
}

// begun is the device that connects, once what an earlier run could not
// finish is done: keys of a device that ended, and a removal.
func (s *service) begun(ctx context.Context) (device, error) {
	s.change.Lock()
	defer s.change.Unlock()
	s.tidy(ctx)
	// What was not taken garam gives once more.
	s.deferred, s.settled, s.held = nil, false, nil
	clear(s.beyond)
	clear(s.sent)
	// Who is on is asked again on the new connection.
	for _, one := range s.fars {
		one.on = false
	}
	d, err := s.active(ctx)
	if err != nil {
		return device{}, err
	}
	return d, s.still(ctx, d)
}

// keepLooking has the devices delete what they are no longer served, also
// where none of them asks for anything, and begins the words that wait
// for what is over.
func (s *service) keepLooking(ctx context.Context) {
	every := time.NewTicker(s.lookEvery)
	defer every.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-every.C:
		}
		s.change.Lock()
		err := s.age(ctx)
		s.change.Unlock()
		if err := errors.Join(err, s.lookOnce(ctx)); err != nil && ctx.Err() == nil {
			s.log.WarnContext(ctx, "words from other devices were not looked at", "err", err)
		}
	}
}

func (s *service) lookOnce(ctx context.Context) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.active(ctx)
	if none(err) || errors.Is(err, ErrStopped) {
		return nil
	}
	if err != nil {
		return err
	}
	if self, _ := d.self(); !self.Role.Hosts() {
		return nil
	}
	s.withdraw(ctx, d)
	if !s.settled {
		return nil
	}
	if err := s.beginSaid(ctx, d, ""); err != nil {
		return err
	}
	return s.answerHeld(ctx)
}

// keepTurning changes and deletes receiving keys as they come due. It
// hangs up where this PC finds itself an earlier copy.
func (s *service) keepTurning(ctx context.Context, hangUp context.CancelCauseFunc) {
	every := time.NewTicker(turnEvery)
	defer every.Stop()
	for {
		s.change.Lock()
		if _, err := s.active(ctx); err == nil && s.now().Sub(s.dropped).Abs() >= dropEvery {
			s.forgetSaid(ctx)
		}
		err := s.turnKeys(ctx)
		s.change.Unlock()
		if errors.Is(err, ErrEarlierCopy) || errors.Is(err, ErrOtherAccount) {
			hangUp(err)
			return
		}
		if err != nil && ctx.Err() == nil {
			s.log.WarnContext(ctx, "the receiving key was not changed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-every.C:
		}
	}
}

func (s *service) takeLeaving(ctx context.Context, leaving format.Signed) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.active(ctx)
	if err != nil {
		return err
	}
	if err := s.leave(ctx, &d, leaving); err != nil {
		s.log.WarnContext(ctx, "a browser's leaving was refused", "err", err)
	}
	return nil
}
