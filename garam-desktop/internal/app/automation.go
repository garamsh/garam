package app

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// AutomationService is the owner's scheduled automations.
type AutomationService struct {
	automations automation.Service
}

// NewAutomationService returns the service over automations.
func NewAutomationService(automations automation.Service) *AutomationService {
	return &AutomationService{automations: automations}
}

// Automations lists the automations.
func (s *AutomationService) Automations(ctx context.Context) ([]automation.Automation, error) {
	return s.automations.List(ctx)
}

// CreateAutomation keeps a new automation.
func (s *AutomationService) CreateAutomation(
	ctx context.Context, draft automation.Draft,
) (automation.Automation, error) {
	return s.automations.Create(ctx, draft)
}

// ChangeAutomation makes the automation what draft says.
func (s *AutomationService) ChangeAutomation(
	ctx context.Context, id string, draft automation.Draft,
) (automation.Automation, error) {
	return s.automations.Change(ctx, id, draft)
}

// RemoveAutomation forgets the automation.
func (s *AutomationService) RemoveAutomation(ctx context.Context, id string) error {
	return s.automations.Remove(ctx, id)
}

// fireEvery is how often the due automations are looked for, and
// fireWait how long one pass may take.
const (
	fireEvery = 5 * time.Second
	fireWait  = 30 * time.Second
)

// Scheduler fires the automations while the app runs.
type Scheduler struct {
	automations automation.Service
	sleep       place.Sleep
}

// NewScheduler returns the Scheduler of automations, which paces itself
// by sleep.
func NewScheduler(automations automation.Service, sleep place.Sleep) *Scheduler {
	return &Scheduler{automations: automations, sleep: sleep}
}

// Run fires at once, so what was missed while the app was closed fires,
// and again until ctx ends.
func (s *Scheduler) Run(ctx context.Context, failed func(error)) {
	for ctx.Err() == nil {
		passCtx, cancel := context.WithTimeout(ctx, fireWait)
		err := s.automations.Fire(passCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			failed(err)
		}
		if s.sleep(ctx, fireEvery) != nil {
			return
		}
	}
}
