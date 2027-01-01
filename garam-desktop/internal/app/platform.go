package app

import (
	"context"
	"errors"
	"sync"
)

// NoBots says why this PC runs no bot of its own.
type NoBots string

// The reasons a PC runs no bot.
const (
	// NoBotsNotYet is a system the app does not run bots on yet.
	NoBotsNotYet NoBots = "notYet"
)

// Platform is what the page is told of the system it runs on, so that it
// guesses neither from the browser.
type Platform struct {
	// OS is "linux", "darwin" or "windows".
	OS string `json:"os"`
	// BotsHere says whether this PC runs bots of its own.
	BotsHere bool `json:"botsHere"`
	// NoBots is why it runs none, and empty where it does.
	NoBots NoBots `json:"noBots"`
}

// PlatformOf is the Platform of the system goos names: Linux alone runs
// bots (ADR-0477).
func PlatformOf(goos string) Platform {
	if goos == "linux" {
		return Platform{OS: goos, BotsHere: true}
	}
	return Platform{OS: goos, NoBots: NoBotsNotYet}
}

// PlatformChanged is the event that has the page read its Platform
// again.
const PlatformChanged = "platform:changed"

// PlatformService tells the page its Platform.
type PlatformService struct {
	mu       sync.Mutex
	platform Platform
}

// NewPlatformService answers the service that says platform.
func NewPlatformService(platform Platform) *PlatformService {
	return &PlatformService{platform: platform}
}

// Platform answers the system the app runs on.
func (s *PlatformService) Platform(context.Context) Platform {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.platform
}

// SetBotsHere says that this PC came to run bots, or runs none any more,
// as a Mac does with garam's Linux (ADR-0477).
//
//wails:ignore
func (s *PlatformService) SetBotsHere(here bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.platform.BotsHere, s.platform.NoBots = here, ""
	if !here {
		s.platform.NoBots = NoBotsNotYet
	}
}

// NoRunner is the Runner where this PC runs no bot: every program the
// app runs for a daemon of its own, systemctl and pkexec among them, is
// refused unrun.
type NoRunner struct{}

// Run implements Runner.
func (NoRunner) Run(context.Context, string, ...string) ([]byte, error) {
	return nil, errors.New("this computer runs no bot, so nothing is run for one")
}
