package app

import (
	"context"
	"encoding/base64"
	"errors"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/lib/errorx"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// The events of a watch of a bot's screen.
const (
	// ScreenFrameEvent carries one frame of a watch as a ScreenFrame.
	ScreenFrameEvent = "screen:frame"
	// ScreenEndedEvent says a watch ended, as a ScreenEnd.
	ScreenEndedEvent = "screen:ended"
)

// screenWait bounds one call of the screen: the daemon answers from the
// bot's browser at once, or refuses.
const screenWait = 30 * time.Second

// ScreenFrame is one frame of a watch. The frame reaches the page from
// the daemon at this PC and goes nowhere else (garam ADR 0366).
type ScreenFrame struct {
	Watch string `json:"watch"`
	// PNG is the frame, base64 encoded.
	PNG string `json:"png"`
}

// ScreenEnd says the watch named ended, whatever ended it but an Unwatch.
type ScreenEnd struct {
	Watch string `json:"watch"`
	// Detail is the core's error, empty where the daemon closed the stream.
	Detail string `json:"detail,omitempty"`
}

// ScreenService relays the owner's calls of a bot's screen to the
// daemon at this PC: which targets show a screen, watching one, taking
// it over and handing it back, input while it is held, and clearing its
// profile (interface 12, garam ADR 0366).
type ScreenService struct {
	client *place.Client
	emit   func(event string, data any)

	mu      sync.Mutex
	watches map[string]watched
}

// watched is an open watch: what it looks at and how it ends.
type watched struct {
	bot, target string
	cancel      context.CancelFunc
}

// NewScreenService returns the service over client; emit carries the
// watch's events to the page.
func NewScreenService(client *place.Client, emit func(event string, data any)) *ScreenService {
	return &ScreenService{client: client, emit: emit, watches: map[string]watched{}}
}

// ScreenTargets lists the targets of the bot that show a screen.
func (s *ScreenService) ScreenTargets(ctx context.Context, bot string) ([]v1alpha1.ScreenTarget, error) {
	ctx, cancel := context.WithTimeout(ctx, screenWait)
	defer cancel()
	targets, err := s.client.ScreenTargets(ctx, bot)
	if targets == nil {
		targets = []v1alpha1.ScreenTarget{}
	}
	return targets, err
}

// TakeOver holds the target for the owner.
func (s *ScreenService) TakeOver(ctx context.Context, bot, target string) error {
	ctx, cancel := context.WithTimeout(ctx, screenWait)
	defer cancel()
	return s.client.TakeOver(ctx, bot, target)
}

// HandBack gives the target back to the bot.
func (s *ScreenService) HandBack(ctx context.Context, bot, target string) error {
	ctx, cancel := context.WithTimeout(ctx, screenWait)
	defer cancel()
	return s.client.HandBack(ctx, bot, target)
}

// Input sends one click, text or scroll to a held target.
func (s *ScreenService) Input(ctx context.Context, bot, target string, in v1alpha1.ScreenInput) error {
	ctx, cancel := context.WithTimeout(ctx, screenWait)
	defer cancel()
	return s.client.ScreenInput(ctx, bot, target, in)
}

// ClearProfile empties the target's browser profile, which the bot
// signs in with.
func (s *ScreenService) ClearProfile(ctx context.Context, bot, target string) error {
	ctx, cancel := context.WithTimeout(ctx, screenWait)
	defer cancel()
	return s.client.ClearProfile(ctx, bot, target)
}

// Watch opens the target's frames as the watch the page names. Each
// frame reaches the page as a ScreenFrameEvent; the end of the stream,
// whatever ended it but an Unwatch, as a ScreenEndedEvent.
func (s *ScreenService) Watch(ctx context.Context, bot, target, watch string) error {
	run, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.mu.Lock()
	if _, taken := s.watches[watch]; taken {
		s.mu.Unlock()
		cancel()
		return errorx.New(errorx.KindInvalidArgument, "the watch is already open")
	}
	s.watches[watch] = watched{bot: bot, target: target, cancel: cancel}
	s.mu.Unlock()
	go func() {
		err := s.client.WatchScreen(run, bot, target, func(png []byte) {
			s.emit(ScreenFrameEvent, ScreenFrame{Watch: watch, PNG: base64.StdEncoding.EncodeToString(png)})
		})
		s.mu.Lock()
		_, held := s.watches[watch]
		delete(s.watches, watch)
		s.mu.Unlock()
		cancel()
		if held {
			end := ScreenEnd{Watch: watch}
			if err != nil {
				end.Detail = err.Error()
			}
			s.emit(ScreenEndedEvent, end)
		}
	}()
	return nil
}

// Unwatch closes a watch. A watch already ended is let go.
func (s *ScreenService) Unwatch(watch string) {
	s.mu.Lock()
	w, ok := s.watches[watch]
	delete(s.watches, watch)
	s.mu.Unlock()
	if ok {
		w.cancel()
	}
}

// ScreenActivity is a screen target the owner must be shown at all
// times, wherever the app is: one a bot is operating, one the owner
// holds, or one a watch is open on (garam ADR 0366).
type ScreenActivity struct {
	Bot    string `json:"bot"`
	Target string `json:"target"`
	// Running is true while the bot's browser runs, which the bot is
	// operating.
	Running bool `json:"running"`
	// Held is true while the owner has taken the target over.
	Held bool `json:"held"`
	// Watched is true while a watch of this app is open on it.
	Watched bool `json:"watched"`
}

// Activity lists the targets of every bot at this PC that are being
// operated, held or watched. A bot whose screen cannot be read is left
// out and the error says so.
func (s *ScreenService) Activity(ctx context.Context) ([]ScreenActivity, error) {
	ctx, cancel := context.WithTimeout(ctx, screenWait)
	defer cancel()
	bots, err := s.client.Bots(ctx)
	if err != nil {
		return []ScreenActivity{}, err
	}
	s.mu.Lock()
	open := map[[2]string]bool{}
	for _, w := range s.watches {
		open[[2]string{w.bot, w.target}] = true
	}
	s.mu.Unlock()
	active := []ScreenActivity{}
	var failed []error
	for _, bot := range bots {
		targets, err := s.client.ScreenTargets(ctx, bot.Name)
		if err != nil {
			failed = append(failed, err)
			continue
		}
		for _, t := range targets {
			a := ScreenActivity{
				Bot: bot.Name, Target: t.Target,
				Running: t.State == v1alpha1.ScreenRunning, Held: t.Held,
				Watched: open[[2]string{bot.Name, t.Target}],
			}
			if a.Running || a.Held || a.Watched {
				active = append(active, a)
			}
		}
	}
	return active, errors.Join(failed...)
}

// StopAll is the instant stop: it takes over every target a bot is
// operating, which ends the bot's call at once and answers its next
// ones taken-over until the owner hands the target back. A target the
// owner holds already is left as it is.
func (s *ScreenService) StopAll(ctx context.Context) error {
	active, err := s.Activity(ctx)
	failed := []error{err}
	for _, a := range active {
		if !a.Running || a.Held {
			continue
		}
		if err := s.TakeOver(ctx, a.Bot, a.Target); err != nil && !errors.Is(err, place.ErrScreenHeld) {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}
