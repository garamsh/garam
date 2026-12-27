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
)

// Run implements Service.
func (s *service) Run(ctx context.Context) {
	s.change.Lock()
	s.discard(ctx)
	s.change.Unlock()
	failed := 0
	for ctx.Err() == nil {
		// Set before connect reads whether remote use is on, so that
		// turning it off ends whatever began.
		connection, hangUp := context.WithCancel(ctx)
		s.mu.Lock()
		s.hangUp = hangUp
		s.mu.Unlock()
		wasReady, err := s.connect(connection)
		hangUp()
		s.mu.Lock()
		s.connected, s.problem = false, err
		if errors.Is(err, context.Canceled) {
			// This PC hung up itself.
			s.problem = nil
		}
		s.mu.Unlock()
		if wasReady {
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
	for _, one := range []error{ErrOff, ErrStopped, ErrKeyGone, ErrEarlierCopy, ErrNoKeyring} {
		if errors.Is(err, one) {
			return 0
		}
	}
	for _, one := range []error{ErrOtherAccount, ErrOtherList, ErrUnserved} {
		if errors.Is(err, one) {
			return asideWait
		}
	}
	if errorx.IsKind(err, errorx.KindUnauthenticated) {
		return asideWait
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

// discard ends, once in a run of the app and before it makes a device,
// one that an earlier run made for an approval it did not live to see.
// One that began a list stays for adopt. change is held.
func (s *service) discard(ctx context.Context) {
	if s.discarded {
		return
	}
	s.discarded = true
	made, err := s.repository.Devices(ctx, StateMade)
	for _, one := range made {
		if one.Entry == nil {
			err = errors.Join(err, s.repository.End(ctx, one.Folder, time.Time{}))
		}
	}
	if err != nil {
		s.log.WarnContext(ctx, "a device that was not approved is not discarded yet", "err", err)
	}
	s.sweep(ctx)
}

// connect opens the one connection and follows it to its end: the list
// first, then the key documents and only then what was sealed to this PC
// (Section 5.3). wasReady says that all that waited had come.
func (s *service) connect(ctx context.Context) (wasReady bool, err error) {
	d, err := s.active(ctx)
	if err != nil {
		return false, err
	}
	identity, err := s.identity(ctx, d.Own)
	if err != nil {
		return false, err
	}
	at, err := s.relay.Standing(ctx)
	switch {
	case err != nil:
		return false, err
	case at.Account != d.Account:
		return false, ErrOtherAccount
	case at.List == nil:
		return false, ErrOtherList
	}
	if err := s.take(ctx, *at.List); err != nil {
		return false, err
	}
	claim, err := format.Claim{Account: d.Account, At: s.now().UnixMilli(), Device: d.Device, Session: at.Session}.Sign(identity)
	if err != nil {
		return false, err
	}
	if err := s.relay.Claim(ctx, d.Device, claim); err != nil {
		return false, err
	}
	if err := s.learn(ctx); err != nil {
		return false, err
	}

	var turning sync.WaitGroup
	defer turning.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	err = s.relay.Follow(ctx, d.Device, func(e Event) error {
		switch {
		case e.Moved != nil:
			return s.take(ctx, *e.Moved)
		case e.Keys:
			return s.learn(ctx)
		case e.Leaving != nil:
			return s.takeLeaving(ctx, *e.Leaving)
		case e.Envelope != nil:
			return s.receive(ctx, *e.Envelope, wasReady)
		case e.Ended != nil:
			return s.receiveEnded(ctx, *e.Ended)
		case e.Ready != nil && !wasReady:
			if err := s.arrived(ctx, *e.Ready); err != nil {
				return err
			}
			wasReady = true
			s.mu.Lock()
			s.connected, s.problem = true, nil
			s.mu.Unlock()
			turning.Go(func() { s.keepTurning(ctx, cancel) })
		}
		return nil
	})
	return wasReady, err
}

// keepTurning changes and deletes receiving keys as they come due. It
// hangs up where this PC finds itself an earlier copy.
func (s *service) keepTurning(ctx context.Context, hangUp context.CancelFunc) {
	every := time.NewTicker(turnEvery)
	defer every.Stop()
	for {
		s.change.Lock()
		if d, err := s.active(ctx); err == nil {
			if self, _ := d.self(); self.Role.Hosts() {
				s.withdraw(ctx, d)
			}
		}
		err := s.turnKeys(ctx)
		s.change.Unlock()
		if errors.Is(err, ErrEarlierCopy) {
			hangUp()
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
