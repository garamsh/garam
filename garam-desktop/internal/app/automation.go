package app

import (
	"context"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// AutomationService is the owner's automations, the resource the page
// creates, reads, changes and removes (ADR-0320).
type AutomationService struct {
	automations automation.Service
	folder      string
}

// NewAutomationService returns the service over automations, kept as
// files in folder.
func NewAutomationService(automations automation.Service, folder string) *AutomationService {
	return &AutomationService{automations: automations, folder: folder}
}

// Automations lists the automations.
func (s *AutomationService) Automations(ctx context.Context) ([]automation.Resource, error) {
	return s.automations.List(ctx)
}

// Automation answers one automation.
func (s *AutomationService) Automation(ctx context.Context, id string) (automation.Resource, error) {
	return s.automations.Get(ctx, id)
}

// AutomationFolder is the folder the automations are kept in, each the
// markdown file <id>.md.
func (s *AutomationService) AutomationFolder() string {
	return s.folder
}

// CreateAutomation keeps a new automation.
func (s *AutomationService) CreateAutomation(
	ctx context.Context, draft automation.Draft,
) (automation.Resource, error) {
	return s.automations.Create(ctx, draft)
}

// ChangeAutomation makes the automation what draft says.
func (s *AutomationService) ChangeAutomation(
	ctx context.Context, id string, draft automation.Draft,
) (automation.Resource, error) {
	return s.automations.Change(ctx, id, draft)
}

// RemoveAutomation forgets the automation.
func (s *AutomationService) RemoveAutomation(ctx context.Context, id string) error {
	return s.automations.Remove(ctx, id)
}

// HookAutomation makes the webhook of an automation and answers its
// address, with the secret of a new one.
func (s *AutomationService) HookAutomation(ctx context.Context, id string) (automation.Hooked, error) {
	return s.automations.Hook(ctx, id)
}

// ReplaceAutomationSecret answers a new secret for an automation's
// webhook.
func (s *AutomationService) ReplaceAutomationSecret(ctx context.Context, id string) (string, error) {
	return s.automations.ReplaceSecret(ctx, id)
}

// RequestBarrier is why a request from outside cannot start an
// automation of a bot. The page words each one, so that a reason added
// here does not build until it has its words.
type RequestBarrier string

// The reasons this PC's core and its daemon give. The daemon may give
// one not listed, which the page says no more of.
const (
	BarrierSignedOut         RequestBarrier = automation.ReasonSignedOut
	BarrierOrganization      RequestBarrier = automation.ReasonOrganization
	BarrierSubscription      RequestBarrier = automation.ReasonSubscription
	BarrierUnisolated        RequestBarrier = automation.ReasonUnisolated
	BarrierDeveloperMode     RequestBarrier = automation.ReasonDeveloperMode
	BarrierChecking          RequestBarrier = automation.ReasonChecking
	BarrierDaemonOlder       RequestBarrier = RequestBarrier(errand.ReasonDaemonOlder)
	BarrierPaused            RequestBarrier = RequestBarrier(errand.ReasonPaused)
	BarrierWorkspace         RequestBarrier = RequestBarrier(errand.ReasonWorkspace)
	BarrierKeyGiven          RequestBarrier = RequestBarrier(errand.ReasonKeyGiven)
	BarrierKeyLimit          RequestBarrier = RequestBarrier(errand.ReasonKeyLimit)
	BarrierEngineUnanswered  RequestBarrier = RequestBarrier(errand.ReasonUnanswered)
	BarrierEngineNotConfined RequestBarrier = v1alpha1.ReasonEngineNotConfined
	BarrierEngineManaged     RequestBarrier = v1alpha1.ReasonEngineManaged
	BarrierPlanNotPersonal   RequestBarrier = v1alpha1.ReasonPlanNotPersonal
	BarrierSignInNeeded      RequestBarrier = v1alpha1.ReasonSignInNeeded
)

// AutomationUnusable is why a request from outside cannot start an
// automation of bot, empty where one can.
func (s *AutomationService) AutomationUnusable(ctx context.Context, bot string) (RequestBarrier, error) {
	reason, err := s.automations.Unusable(ctx, bot)
	return RequestBarrier(reason), err
}

// fireEvery is how often the due automations are looked for, and
// fireWait how long one pass may take.
const (
	fireEvery = 5 * time.Second
	fireWait  = 30 * time.Second
)

// Scheduler fires the automations on their schedules while the app
// runs.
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
// and again until ctx ends. GitHub is read in its own loop.
func (s *Scheduler) Run(ctx context.Context, failed func(error)) {
	var github sync.WaitGroup
	defer github.Wait()
	github.Go(func() { s.every(ctx, s.automations.FireGitHub, failed) })
	s.every(ctx, s.automations.Fire, failed)
}

// every makes a pass of fire, and another fireEvery after it ends, until
// ctx ends.
func (s *Scheduler) every(ctx context.Context, fire func(context.Context) error, failed func(error)) {
	for ctx.Err() == nil {
		passCtx, cancel := context.WithTimeout(ctx, fireWait)
		err := fire(passCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			failed(err)
		}
		if s.sleep(ctx, fireEvery) != nil {
			return
		}
	}
}
