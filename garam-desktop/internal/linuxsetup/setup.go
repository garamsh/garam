// Package linuxsetup is what the app does about garam's Linux on a Mac
// (ADR-0477): it brings the system, has the holder run, says how far
// that is, and removes it all where the person asks. The machine is the
// holder's, which is a program of its own.
package linuxsetup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/holder"
	"github.com/garamsh/garam/garam-desktop/internal/update"
)

// State is how far garam's Linux is.
type State string

// The states of garam's Linux.
const (
	NotReady    State = "notReady"
	Downloading State = "downloading"
	Starting    State = "starting"
	Ready       State = "ready"
	Failed      State = "failed"
)

// Reason is why garam's Linux is Failed.
type Reason string

// The reasons that the app tells apart.
const (
	// Offline is a system that did not come.
	Offline Reason = "offline"
	// Space is a disk of the PC with too little room.
	Space Reason = "space"
	// OldMac is a macOS below the oldest that is served.
	OldMac Reason = "oldMac"
	// Unverified is a file that is not the one that was signed.
	Unverified Reason = "unverified"
	// NotStarted is a Linux that did not start, or stopped on its own.
	NotStarted Reason = "notStarted"
	// AppTooOld is a system that a newer app runs.
	AppTooOld Reason = "appTooOld"
	// OtherKey is a disk of the logins of another key. The way out is to
	// sign in anew (SignInAnew).
	OtherKey Reason = "otherKey"
)

// Status is garam's Linux as it is now.
type Status struct {
	State State `json:"state"`
	// Got and Total are the bytes of a download.
	Got    int64  `json:"got"`
	Total  int64  `json:"total"`
	Reason Reason `json:"reason"`
}

// Systems are garam's Linux as it lies on this PC
// (update.LinuxSystems).
type Systems interface {
	Look(ctx context.Context) (update.LinuxList, error)
	Bring(ctx context.Context) error
	Progress() (got, total int64, err error)
	System() (update.LinuxSystem, error)
}

// Bots are the bots of this PC, as removing it all takes them.
type Bots interface {
	// RemoveAll deletes the person's bots and takes an organization's off
	// this PC. It fails while any is left, and may be asked again.
	RemoveAll(ctx context.Context) error
	// Organizations is how many bots of organizations work on this PC.
	Organizations(ctx context.Context) (int, error)
}

// Holding is the program that holds garam's Linux.
type Holding interface {
	// Start has one run, and does nothing where one does. Why says nothing
	// of one before it once it returns.
	Start(ctx context.Context) error
	// Stop ends it and its Linux in order, and returns once both are gone.
	Stop(ctx context.Context) error
	// There says whether one runs.
	There() bool
	// Answers says whether the daemon of its Linux answers.
	Answers(ctx context.Context) bool
	// Why is why the last one ended, where it said.
	Why() holder.Why
}

// Setup is one PC's.
type Setup struct {
	Systems Systems
	Holding Holding
	Bots    Bots
	Login   *Login
	Files   Files
	// OldMac says whether this macOS is below the oldest that is served.
	OldMac func() bool
	Log    *slog.Logger

	mu sync.Mutex
	// working ends the set-up that is under way, and done is closed once it
	// ended. Both are nil where none is.
	working context.CancelFunc
	done    chan struct{}
	// bringing says that the set-up is at the download.
	bringing bool
	// changing says that the disks or the key are being changed, and
	// nothing is set up meanwhile.
	changing bool
	reason   Reason

	// startWithin is that below where it is not set.
	startWithin time.Duration
}

// startWithin is how long a holder that was started may take to be there
// or to say why it is not.
const startWithin = 30 * time.Second

// SetUp brings the system and starts the Linux. It returns at once, and
// Status follows it. One that was cancelled or failed goes on from what
// it brought. It ends with ctx.
func (s *Setup) SetUp(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.working != nil || s.changing {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	s.working, s.done, s.reason, s.bringing = cancel, done, "", true
	go func() {
		defer close(done)
		defer cancel()
		err := s.setUp(ctx)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.working, s.done, s.bringing = nil, nil, false
		// One that was cancelled failed at nothing.
		if err != nil && ctx.Err() == nil {
			s.reason = reasonOf(err)
			s.Log.Warn("garam's Linux was not set up", "error", err)
		}
	}()
}

var errOldMac = errors.New("this macOS is older than the oldest that is served")

func (s *Setup) setUp(ctx context.Context) error {
	if s.OldMac() {
		return errOldMac
	}
	_, looked := s.Systems.Look(ctx)
	if looked == nil {
		looked = s.Systems.Bring(ctx)
	}
	if looked != nil {
		// A system that is here starts with no network.
		got, err := s.Systems.System()
		if err != nil {
			return looked
		}
		if err := got.Close(); err != nil {
			return err
		}
		if !errors.Is(looked, update.ErrDownload) {
			s.Log.Warn("a newer system of garam's Linux is not brought", "error", looked)
		}
	}
	s.mu.Lock()
	s.bringing = false
	s.mu.Unlock()
	if err := s.Login.SetUp(); err != nil {
		s.Log.Warn("garam's Linux does not start at sign-in", "error", err)
	}
	if err := s.Holding.Start(ctx); err != nil {
		return fmt.Errorf("start the holder of garam's Linux: %w", err)
	}
	// Until it is seen to be there, one that has not begun looks like one
	// that ended.
	late := time.After(cmp.Or(s.startWithin, startWithin))
	for !s.Holding.There() && s.Holding.Why() == holder.WhyNone {
		select {
		case <-late:
			return errors.New("the holder of garam's Linux did not begin")
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil
}

// reasonOf is the Reason of a set-up that ended with err.
func reasonOf(err error) Reason {
	switch {
	case errors.Is(err, errOldMac):
		return OldMac
	case errors.Is(err, update.ErrSpace):
		return Space
	case errors.Is(err, update.ErrDownload), errors.Is(err, update.ErrNone):
		return Offline
	case errors.Is(err, update.ErrAppTooOld):
		return AppTooOld
	case errors.Is(err, update.ErrRefused), errors.Is(err, update.ErrChanged),
		errors.Is(err, update.ErrClock), errors.Is(err, update.ErrListExpired):
		return Unverified
	}
	return NotStarted
}

// alone ends a set-up that is under way and has none begin until release.
// It is errBusy while another has it so.
func (s *Setup) alone() (release func(), err error) {
	s.mu.Lock()
	if s.changing {
		s.mu.Unlock()
		return nil, errBusy
	}
	s.changing = true
	s.mu.Unlock()
	s.Cancel()
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.changing, s.reason = false, ""
	}, nil
}

var errBusy = errors.New("garam's Linux is being changed")

// Cancel ends a set-up that is under way, and returns once it ended.
// What was brought is kept.
func (s *Setup) Cancel() {
	s.mu.Lock()
	cancel, done := s.working, s.done
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

// Status is how far garam's Linux is now.
func (s *Setup) Status(ctx context.Context) Status {
	s.mu.Lock()
	working, bringing, reason := s.working != nil, s.bringing, s.reason
	s.mu.Unlock()
	switch {
	case bringing:
		// Until there is a list, nothing is known of how much is to come.
		got, total, err := s.Systems.Progress()
		if err != nil {
			got, total = 0, 0
		}
		return Status{State: Downloading, Got: got, Total: total}
	case s.Holding.There():
		if s.Holding.Answers(ctx) {
			return Status{State: Ready}
		}
		return Status{State: Starting}
	case working:
		return Status{State: Starting}
	case reason != "":
		return Status{State: Failed, Reason: reason}
	}
	if why := s.Holding.Why(); why != holder.WhyNone {
		return Status{State: Failed, Reason: Reason(why)}
	}
	return Status{State: NotReady}
}
