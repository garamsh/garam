package app

import (
	"context"
	"encoding/base64"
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
	watches map[string]context.CancelFunc
}

// NewScreenService returns the service over client; emit carries the
// watch's events to the page.
func NewScreenService(client *place.Client, emit func(event string, data any)) *ScreenService {
	return &ScreenService{client: client, emit: emit, watches: map[string]context.CancelFunc{}}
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
	s.watches[watch] = cancel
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
	cancel, ok := s.watches[watch]
	delete(s.watches, watch)
	s.mu.Unlock()
	if ok {
		cancel()
	}
}
