package hostworkspace

import (
	"strconv"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

const gib uint64 = 1 << 30

// The ceilings of garam ADR-0469 decision 6, before a PC or a Bot lowers them.
const (
	conversationMemory = gib
	commandMemory      = 3 * gib
	commandCPUs        = 2
	botMemory          = 8 * gib
	botCPUs            = 4
	bigMemory          = 8 * gib
	bigCPUs            = 4
	// mostReserve is the most a PC keeps free of its memory before a
	// command of a Bot waits, an eighth of it on a smaller one (decision
	// 10).
	mostReserve = 4 * gib
)

// leastMemory is as low as a Bot's own statement brings it and its
// conversation: under it one that ran before is ended again and again.
const leastMemory = gib

// BrowserMemory is the ceiling of a Bot's browser.
const BrowserMemory = 2 * gib

// amount is n bytes in GiB, or else in MiB.
func amount(n uint64) string {
	if n != 0 && n%gib == 0 {
		return strconv.FormatUint(n/gib, 10) + " GiB"
	}

	return strconv.FormatUint(n>>20, 10) + " MiB"
}

// Bound is a ceiling on memory and on the CPUs' worth of time.
type Bound struct {
	Memory uint64
	CPUs   int
	// Weight is the share of the CPUs against the other Bots' where they
	// all have work, as systemd's CPUWeight is, zero being its usual 100.
	Weight int
}

// workerWeight is a worker's Weight: a person waits for the Bot it works for.
const workerWeight = 50

// boundOf is what the unit of a workspace of spec is held to.
func boundOf(limits Limits, spec v1alpha1.Spec) Bound {
	bound := limits.Bot
	if spec.Labels[LabelWorker] != "" {
		bound.Weight = workerWeight
	}

	return bound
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
	// Big is what a command the Bot asks to be big is held to, and
	// Reserve what the PC keeps free before a command waits.
	Big     Bound
	Reserve uint64
}

// LeastAll is as low as the limit of all Bots is set.
const LeastAll = leastMemory

// PCLimits are the limits of a PC of memory bytes and cpus CPUs.
func PCLimits(memory uint64, cpus int) Limits {
	return PCLimitsOf(memory, cpus, memory/2)
}

// PCLimitsOf are those limits where all Bots together have all bytes,
// which no other ceiling passes.
func PCLimitsOf(memory uint64, cpus int, all uint64) Limits {
	return Limits{
		All:          all,
		Bot:          Bound{Memory: min(botMemory, all), CPUs: min(botCPUs, cpus)},
		Conversation: min(conversationMemory, all),
		Command:      Bound{Memory: min(commandMemory, all), CPUs: min(commandCPUs, cpus)},
		Big:          Bound{Memory: min(bigMemory, all), CPUs: min(bigCPUs, cpus)},
		Reserve:      min(mostReserve, memory/8),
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
		l.Big.Memory = min(l.Big.Memory, l.Bot.Memory)
	}
	if r.CPU > 0 {
		l.Bot.CPUs = min(l.Bot.CPUs, int(r.CPU))
		l.Command.CPUs = min(l.Command.CPUs, l.Bot.CPUs)
		l.Big.CPUs = min(l.Big.CPUs, l.Bot.CPUs)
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

	return p.cfg.Limits().Of(resources)
}
