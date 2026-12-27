package hostworkspace

import "github.com/garamsh/garam/bot/api/workspace/v1alpha1"

const gib uint64 = 1 << 30

// The ceilings of garam ADR-0469 decision 6, before a PC or a Bot lowers them.
const (
	conversationMemory = gib
	commandMemory      = 3 * gib
	commandCPUs        = 2
	botMemory          = 8 * gib
	botCPUs            = 4
)

// leastMemory is as low as a Bot's own statement brings it and its
// conversation: under it one that ran before is ended again and again.
const leastMemory = gib

// BrowserMemory is the ceiling of a Bot's browser.
const BrowserMemory = 2 * gib

// Bound is a ceiling on memory and on the CPUs' worth of time.
type Bound struct {
	Memory uint64
	CPUs   int
}

// Limits are the ceilings of the Bots of one PC, each of them a ceiling
// that reserves nothing.
type Limits struct {
	// All is the memory of all Bots together.
	All uint64
	// Bot is one Bot's, over all its groups.
	Bot Bound
	// Conversation is the memory of a Bot's conversation, and Command what
	// one of its commands is held to.
	Conversation uint64
	Command      Bound
}

// PCLimits are the limits of a PC of memory bytes and cpus CPUs.
func PCLimits(memory uint64, cpus int) Limits {
	all := memory / 2

	return Limits{
		All:          all,
		Bot:          Bound{Memory: min(botMemory, all), CPUs: min(botCPUs, cpus)},
		Conversation: min(conversationMemory, all),
		Command:      Bound{Memory: min(commandMemory, all), CPUs: min(commandCPUs, cpus)},
	}
}

// Of lowers a Bot's numbers to what its workspace states, a zero being
// none stated. It raises nothing, and brings no memory below leastMemory,
// or All where that is less.
func (l Limits) Of(r v1alpha1.Resources) Limits {
	if r.MemoryBytes > 0 {
		l.Bot.Memory = min(l.Bot.Memory, max(r.MemoryBytes, min(leastMemory, l.All)))
		l.Conversation = min(l.Conversation, l.Bot.Memory)
		l.Command.Memory = min(l.Command.Memory, l.Bot.Memory)
	}
	if r.CPU > 0 {
		l.Bot.CPUs = min(l.Bot.CPUs, int(r.CPU))
		l.Command.CPUs = min(l.Command.CPUs, l.Bot.CPUs)
	}

	return l
}

// limitsOf are the limits of the workspace of spec. p.mu is not held:
// Config.Chosen asks whoever declares the Bot.
func (p *Provider) limitsOf(spec v1alpha1.Spec) Limits {
	if p.cfg.Limits == nil {
		return Limits{}
	}
	resources := spec.Resources
	if p.cfg.Chosen != nil {
		resources = p.cfg.Chosen(spec)
	}

	return p.cfg.Limits.Of(resources)
}
