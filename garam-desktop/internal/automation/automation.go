// Package automation owns the owner's automations: resources with a spec
// and a status, each kept as a markdown file whose head is the spec and
// whose body is the instruction in plain words, firing as chat from the
// owner to its bot when a signal wakes it while the app runs (ADR-0320,
// which replaces ADR-0219 decision 17).
package automation

import (
	"github.com/garamsh/garam/lib/errorx"
)

var (
	// ErrSchedule is a schedule of none of the shapes Schedule has.
	ErrSchedule = errorx.NewWithCode(errorx.KindInvalidArgument, "automation.schedule",
		"a schedule is every N minutes or hours, daily at a time, or weekly on days at a time", nil)
	// ErrText is an automation with no instruction.
	ErrText = errorx.NewWithCode(errorx.KindInvalidArgument, "automation.text", "an automation needs an instruction", nil)
	// ErrLong is an instruction longer than a message to a bot takes,
	// which would fail at every firing.
	ErrLong = errorx.NewWithCode(errorx.KindInvalidArgument, "automation.long",
		"the instruction is longer than a message to a bot takes", nil)
	// ErrBot is an automation for no bot.
	ErrBot = errorx.NewWithCode(errorx.KindInvalidArgument, "automation.bot", "an automation is for a bot", nil)
	// ErrUnknown is an automation the hub does not hold.
	ErrUnknown = errorx.NewWithCode(errorx.KindNotFound, "automation.unknown", "no such automation", nil)
	// ErrWhen is a condition of no scope an automation knows.
	ErrWhen = errorx.NewWithCode(errorx.KindInvalidArgument, "automation.when",
		"a condition's scope is the organization or anyone known", nil)
	// ErrAllow is an allow list that names an output no automation has,
	// or that allows every tool where only a converted automation does.
	ErrAllow = errorx.NewWithCode(errorx.KindInvalidArgument, "automation.allow",
		"an allow list names tools and the outputs chat, mail, document and todo", nil)
	// ErrFile is a file that holds no automation: no head, or no bot in
	// it.
	ErrFile = errorx.NewWithCode(errorx.KindInvalidArgument, "automation.file",
		"an automation's file opens with a head naming its bot", nil)
)
