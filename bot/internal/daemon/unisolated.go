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
	if s.opts.Unisolates == nil || s.opts.UnsandboxedProvider != "" {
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
	uid, held := s.botUIDs[bot.Name]

	return held && s.opts.Unisolates(uid)
}

// ownLoginLocked reports whether the Bot runs on its own login and on no account of the place, and the
// identity it has. s.mu is held.
func (s *service) ownLoginLocked(bot *declaration.Bot) (string, bool) {
	if !s.unisolatedLocked(bot) || !s.usesLoginLocked(bot) {
		return "", false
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
// its goes on with no sandbox, so what a client holds back from such a Bot is held until that run has
// ended. s.mu is held.
func (s *service) saysUnisolatedLocked(bot *declaration.Bot) (bool, time.Time) {
	now := s.unisolatedLocked(bot) || s.runsOpenLocked(bot.Name)
	said := s.said[bot.Name]
	if now != said.Unisolated {
		said = saidIsolation{Unisolated: now, Changed: s.opts.Now().UTC()}
		s.said[bot.Name] = said
		// What is not written now is written with the next change of the place's.
		if err := s.saveLocked(); err != nil {
			s.log.Warn("when a Bot's isolation changed was not kept", "bot", bot.Name, "error", err)
		}
	}

	return now, said.Changed
}

// anyUnisolatedLocked reports whether some Bot of the place says it runs with no sandbox. s.mu is held.
func (s *service) anyUnisolatedLocked() bool {
	return slices.ContainsFunc(slices.Collect(maps.Keys(s.botUIDs)), func(name string) bool {
		bot, ok := s.botLocked(name)

		if !ok {
			return false
		}
		open, _ := s.saysUnisolatedLocked(bot)

		return open
	})
}

// watchIsolationLocked reports a change of each Bot whose entry says another isolation than when it was
// last looked at, which nothing else does, and of the place with it. s.mu is held.
func (s *service) watchIsolationLocked() {
	open := map[string]bool{}
	for name := range s.botUIDs {
		if bot, ok := s.botLocked(name); ok {
			if unisolated, _ := s.saysUnisolatedLocked(bot); unisolated {
				open[name] = true
			}
		}
	}
	if maps.Equal(open, s.unisolated) {
		return
	}
	for name := range s.botUIDs {
		if open[name] != s.unisolated[name] {
			s.changed(v1alpha1.ChangeObject, v1alpha1.KindBot+"/"+name)
		}
	}
	s.unisolated = open
	s.changed(v1alpha1.ChangePlace, v1alpha1.ChangePlace)
}

// OpenRuns is a provider that knows whether a run of a Bot's goes on with no sandbox.
type OpenRuns interface {
	RunsOpen(uid string) bool
}

// runsOpenLocked reports whether a run of the Bot's goes on with no sandbox, which it does for a moment
// after its isolation is turned on again. s.mu is held.
func (s *service) runsOpenLocked(name string) bool {
	uid, held := s.botUIDs[name]

	return held && slices.ContainsFunc(s.openRuns, func(p OpenRuns) bool { return p.RunsOpen(uid) })
}

// SetOpenRuns names the providers asked whether a run goes on with no sandbox.
func (s *service) SetOpenRuns(providers []OpenRuns) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.openRuns = slices.Clone(providers)
}
