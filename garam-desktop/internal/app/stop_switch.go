package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// StopSwitches holds the owner's switch over what starts by itself.
// message.Service is it.
type StopSwitches interface {
	StopSwitch(ctx context.Context) (message.StopSwitch, error)
	SetStopSwitch(ctx context.Context, on bool) error
}

// StopSwitchState is the switch as the page draws it.
type StopSwitchState struct {
	// On says nothing starts by itself now.
	On bool `json:"on"`
}

// StopSwitchService is the owner's stop switch as the page reads and
// turns it (ADR-0450 decision 23). The page alone calls it: no bot's
// tool, request from outside or message leads here.
type StopSwitchService struct {
	switches StopSwitches
}

// NewStopSwitchService returns the service over switches.
func NewStopSwitchService(switches StopSwitches) *StopSwitchService {
	return &StopSwitchService{switches: switches}
}

// StopSwitch answers where the switch stands.
func (s *StopSwitchService) StopSwitch(ctx context.Context) (StopSwitchState, error) {
	held, err := s.switches.StopSwitch(ctx)
	return StopSwitchState{On: held.On}, err
}

// SetStopSwitch turns the switch on or off.
func (s *StopSwitchService) SetStopSwitch(ctx context.Context, on bool) error {
	return s.switches.SetStopSwitch(ctx, on)
}
