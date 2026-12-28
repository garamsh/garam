package hostworkspace

import (
	"errors"
	"maps"
	"slices"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// LabelUnisolated is the label of a workspace of a Bot whose owner turned its isolation off at this PC
// (garam ADR-0451). It asks for a run with no sandbox, which it has only while Config.Unisolates says
// so of the Bot its LabelBotUID names: the label alone, which a workspace's record keeps, opens nothing.
const LabelUnisolated = "bot.garam.sh/unisolated"

// errIsolated is a workspace made with no sandbox whose Bot's isolation is on again.
var errIsolated = errors.New("the bot's isolation is on: this workspace is made again with a sandbox before it runs")

// asksOpen reports whether spec was made to run with no sandbox.
func asksOpen(spec v1alpha1.Spec) bool { return spec.Labels[LabelUnisolated] != "" }

// errOwnLogin is a workspace whose LabelAccount names the own login of a Bot whose run it is not.
var errOwnLogin = errors.New("the account is one bot's own login, which only its unisolated run has")

// opened reports whether spec is one Bot's run with no sandbox that the PC still allows. One that names an
// engine account is not, unless the account is that Bot's own login: the login folder of any other is one
// that workspaces in a sandbox write too.
func (p *Provider) opened(spec v1alpha1.Spec) bool {
	if !asksOpen(spec) || p.cfg.Unisolates == nil || !p.cfg.Unisolates(spec.Labels[LabelBotUID]) {
		return false
	}
	account := spec.Labels[LabelAccount]

	return account == "" || p.ownerOf(harnessOf(spec), account) == spec.Labels[LabelBotUID] && spec.Labels[LabelBotUID] != ""
}

// ownerOf is the identity of the Bot whose own login the account is, empty for one of the place.
func (p *Provider) ownerOf(harness, account string) string {
	if p.cfg.AccountOwner == nil {
		return ""
	}

	return p.cfg.AccountOwner(harness, account)
}

// personHomeVariable names to an adapter the person's HOME, which it gives its harness in place of its own,
// with the engine kept to its own configuration folder. The adapters spell it for themselves.
const personHomeVariable = "GARAM_BOT_PERSON_HOME"

// SessionNames are the variables that lead to the services of a person's own session: all that a run of a
// Bot whose isolation is off has of that session.
var SessionNames = []string{"DBUS_SESSION_BUS_ADDRESS", "SSH_AUTH_SOCK", "XDG_RUNTIME_DIR", "DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY"}

// givePerson makes s's environment hold the person's HOME and session, as they are now. What the place or
// a spec set of those names is taken out first, so that a name the person has not is unset.
func (p *Provider) givePerson(s *sandboxSpec) {
	names := append(slices.Clone(SessionNames), personHomeVariable)
	for i, layer := range s.env {
		layer = maps.Clone(layer)
		for _, name := range names {
			delete(layer, name)
		}
		s.env[i] = layer
	}
	s.env = append(s.env, p.person())
}

// person is what a run with no sandbox of one Bot's has of the person (garam ADR-0451 decision 9).
func (p *Provider) person() map[string]string {
	env := map[string]string{}
	if p.cfg.PersonSession != nil {
		session := p.cfg.PersonSession()
		for _, name := range SessionNames {
			if value := session[name]; value != "" {
				env[name] = value
			}
		}
	}
	if p.cfg.PersonHome != "" {
		env[personHomeVariable] = p.cfg.PersonHome
	}

	return env
}

// unsandboxed reports whether a run of spec has no sandbox: the place's developer mode, or its Bot's own
// isolation turned off.
func (p *Provider) unsandboxed(spec v1alpha1.Spec) bool { return p.cfg.Unsandboxed || p.opened(spec) }

// RunsOpen reports whether a run of a workspace of the Bot of identity goes on with no sandbox, or may:
// one that is not known to be in a sandbox, and one whose Bot is not known, count.
func (p *Provider) RunsOpen(identity string) bool {
	return p.runsOpen(func(bot string) bool { return bot == identity || bot == "" })
}

// AnyRunsOpen reports whether a run of anyone's goes on with no sandbox, or may.
func (p *Provider) AnyRunsOpen() bool {
	return p.runsOpen(func(string) bool { return true })
}

func (p *Provider) runsOpen(of func(bot string) bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, run := range p.live {
		if run.made.Unsandboxed && run.alive() && of(run.bot) {
			return true
		}
	}

	return slices.ContainsFunc(p.unheld, func(run unheldRun) bool { return time.Now().Before(run.until) && of(run.bot) })
}

// unheldRun is a run with no sandbox, or one that may be, whose runner cannot be held: it ends by itself,
// which nothing here sees, so it counts for as long as that may take.
type unheldRun struct {
	bot   string
	until time.Time
}

// Isolate stops, at once, each workspace that runs with no sandbox, or is made to, for a Bot that keep does
// not name by its identity. It leaves their data. keep is asked with no lock of the provider's held.
func (p *Provider) Isolate(keep func(uid string) bool) error {
	type open struct {
		name v1alpha1.Name
		run  *process
		bot  string
	}
	p.mu.Lock()
	var found []open
	for name, run := range p.live {
		rec, err := p.cfg.load(name)
		switch {
		case run.made.Unsandboxed && run.alive():
			// What runs is asked about, whatever the record holds by now.
			found = append(found, open{name, run, run.bot})
		case err == nil && asksOpen(rec.Spec):
			found = append(found, open{name, run, rec.Spec.Labels[LabelBotUID]})
		}
	}
	p.mu.Unlock()
	var failed []error
	for _, one := range found {
		if keep(one.bot) {
			continue
		}
		if _, err := p.stopRun(one.name, one.run, time.Duration(0), false); err != nil {
			failed = append(failed, err)
		}
	}

	return errors.Join(failed...)
}
