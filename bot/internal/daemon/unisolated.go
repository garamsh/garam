package daemon

import (
	"maps"
	"slices"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// identifyLocked is the Bot's identity, given here where it has none yet, and kept. s.mu is held.
func (s *service) identifyLocked(name string, bot *declaration.Bot) (string, error) {
	if uid, held := s.botUIDs[name]; held {
		return uid, nil
	}
	uid := newUUID()
	s.botUIDs[name] = uid
	if bot.Spec.Agent.Confined {
		s.botConfined[name] = true
	}
	if err := s.saveLocked(); err != nil {
		s.forgetUIDLocked(name)
		return "", err
	}

	return uid, nil
}

// unisolatedLocked reports whether the Bot's workspace runs with no sandbox of its own (garam ADR-0451):
// its owner turned its isolation off, and it is none of what runs isolated whatever is asked. s.mu is held.
func (s *service) unisolatedLocked(bot *declaration.Bot) bool {
	if !s.unisolatableLocked(bot) {
		return false
	}
	// A chat goes by the one entry that names the Bot it works for.
	if isChat(bot) {
		lead, held := s.sharedLocked(bot)

		return held && s.unisolatedLocked(lead)
	}
	uid, held := s.botUIDs[bot.Name]

	return held && s.opts.Unisolates(uid)
}

// keptOffLocked reports whether the choice to turn the Bot's isolation off is kept, whether or not it
// takes effect. s.mu is held.
func (s *service) keptOffLocked(bot *declaration.Bot) bool {
	if isChat(bot) {
		lead, held := s.sharedLocked(bot)

		return held && s.keptOffLocked(lead)
	}
	uid, held := s.botUIDs[bot.Name]

	return held && s.opts.Unisolates != nil && s.opts.Unisolates(uid)
}

// unisolatableLocked reports whether the Bot would run with no sandbox of its own where its owner turned
// its isolation off. s.mu is held.
func (s *service) unisolatableLocked(bot *declaration.Bot) bool {
	return !s.opts.IsolationRefused && s.mayUnisolateLocked(bot)
}

// refusedLocked reports whether the Bot does not work because its owner turned its isolation off at a
// place that now takes that of no Bot. s.mu is held.
func (s *service) refusedLocked(bot *declaration.Bot) bool {
	return s.opts.IsolationRefused && s.mayUnisolateLocked(bot) && s.keptOffLocked(bot)
}

// mayUnisolateLocked reports whether the Bot is one that a place which turns isolation off would run with
// none. s.mu is held.
func (s *service) mayUnisolateLocked(bot *declaration.Bot) bool {
	if s.opts.Unisolates == nil {
		return false
	}
	// One that requires a sandbox, a confined one among them, is isolated (decision 7). So is one whose
	// engine is not known to take a login folder of its own by a setting that changes nothing else.
	if sandboxRequired(bot) || bot.Spec.Agent.Harness != hostworkspace.ClaudeHarness || s.providerOfLocked(bot) != s.opts.HostProvider {
		return false
	}
	// A Bot that runs on a login runs on one of its own (decision 9), so where the place keeps no accounts
	// it is isolated: the login it would run on is one that Bots in a sandbox write too.
	if bot.Spec.Agent.Auth != declaration.AuthAPIKey && !s.accountEngine(bot.Spec.Agent.Harness) {
		return false
	}

	return true
}

// ownLoginLocked reports whether the Bot runs on a Bot's own login and on no account of the place, and the
// identity that login is of: the Bot's own, and for a chat that of the Bot it works for. s.mu is held.
func (s *service) ownLoginLocked(bot *declaration.Bot) (string, bool) {
	if !s.unisolatedLocked(bot) || !s.usesLoginLocked(bot) {
		return "", false
	}

	if lead, held := s.sharedLocked(bot); held {
		return s.botUIDs[lead.Name], true
	}

	return s.botUIDs[bot.Name], true
}

// lacksOwnLoginLocked reports whether the Bot runs on its own login and the person has signed none in for
// it. s.mu is held.
func (s *service) lacksOwnLoginLocked(bot *declaration.Bot) bool {
	uid, own := s.ownLoginLocked(bot)
	if !own {
		return false
	}
	list, err := s.opts.Accounts.Own(bot.Spec.Agent.Harness, accounts.OwnLogin(uid))

	return err == nil && len(list) == 0
}

// Unisolated reports whether the Bot of the identity uid runs with no sandbox.
func (s *service) Unisolated(uid string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, held := range s.botUIDs {
		if held == uid {
			bot, ok := s.botLocked(name)

			return ok && s.unisolatedLocked(bot)
		}
	}

	return false
}

// saidIsolation is what the daemon last said of a Bot's isolation, kept so that a restart says the same.
type saidIsolation struct {
	Unisolated bool      `json:"unisolated"`
	Changed    time.Time `json:"changed"`
}

// saysUnisolatedLocked is what a Bot's entry says of its isolation, and when that last changed, zero
// where it never did (OBJ-12). It says unisolated while the owner's choice has the Bot so or a run of
// its may go on with no sandbox, so what a client holds back from such a Bot is held until that run has
// ended.  s.mu is held.
func (s *service) saysUnisolatedLocked(bot *declaration.Bot) (bool, time.Time) {
	now := s.unisolatedLocked(bot) || s.runsOpenLocked(bot.Name)
	// Until the runs can be asked about, none is taken to have ended.
	if !s.runsKnownLocked() {
		now = now || s.said[bot.Name].Unisolated
	}

	return now, s.sayLocked(bot.Name, now)
}

// sayLocked notes that the Bot is said to be unisolated or not, keeps when that changed, and answers when
// it last did. s.mu is held.
func (s *service) sayLocked(name string, unisolated bool) time.Time {
	said := s.said[name]
	if unisolated != said.Unisolated {
		s.changeSaidLocked(name, unisolated)
		// What is not written now is written again at the next look at the Bots' isolation.
		if err := s.saveLocked(); err != nil {
			s.log.Warn("when a Bot's isolation changed was not kept", "bot", name, "error", err)
		}
	}

	return s.said[name].Changed
}

// changeSaidLocked moves what is said of the Bot to unisolated, at a time later than the one before even
// where the clock was set back. s.mu is held.
func (s *service) changeSaidLocked(name string, unisolated bool) {
	at := s.opts.Now().UTC()
	if before := s.said[name].Changed; !at.After(before) {
		at = before.Add(time.Nanosecond)
	}
	s.said[name] = saidIsolation{Unisolated: unisolated, Changed: at}
	s.saidUnkept = true
}

// developerModeChangedLocked counts the end of an earlier release's developer mode as a change of every
// Bot's isolation: what a client held for a Bot before may no longer be held back from it. s.mu is held.
func (s *service) developerModeChangedLocked() {
	for name := range s.botUIDs {
		s.changeSaidLocked(name, false)
	}
}

// anyUnisolatedLocked reports whether some Bot of the place says it runs with no sandbox, or a run of
// anyone's may go on with none, a Bot's the place holds no more among them. s.mu is held.
func (s *service) anyUnisolatedLocked() bool {
	if s.anyRunOpenLocked() {
		return true
	}

	return slices.ContainsFunc(slices.Collect(maps.Keys(s.botUIDs)), func(name string) bool {
		bot, ok := s.botLocked(name)

		if !ok {
			return false
		}
		open, _ := s.saysUnisolatedLocked(bot)

		return open
	})
}

// watchIsolationLocked reports a change of each Bot whose entry says another isolation, or another time of
// its last change, than when it was last looked at, which nothing else does, and of the place with it.
// s.mu is held.
func (s *service) watchIsolationLocked() {
	seen := map[string]saidIsolation{}
	for name := range s.botUIDs {
		if bot, ok := s.botLocked(name); ok {
			s.saysUnisolatedLocked(bot)
			if said, held := s.said[name]; held {
				seen[name] = said
			}
		}
	}
	if s.saidUnkept {
		if err := s.saveLocked(); err != nil {
			s.log.Debug("when a Bot's isolation changed is not kept yet", "error", err)
		}
	}
	open := s.anyUnisolatedLocked()
	same := maps.EqualFunc(seen, s.seenIsolation, func(a, b saidIsolation) bool {
		return a.Unisolated == b.Unisolated && a.Changed.Equal(b.Changed)
	})
	if same && open == s.seenOpen {
		return
	}
	for name := range s.botUIDs {
		if !seen[name].Changed.Equal(s.seenIsolation[name].Changed) {
			s.changed(v1alpha1.ChangeObject, v1alpha1.KindBot+"/"+name)
		}
	}
	s.seenIsolation, s.seenOpen = seen, open
	s.changed(v1alpha1.ChangePlace, v1alpha1.ChangePlace)
}

// OpenRuns is a provider that knows whether a run goes on with no sandbox, or may for all it knows.
type OpenRuns interface {
	// RunsOpen is asked of a run of the Bot of identity uid.
	RunsOpen(uid string) bool
	// AnyRunsOpen is asked of a run of anyone's.
	AnyRunsOpen() bool
}

// runsKnownLocked reports whether the runs that go on can be asked about. s.mu is held.
func (s *service) runsKnownLocked() bool { return !s.opts.OpenRunsNamedLater || s.openRunsNamed }

// runsOpenLocked reports whether a run of the Bot's goes on with no sandbox, which it does for a moment
// after its isolation is turned on again. A chat's runs are among those of the Bot it works for, whose
// identity the providers know them by. s.mu is held.
func (s *service) runsOpenLocked(name string) bool {
	uid, held := s.botUIDs[name]
	if bot, ok := s.botLocked(name); ok && s.unisolatableLocked(bot) {
		if lead, shares := s.sharedLocked(bot); shares {
			uid, held = s.botUIDs[lead.Name]
		}
	}

	return held && slices.ContainsFunc(s.openRuns, func(p OpenRuns) bool { return p.RunsOpen(uid) })
}

// anyRunOpenLocked reports whether a run of anyone's goes on with no sandbox, s.mu is held.
func (s *service) anyRunOpenLocked() bool {
	return slices.ContainsFunc(s.openRuns, OpenRuns.AnyRunsOpen)
}

// SetOpenRuns names the providers asked whether a run goes on with no sandbox.
func (s *service) SetOpenRuns(providers []OpenRuns) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.openRuns = slices.Clone(providers)
	s.openRunsNamed = true
}
