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
	"os"
	"path/filepath"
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
	// Full is a Linux that is off while the PC's disk is almost full, with
	// its bots. It starts by itself once there is room.
	Full State = "full"
	// Removing is a removal of all of it that has not ended. Nothing is set
	// up until RemoveAll ended.
	Removing State = "removing"
)

// Short is what too little free room of the PC's disk does to the bots
// while the Linux is up.
type Short string

// The shortages of room.
const (
	// NotShort is room enough.
	NotShort Short = ""
	// Low is less free than is kept for the bots, so that none starts a
	// command.
	Low Short = "low"
	// Held is bots that are stopped. They start by themselves once there
	// is room.
	Held Short = "held"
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
	// NotEnded is a Linux that may hold what was revoked and did not end.
	// Ending it is tried again meanwhile.
	NotEnded Reason = "notEnded"
	// What stands between a Windows PC and garam's Linux (ADR-0477
	// decision 45).
	VirtualizationOff Reason = "virtualizationOff"
	Forbidden         Reason = "forbidden"
	WSLMissing        Reason = "wslMissing"
	WSLOld            Reason = "wslOld"
	Restart           Reason = "restart"
	// WSLFailed is anything else that WSL said of itself.
	WSLFailed Reason = "wslFailed"
)

// Status is garam's Linux as it is now.
type Status struct {
	State State `json:"state"`
	// Got and Total are the bytes of a download.
	Got    int64  `json:"got"`
	Total  int64  `json:"total"`
	Reason Reason `json:"reason"`
	// Download is the bytes that a set-up would bring, and Need the room
	// the PC is to have free for it. Both are said of NotReady, and are 0
	// while the list of the system did not come.
	Download int64 `json:"download"`
	Need     int64 `json:"need"`
	// More is the room that is to be made where a set-up failed for Space,
	// and to be out of Full or of Short.
	More  int64 `json:"more"`
	Short Short `json:"short"`
	// Older says of Starting and Ready that the programs of garam that the
	// Linux runs are from before the app's.
	Older bool `json:"older"`
	// Stuck says of Removing that it ended with something left, and Left
	// names the bots that are. It goes on when RemoveAll is asked again.
	Stuck bool     `json:"stuck"`
	Left  []string `json:"left"`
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
	// Reached says whether their daemon answers. It fails of one that
	// answers and is of another release.
	Reached(ctx context.Context) (bool, error)
	// RemoveAll deletes the person's bots and takes an organization's off
	// this PC: by the daemon where reached, and else what garam and the
	// hub hold of them, for which the Linux is to be ended. It fails while
	// any is left, and may be asked again.
	RemoveAll(ctx context.Context, reached bool) error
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
	// Ending says whether the one that runs was told to end.
	Ending() bool
	// Outlast returns once no holder that was told to end runs.
	Outlast(ctx context.Context) error
	// Abandon has one that was just started end, once it is there to be
	// told, and waits at most a moment for that.
	Abandon()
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
	// Check says whether WSL lets a Windows PC set it up (Unready), and is
	// nil on a Mac.
	Check func(context.Context) error
	// Free is the room that is free where the disks are.
	Free func() (int64, error)
	Log  *slog.Logger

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
	// growing says that the disk of the work is being made larger.
	growing bool
	reason  Reason
	// more is what Status says of a set-up without room.
	more int64
	// removal says that RemoveAll runs, and removed how the last one that
	// failed did.
	removal bool
	removed error
	// listed says that the list of the system came, for what NotReady says.
	listed bool
	// notEnded says what NotEnded does.
	notEnded bool

	// login is held while the login item is told what to do, which is not
	// what ends a set-up (alone).
	login sync.Mutex

	// startWithin is that below where it is not set.
	startWithin time.Duration
}

// SetStuck keeps whether the Linux that may hold what was revoked did not
// end, which Status says until it did.
func (s *Setup) SetStuck(stuck bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notEnded = stuck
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
	if s.working != nil || s.changing || s.Files.removing() {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	s.working, s.done, s.reason, s.more, s.bringing = cancel, done, "", 0, true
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
	if s.Check != nil {
		if err := s.Check(ctx); err != nil {
			return err
		}
	}
	_, looked := s.Systems.Look(ctx)
	if looked == nil || errors.Is(looked, update.ErrPartly) {
		if err := s.room(); err != nil {
			return err
		}
		looked = errors.Join(looked, s.Systems.Bring(ctx))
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
			s.Log.Warn("what is newer of garam's Linux is not brought", "error", looked)
		}
	}
	s.mu.Lock()
	s.bringing = false
	s.mu.Unlock()
	if err := s.start(ctx); err != nil {
		return err
	}
	// Until it is seen to be there, one that has not begun looks like one
	// that ended.
	late := time.After(cmp.Or(s.startWithin, startWithin))
	for !s.Holding.There() && s.Holding.Why() == holder.WhyNone {
		select {
		case <-late:
			return errors.New("the holder of garam's Linux did not begin")
		case <-ctx.Done():
			s.Holding.Abandon()
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil
}

// start has a holder run, and the login item as the person chose. A
// set-up that was cancelled starts nothing, though a system is here.
func (s *Setup) start(ctx context.Context) (err error) {
	// One that ends is no holder, and holds the next one back.
	if err := s.Holding.Outlast(ctx); err != nil {
		return err
	}
	s.login.Lock()
	defer s.login.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	ran := s.Holding.There()
	if !ran {
		if err := s.Login.follow(); err != nil {
			s.Log.Warn("the login item of garam's Linux is not as it was chosen", "error", err)
		}
	}
	err = s.Holding.Start(ctx)
	// One that was cancelled as the holder opened is told to end.
	if !ran && ctx.Err() != nil {
		s.Holding.Abandon()
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("start the holder of garam's Linux: %w", err)
	}
	return nil
}

// SetLogin keeps the person's choice of starting garam's Linux at
// sign-in. Nothing that runs is ended by it: one that is turned off while
// the Linux runs is unregistered when it is next started. One that is
// turned on is registered only where a system is here to start.
func (s *Setup) SetLogin(on bool) error {
	s.login.Lock()
	defer s.login.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.Login.Off), 0o700); err != nil {
		return err
	}
	if err := s.Login.keep(on); err != nil {
		return err
	}
	switch {
	case s.Files.removing():
		return nil
	case !on && s.Holding.There():
		return nil
	case !on:
		return s.Login.Item.Unregister()
	}
	got, err := s.Systems.System()
	if err != nil {
		return nil
	}
	if err := got.Close(); err != nil {
		return err
	}
	return s.Login.Item.Register()
}

// needs is the bytes that are still to come of the system that was listed,
// and the room to have free for them: twice them, as bringing it asks,
// and what is kept free.
func (s *Setup) needs() (download, need int64, err error) {
	got, total, err := s.Systems.Progress()
	if err != nil {
		return 0, 0, err
	}
	download = max(total-got, 0)
	return download, 2*download + holder.KeptFree, nil
}

var errRoom = fmt.Errorf("%w for garam's Linux", update.ErrSpace)

// room fails where the disk has no room for a system that is to come.
func (s *Setup) room() error {
	download, need, err := s.needs()
	if err != nil || download == 0 {
		// Bringing it says what is wrong with the list.
		return nil
	}
	free, err := s.Free()
	if err != nil {
		return err
	}
	if free < need {
		s.mu.Lock()
		s.more = need - free
		s.mu.Unlock()
		return errRoom
	}
	return nil
}

// notReady is the Status of a PC that has no Linux and sets none up.
func (s *Setup) notReady(ctx context.Context) Status {
	status := Status{State: NotReady}
	s.mu.Lock()
	listed := s.listed
	s.mu.Unlock()
	if !listed {
		if _, err := s.Systems.Look(ctx); err != nil && !errors.Is(err, update.ErrPartly) {
			return status
		}
		s.mu.Lock()
		s.listed = true
		s.mu.Unlock()
	}
	download, need, err := s.needs()
	if err != nil {
		return status
	}
	status.Download, status.Need = download, need
	return status
}

// reasonOf is the Reason of a set-up that ended with err.
func reasonOf(err error) Reason {
	var unready unready
	switch {
	case errors.As(err, &unready):
		return unready.reason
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
	working, bringing, reason, more, notEnded := s.working != nil, s.bringing, s.reason, s.more, s.notEnded
	removal, removed, growing := s.removal, s.removed, s.growing
	s.mu.Unlock()
	switch {
	// One that could not even keep that it began, as on a full disk, is
	// said all the same.
	case s.Files.removing() || !removal && removed != nil:
		status := Status{State: Removing}
		if !removal && removed != nil {
			status.Stuck = true
			var left interface{ Left() []string }
			if errors.As(removed, &left) {
				status.Left = left.Left()
			}
		}
		return status
	case growing:
		// The Linux is off for a moment.
		return Status{State: Starting}
	case notEnded:
		return Status{State: Failed, Reason: NotEnded}
	case bringing:
		// Until there is a list, nothing is known of how much is to come.
		got, total, err := s.Systems.Progress()
		if err != nil {
			got, total = 0, 0
		}
		return Status{State: Downloading, Got: got, Total: total}
	case working && s.Holding.Ending():
		// The one before is waited for.
		return Status{State: Starting}
	case s.Holding.There():
		// Free is read for what is to be made, and a room that cannot be
		// read says nothing.
		more := int64(0)
		if free, err := s.Free(); err == nil {
			more = max(holder.KeptFree-free, 0)
		}
		status := Status{State: Starting, More: more, Older: s.Files.older()}
		switch s.Files.stopped() {
		case holder.StoppedLinux:
			return Status{State: Full, More: more}
		case holder.StoppedBots:
			status.Short = Held
		case holder.StoppedNone:
			if more > 0 {
				status.Short = Low
			}
		}
		if s.Holding.Answers(ctx) {
			status.State = Ready
		}
		return status
	case working:
		return Status{State: Starting}
	case reason != "":
		return Status{State: Failed, Reason: reason, More: more}
	}
	if why := s.Holding.Why(); why != holder.WhyNone {
		return Status{State: Failed, Reason: Reason(why)}
	}
	return s.notReady(ctx)
}
