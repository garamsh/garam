package space

import "strings"

// Who names a person or a bot in content, the same on every device. A
// PC's own bot IDs are its own, and two PCs can give one ID to two bots,
// so a bot is named with its PC. A person a
// page is shared with is named by their GRN, in the comments they write.
type Who string

// Owner is the person the space is.
const Owner Who = "owner"

const botPrefix = "bot:"

// BotOf names the bot a PC knows as bot. pc is the PC's ID, which holds
// no slash.
func BotOf(pc, bot string) Who { return Who(botPrefix + pc + "/" + bot) }

// Bot is the PC and the ID there of the bot w names, and false where w
// names no bot.
func (w Who) Bot() (pc, bot string, ok bool) {
	rest, ok := strings.CutPrefix(string(w), botPrefix)
	if !ok {
		return "", "", false
	}
	pc, bot, ok = strings.Cut(rest, "/")
	if !ok || pc == "" || bot == "" {
		return "", "", false
	}
	return pc, bot, true
}

// Act is something that happened to a task or a page that calls on a
// bot: a move, an answer, a comment that names it.
type Act struct {
	// ID is the act's own, the same on every device.
	ID  string `json:"id"`
	For Who    `json:"for"`
	// Here says that it was done on this PC, by its owner or by a bot of
	// it, and Sealed that a device of the owner's own list said so in an
	// envelope (ADR-0447). Neither is so of what was only read from
	// garam.
	Here   bool `json:"here,omitempty"`
	Sealed bool `json:"sealed,omitempty"`
}

// Call is what a PC does with an act.
type Call string

// The calls. CallNone leaves it: the bot is not this PC's, or was told
// already. CallLater waits until the PC holds its lease. CallAsk shows it
// to the owner, whose press on this PC starts the bot.
const (
	CallNone  Call = "none"
	CallStart Call = "start"
	CallLater Call = "later"
	CallAsk   Call = "ask"
)

// Calls says what the PC pc does with act. leased says that garam lets
// this copy of the PC, and no other, act as pc; told that the act was
// told to the bot before, or is from before the space reached this PC.
func Calls(act Act, pc string, leased, told bool) Call {
	home, _, ok := act.For.Bot()
	switch {
	case !ok || home != pc || told:
		return CallNone
	case act.Here:
		return CallStart
	case !leased:
		return CallLater
	case act.Sealed:
		return CallStart
	}
	return CallAsk
}
