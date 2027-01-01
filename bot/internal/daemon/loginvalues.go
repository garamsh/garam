package daemon

import (
	"errors"
	"maps"
	"slices"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// usesLoginLocked reports whether the Bot runs on a login: it declares no model key, and the place lists
// none for it. A Bot whose keys cannot be read waits for them, and so for no sign-in, and one whose
// workspace is another provider's has its login there. s.mu is held.
func (s *service) usesLoginLocked(bot *declaration.Bot) bool {
	if s.worksElsewhere(s.providerLocked(bot)) {
		return false
	}
	agent := bot.Spec.Agent
	if agent.Auth != "" || s.modelKeys == "" {
		return agent.Auth != declaration.AuthAPIKey
	}
	_, key, err := modelKeyOf(s.modelKeys, bot.Name, agent.Harness, agent.Model)

	return err == nil && !key
}

// runsOnModelKeyLocked reports whether it is known that the Bot runs on a model key and on no login: the
// place lists one for it, its workspace is where the keys are put in, and was last asked for with the key. A
// Bot given a key goes on with the login its workspace has until the workspace is asked for again, so it is
// not on the key before that, nor before its workspace is first asked for since the daemon started. s.mu is
// held.
func (s *service) runsOnModelKeyLocked(bot *declaration.Bot) bool {
	if s.modelKeys == "" || !s.onKey[bot.Name] || s.worksElsewhere(s.providerLocked(bot)) {
		return false
	}
	agent := bot.Spec.Agent
	_, key, err := modelKeyOf(s.modelKeys, bot.Name, agent.Harness, agent.Model)

	return err == nil && key
}

// waitsForEngineLocked reports whether the Bot waits for its engine, which has not said for long whose the
// login of the account it would run on is. s.mu is held.
func (s *service) waitsForEngineLocked(bot *declaration.Bot) bool {
	harness := bot.Spec.Agent.Harness
	if s.guard == nil || !s.accountEngine(harness) || !s.usesLoginLocked(bot) || s.goesOnLocked(bot) {
		return false
	}
	choice, err := s.accountChoiceLocked(bot)

	return err == nil && choice.ID != "" && s.guard.Slow(harness, choice.ID)
}

// waitReasonLocked is the reason of MSG-12 a waiting message of the Bot's has, empty for none. s.mu is held.
func (s *service) waitReasonLocked(bot *declaration.Bot) string {
	agent := bot.Spec.Agent
	confined := s.confinedReasonLocked(bot)
	if s.stops[bot.Name] != stopDone && s.refusedLocked(bot) {
		return v1alpha1.ReasonIsolationRefused
	}
	if s.stops[bot.Name] != stopDone && confined != "" && !confinedPasses(confined) {
		return confined
	}
	if s.stops[bot.Name] != stopDone && s.lacksOwnLoginLocked(bot) || s.signInWaitLocked(bot) != "" {
		return v1alpha1.ReasonSignInNeeded
	}
	provider := s.providerLocked(bot)
	if s.stops[bot.Name] == stopDone || s.worksElsewhere(provider) {
		return ""
	}
	if s.waitsForEngineLocked(bot) || confined != "" {
		return v1alpha1.ReasonEngineUnanswered
	}
	if s.usesLoginLocked(bot) && !s.goesOnLocked(bot) && s.restsLocked(bot.Name) {
		return v1alpha1.ReasonUsageLimit
	}
	loginless := s.loginless && provider != "" || s.moves != nil && hostworkspace.Profiles[agent.Harness].KeyOnly()
	loginless = loginless && needsLogin(agent.Harness, agent.Model, agent.Auth == declaration.AuthSubscription)
	if s.modelKeys == "" || agent.Auth == declaration.AuthSubscription {
		if loginless {
			return v1alpha1.ReasonNoModelKey
		}
		return ""
	}
	_, key, err := modelKeyOf(s.modelKeys, bot.Name, agent.Harness, agent.Model)
	var wait keyWait
	if errors.As(err, &wait) {
		return string(wait)
	}
	if err == nil && !key && (loginless || agent.Auth == declaration.AuthAPIKey) {
		return v1alpha1.ReasonNoModelKey
	}

	return ""
}

// SetLoginless implements Service.
func (s *service) SetLoginless(p *WorkspaceProvider) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loginProvider, s.loginless, s.modelKeys = p.Name, true, p.EgressGateway
}

// providerLocked is the provider of the Bot's workspace, and empty where the place cannot tell it.
// s.mu is held.
func (s *service) providerLocked(bot *declaration.Bot) string {
	if len(bot.Spec.Workspaces) == 0 {
		return ""
	}
	home, _ := s.homeLocked(bot, bot.Spec.Workspaces[0])

	return home.Provider
}

// worksElsewhere reports whether the provider is another than the one whose workspaces the place's logins
// and model keys are for, such as the container one, whose Bots sign in inside their workspaces.
func (s *service) worksElsewhere(provider string) bool {
	return provider != "" && s.loginProvider != "" && provider != s.loginProvider
}

// signInWaitLocked is the account whose sign-in the Bot waits for (ACCT-6), and empty where it waits for
// none: it goes on at a good account, is stopped, runs on no login, or waits for a rest to end or for the
// engine to say whose the login is, which the daemon asks again by itself. s.mu is held.
func (s *service) signInWaitLocked(bot *declaration.Bot) string {
	harness := bot.Spec.Agent.Harness
	if s.guard == nil || !s.accountEngine(harness) || s.stops[bot.Name] == stopDone || !s.usesLoginLocked(bot) || s.goesOnLocked(bot) {
		return ""
	}
	choice, err := s.accountChoiceLocked(bot)
	switch {
	case err != nil, choice.ResumesAt != nil, choice.ID != "":
		return ""
	}
	order, err := s.opts.Accounts.Ordered(harness, s.wantedLocked(bot), taskModel(bot))
	if err != nil {
		return ""
	}
	if held := s.heldBackLocked(bot, order); held != "" {
		return held
	}
	if i := slices.IndexFunc(order, func(a accounts.Account) bool { return a.State == accounts.StateExpired }); i >= 0 {
		return order[i].ID
	}

	return ""
}

// waitingBots are the Bots that wait for a sign-in to each account of the harness, sorted.
func (s *service) waitingBots(harness string) map[string][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	waiting := map[string][]string{}
	for _, o := range s.objects {
		bot, ok := o.value.(*declaration.Bot)
		if !ok || bot.Spec.Agent.Harness != harness {
			continue
		}
		if account := s.signInWaitLocked(bot); account != "" {
			waiting[account] = append(waiting[account], bot.Name)
		}
	}
	for _, bots := range waiting {
		slices.Sort(bots)
	}

	return waiting
}

// signInOf is what the person is asked about the account's login (ACCT-6), nothing at a place that keeps
// no login folders.
func (s *service) signInOf(harness string, a accounts.Account) string {
	s.mu.Lock()
	guard := s.guard
	s.mu.Unlock()
	switch {
	case guard == nil:
		return ""
	case a.State == accounts.StateExpired:
		return v1alpha1.SignInNeeded
	case guard.Doubted(harness, a.ID):
		return v1alpha1.SignInMayBeNeeded
	default:
		return ""
	}
}

func (s *service) LoginChanges(harness string) ([]v1alpha1.LoginChange, error) {
	if _, err := s.accountsOf(harness); err != nil {
		return nil, err
	}
	s.mu.Lock()
	guard := s.guard
	s.mu.Unlock()
	out := []v1alpha1.LoginChange{}
	if guard == nil {
		return out, nil
	}
	for _, c := range guard.Changes() {
		if c.Harness != harness {
			continue
		}
		view := v1alpha1.LoginChange{Account: c.Account, Change: string(c.Kind), At: c.At, Bots: c.Bots}
		if !c.Since.IsZero() {
			view.Since = &c.Since
		}
		out = append(out, view)
	}

	return out, nil
}

func (s *service) LeftRecords(harness string) ([]v1alpha1.LeftRecords, error) {
	if _, err := s.accountsOf(harness); err != nil {
		return nil, err
	}
	s.mu.Lock()
	moves := s.moves
	s.mu.Unlock()
	out := []v1alpha1.LeftRecords{}
	if moves == nil {
		return out, nil
	}
	kept := moves.Kept(harness)
	for _, folder := range slices.Sorted(maps.Keys(kept)) {
		k := kept[folder]
		out = append(out, v1alpha1.LeftRecords{
			Folder: folder, Account: k.Account, Unknown: k.Unknown, Unread: k.Unread,
			LeftBehind: k.LeftBehind, EngineNotes: k.Notes, NotCopied: k.NotCopied,
		})
	}

	return out, nil
}
