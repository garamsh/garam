package daemon

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// confinedMessages are the reasons a confined Bot does no work for, in words of the Bot's condition.
var confinedMessages = map[string]string{
	v1alpha1.ReasonPlanNotPersonal:   "a confined bot runs on a personal plan's login or a model key alone, and the accounts it may use have none",
	v1alpha1.ReasonEngineManaged:     "this PC holds settings of the engine from its administrator, which a confined bot cannot be kept from",
	v1alpha1.ReasonEngineNotConfined: "the engine as it is installed here, or the place its workspace runs at, is not known to keep a bot confined",
	v1alpha1.ReasonSignInNeeded:      needsSignIn,
	v1alpha1.ReasonEngineUnanswered:  "it is yet to be seen whose plan the login is of, or whether the engine keeps a bot confined",
}

// errConfinedOtherwise is a Bot declared with another confinement than the workspaces of its name were made with.
var errConfinedOtherwise = errors.New("whether a bot is confined does not change, and the workspaces of this one were made for the other: make another bot")

// madeOtherwiseLocked refuses an object that declares a Bot whose workspaces were made for it confined, where it
// is not now, or the other way round (CONF-1), or for one that works for another where it works for none, or
// the other way round (WORK-1). What they hold from before would run in it. It is asked where the place holds
// no object to compare with, as after a start. s.mu is held.
func (s *service) madeOtherwiseLocked(o *object) error {
	bot, ok := o.value.(*declaration.Bot)
	if !ok {
		return nil
	}
	_, held := s.botUIDs[o.name]
	worked := s.worksFor[o.name] != ""
	switch {
	case held && bot.Spec.Agent.Confined != s.botConfined[o.name]:
		return errConfinedOtherwise
	case worked && !worksForAnother(o), held && !worked && worksForAnother(o):
		return errWorksForOtherwise
	}

	return nil
}

// BotUID is the identity the Bot name holds, which it keeps while stopped.
func (s *service) BotUID(name string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	uid, held := s.botUIDs[name]
	return uid, held
}

// Identities is the identity of each Bot the place holds one for, by name.
func (s *service) Identities() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.botUIDs)
}

// DeclaredBot is what a held Bot's home is found by, whether or not anything may run it: a worker's
// files are carried while it is stopped.
func (s *service) DeclaredBot(name string) (AccessBot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	bot, ok := s.botLocked(name)
	if !ok {
		return AccessBot{}, fmt.Errorf("%w: no object %s/%s", ErrNotFound, v1alpha1.KindBot, name)
	}
	uid, err := s.identifyLocked(name, bot)

	return AccessBot{UID: uid, Attachments: slices.Clone(bot.Spec.Workspaces), Egress: len(bot.Spec.Permissions.Egress) > 0}, err
}

// StoppedBot is what a stopped Bot's workspaces are found by, which AccessBot answers none of: its
// identity, empty where it was given none and so has no workspace, its engine and what it attaches.
func (s *service) StoppedBot(name string) (AccessBot, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	bot, ok := s.botLocked(name)
	if !ok || s.assignedLocked(name) {
		return AccessBot{}, false
	}

	return AccessBot{UID: s.botUIDs[name], Harness: bot.Spec.Agent.Harness, Attachments: slices.Clone(bot.Spec.Workspaces)}, true
}

// forgetUIDLocked drops the identity of a Bot, so one made under its name has new workspaces. s.mu is held.
func (s *service) forgetUIDLocked(name string) {
	delete(s.botUIDs, name)
	delete(s.botConfined, name)
	delete(s.said, name)
	delete(s.withheld, name)
	delete(s.worksFor, name)
	delete(s.homes, v1alpha1.KindBot+"/"+name)
}

// wantedLocked are the accounts the Bot may run on, as accounts.Store takes them: its own login alone for
// one that runs unisolated on a login (garam ADR-0451 decision 9), else the list it declares, and for a confined Bot those of it on a personal plan (OBJ-11). Where none is, it keeps its list and
// confinedWaitLocked holds it. s.mu is held.
func (s *service) wantedLocked(bot *declaration.Bot) []string {
	agent := bot.Spec.Agent
	if uid, own := s.ownLoginLocked(bot); own {
		return accounts.OwnLogin(uid)
	}
	if !agent.Confined || s.guard == nil {
		return agent.Accounts
	}
	own, err := s.opts.Accounts.Own(agent.Harness, agent.Accounts)
	if err != nil {
		return agent.Accounts
	}
	var personal []string
	for _, a := range own {
		if s.planLocked(agent.Harness, a) == LoginPersonal {
			personal = append(personal, a.ID)
		}
	}
	if len(personal) == 0 {
		return agent.Accounts
	}

	return personal
}

// planLocked is the plan of the account's login, and LoginShared of one that is no login: with a key the
// person gave it, the engine takes the settings of the key's organization. s.mu is held.
func (s *service) planLocked(harness string, a accounts.Account) LoginPlan {
	if a.Kind != accounts.KindSubscription {
		return LoginShared
	}

	return s.guard.plan(harness, a.ID)
}

// confinedWaitLocked is why the Bot, were it confined, would do no work, of the accounts given: those it may
// use, or the one it is about to run on. It is empty where it would. s.mu is held.
func (s *service) confinedWaitLocked(bot *declaration.Bot, of func(accounts.Account) bool) string {
	harness := bot.Spec.Agent.Harness
	switch {
	case harness != hostworkspace.ClaudeHarness, s.guard == nil, s.worksElsewhere(s.providerLocked(bot)):
		return v1alpha1.ReasonEngineNotConfined
	case s.engineManaged(harness):
		return v1alpha1.ReasonEngineManaged
	}
	if why := s.guard.confines(harness); why != "" {
		return why
	}
	if !s.usesLoginLocked(bot) {
		// The place's gateway puts its key in, and the engine asks for no settings through it.
		return ""
	}
	own, err := s.opts.Accounts.Own(harness, bot.Spec.Agent.Accounts)
	if err != nil {
		return v1alpha1.ReasonEngineUnanswered
	}
	reason := v1alpha1.ReasonPlanNotPersonal
	if !slices.ContainsFunc(own, func(a accounts.Account) bool { return of(a) && s.planLocked(harness, a) != loginUnknown }) {
		reason = v1alpha1.ReasonSignInNeeded
	}
	for _, a := range own {
		if !of(a) {
			continue
		}
		switch s.planLocked(harness, a) {
		case LoginPersonal:
			return ""
		case loginUnasked:
			reason = v1alpha1.ReasonEngineUnanswered
			s.guard.look(harness, a.ID)
		}
	}

	return reason
}

func (s *service) engineManaged(harness string) bool {
	if s.opts.EngineManaged != nil {
		return s.opts.EngineManaged(harness)
	}

	return hostworkspace.EngineManaged(harness)
}

func anyAccount(accounts.Account) bool { return true }

// confinedReasonLocked is why the confined Bot does no work, empty where it may or is not confined. s.mu is held.
func (s *service) confinedReasonLocked(bot *declaration.Bot) string {
	if !bot.Spec.Agent.Confined {
		return ""
	}

	return s.confinedWaitLocked(bot, anyAccount)
}

// confinableLocked is why a confined Bot with this one's engine, accounts and keys would do no work in the
// place's own sandbox (OBJ-11). s.mu is held.
func (s *service) confinableLocked(bot *declaration.Bot) string {
	like := bot.DeepCopy()
	like.Spec.Agent.Confined, like.Spec.Workspaces = true, nil

	return s.confinedWaitLocked(like, anyAccount)
}

// confinedWaits answers why the Bot does no work on the account, empty where it may: it is asked before
// each piece of work, of the account the work is to run on. passes is confinedPasses of the reason.
func (s *service) confinedWaits(ctx context.Context, name, account string) (why string, passes bool) {
	s.mu.Lock()
	bot, ok := s.botLocked(name)
	if !ok || !bot.Spec.Agent.Confined {
		s.mu.Unlock()
		return "", false
	}
	reason, guard := s.confinedWaitLocked(bot, func(a accounts.Account) bool { return a.ID == account }), s.guard
	s.mu.Unlock()
	if reason == "" {
		reason = guard.confinesNow(ctx, bot.Spec.Agent.Harness)
	}

	return confinedMessages[reason], confinedPasses(reason)
}

// confinedByNowLocked reports whether the Bot is confined and nothing keeps it from work for that. s.mu is held.
func (s *service) confinedByNowLocked(name string) bool {
	bot, ok := s.botLocked(name)

	return ok && bot.Spec.Agent.Confined && s.confinedReasonLocked(bot) == ""
}

// confinedPasses reports whether a reason of confinedWaitLocked is one that any Bot of a login may wait for,
// and that is said as it is of another Bot.
func confinedPasses(reason string) bool {
	return reason == v1alpha1.ReasonEngineUnanswered || reason == v1alpha1.ReasonSignInNeeded
}
