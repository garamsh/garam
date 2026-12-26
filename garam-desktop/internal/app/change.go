package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/handover"
	"github.com/garamsh/garam/lib/errorx"
)

// callsWait is how long the bots' tool calls in hand may take to finish
// before the app changes. One that takes longer is told to be made
// again.
const callsWait = 30 * time.Second

// ErrReopen is an app that gave its data out of its hands and could
// start neither the new version nor its own again.
var ErrReopen = errorx.NewWithCode(errorx.KindUnavailable, "update.reopen", "no version started: the app has to be opened again", nil)

// WindowView is where a window is and how large.
type WindowView struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"`
}

// HandedView is what an app gives the one that follows it.
type HandedView struct {
	// Page is the page's own, which the core reads nothing of and keeps
	// out of every log: it holds words that were not sent.
	Page   string     `json:"page"`
	Window WindowView `json:"window"`
	// Version is the one that was pressed.
	Version string `json:"version"`
}

// Read answers what a view given over the pair says, and nothing for
// one that cannot be read.
func (h *HandedView) Read(view handover.View) {
	if len(view) == 0 {
		return
	}
	var read HandedView
	if json.Unmarshal(view, &read) != nil {
		slog.Error("the view of the app before cannot be read, and the window opens as at a start")
		return
	}
	*h = read
}

// Change is what the button does with the parts of the app.
type Change struct {
	// TurnOn has the launcher run a version from the next start on.
	TurnOn func(ctx context.Context, version string) error
	// Settle waits for what LetGo would wait for with no window to show,
	// such as a renewal of the sign-in.
	Settle func(ctx context.Context)
	// HandOver finishes the bots' tool calls in hand and takes no more,
	// and TakeBack takes them again.
	HandOver func(ctx context.Context, limit time.Duration) error
	TakeBack func()
	// Window answers where the window is.
	Window func() WindowView
	// LetGo ends all that writes and closes the data. The app does no
	// more than show its window after it.
	LetGo func()
	// Start starts the app that follows this one (handover.Start).
	Start func(view handover.View, undoes string) (Follower, error)
	// Forward has every later launch that finds this app told to to.
	Forward func(to func(args []string))
	// Quit ends the app.
	Quit func()
	// Copying says whether the data is still being copied, or put back,
	// for the app that follows, once that took CopyingAfter.
	Copying      func(bool)
	CopyingAfter time.Duration
}

// DataCopying is emitted while the data is copied for the app that
// follows.
const DataCopying = "data-copying"

// copyingAfter is how long a copy takes before the window says so, where
// Change names no other.
const copyingAfter = 3 * time.Second

// Follower is an app that was started to follow this one
// (handover.Next).
type Follower interface {
	Shown(limit time.Duration) error
	Begun() <-chan struct{}
	Launched(args []string)
}

// ChangeService changes the running app for another version in the same
// place of the screen (desktop-update.md §The button).
type ChangeService struct {
	change  Change
	closing *ClosingService

	mu sync.Mutex
	// handed is what the app before gave, until the page takes it.
	handed *HandedView
	// changing is set once Change was called.
	changing bool
}

// NewChangeService returns the service. handed is what the app before
// this one gave, nil where a person opened this one.
func NewChangeService(change Change, closing *ClosingService, handed *HandedView) *ChangeService {
	return &ChangeService{change: change, closing: closing, handed: handed}
}

// Handed is what the page opens on.
type Handed struct {
	// Page is what the page before wrote, empty where there was none.
	Page string `json:"page"`
	// Missed is a version that was pressed and is not the one that runs,
	// or empty.
	Missed string `json:"missed"`
}

// TakeHanded answers what the page of the app before gave this one,
// once.
func (s *ChangeService) TakeHanded() Handed {
	s.mu.Lock()
	defer s.mu.Unlock()
	taken := s.handed
	s.handed = nil
	if taken == nil {
		return Handed{}
	}
	h := Handed{Page: taken.Page}
	if taken.Version != Version {
		h.Missed = taken.Version
	}
	return h
}

// Prepare turns a version on that UpdateService.PrepareUpdate brought,
// and finishes what the bots asked of the app. The window works on
// meanwhile. It is what a person's press calls first, and Stay or
// Change follows it.
func (s *ChangeService) Prepare(ctx context.Context, version string) error {
	if err := s.change.TurnOn(ctx, version); err != nil {
		return err
	}
	s.change.Settle(ctx)
	if err := s.change.HandOver(ctx, callsWait); err != nil {
		// A call that is lost with it is made again by the bot, which an
		// update does not wait for.
		slog.WarnContext(ctx, "the daemon is not told that another app follows", "error", err)
	}
	return nil
}

// Stay goes on with this app after Prepare. The version stays turned on
// for the next start.
func (s *ChangeService) Stay() { s.change.TakeBack() }

// Change starts the version that is turned on, on the view that the
// page gives, and ends this app once that one shows itself. Where it
// does not, this version is started again on the same view, by the
// launcher that puts the data back first. It answers only where neither
// came up: ErrReopen.
func (s *ChangeService) Change(version string, page string) error {
	s.mu.Lock()
	if s.changing {
		s.mu.Unlock()
		return nil
	}
	s.changing = true
	s.mu.Unlock()
	view, err := json.Marshal(HandedView{Page: page, Window: s.change.Window(), Version: version})
	if err != nil {
		return err
	}
	s.closing.Changes()
	s.change.LetGo()
	for _, undoes := range []string{"", version} {
		if s.follow(view, undoes) {
			s.closing.Follows()
			s.change.Quit()
			return nil
		}
	}
	s.closing.Follows()
	return ErrReopen
}

func (s *ChangeService) follow(view handover.View, undoes string) bool {
	next, err := s.change.Start(view, undoes)
	if err != nil {
		slog.Error("the app that follows was not started", "error", err)
		return false
	}
	s.change.Forward(next.Launched)
	heard := s.tellCopying(next.Begun())
	err = next.Shown(handover.Limit)
	heard()
	if err != nil {
		slog.Error("the app that follows did not show itself", "undoes", undoes, "error", err)
		return false
	}
	return true
}

// tellCopying says that the data is being copied where begun is not
// closed in time, and takes it back once it is, or once the call it
// answers is made.
func (s *ChangeService) tellCopying(begun <-chan struct{}) (stop func()) {
	if s.change.Copying == nil {
		return func() {}
	}
	after := s.change.CopyingAfter
	if after == 0 {
		after = copyingAfter
	}
	stopped, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-begun:
			return
		case <-stopped:
			return
		case <-time.After(after):
		}
		s.change.Copying(true)
		select {
		case <-begun:
		case <-stopped:
		}
		s.change.Copying(false)
	}()
	return func() {
		close(stopped)
		<-done
	}
}
