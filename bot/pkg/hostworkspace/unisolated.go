package hostworkspace

import (
	"errors"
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

// opened reports whether spec is one Bot's run with no sandbox that the PC still allows.
func (p *Provider) opened(spec v1alpha1.Spec) bool {
	return asksOpen(spec) && p.cfg.Unisolates != nil && p.cfg.Unisolates(spec.Labels[LabelBotUID])
}

// unsandboxed reports whether a run of spec has no sandbox: the place's developer mode, or its Bot's own
// isolation turned off.
func (p *Provider) unsandboxed(spec v1alpha1.Spec) bool { return p.cfg.Unsandboxed || p.opened(spec) }

// Isolate stops, at once, each workspace that runs with no sandbox for a Bot that keep does not name by
// its identity. It leaves their data.
func (p *Provider) Isolate(keep func(uid string) bool) error {
	p.mu.Lock()
	var names []v1alpha1.Name
	for name := range p.live {
		if rec, err := p.cfg.load(name); err == nil && asksOpen(rec.Spec) && !keep(rec.Spec.Labels[LabelBotUID]) {
			names = append(names, name)
		}
	}
	p.mu.Unlock()
	var failed []error
	for _, name := range names {
		if _, err := p.stop(name, time.Duration(0), false); err != nil {
			failed = append(failed, err)
		}
	}

	return errors.Join(failed...)
}
