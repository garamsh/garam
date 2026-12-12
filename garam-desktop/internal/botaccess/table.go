package botaccess

// rule is what one subject may do.
type rule struct {
	// any is every bot on the PC, registered ones included.
	any bool
	// own is the subject's own bot, where it is a bot.
	own bool
}

// table is the PC's whole rule (garam#2481, comment 7654670161): the
// owner and a personal bot on the owner's behalf may open every bot on
// this PC; a registered bot reaches only its own, so it never opens the
// owner's mailbox or workspace. There is one direction and no other
// rows; organization data is not here, since the organization server
// checks it.
var table = map[Subject]map[Action]rule{
	SubjectOwner:         {ActionOpen: {any: true, own: true}},
	SubjectPersonalBot:   {ActionOpen: {any: true, own: true}},
	SubjectRegisteredBot: {ActionOpen: {own: true}},
}

// Allows says whether subject may take action on target of a bot, own
// saying whether that bot is the subject's own. The same rule holds for
// every target, which differ only in what the record and the
// organization are told.
func Allows(subject Subject, action Action, target Target, own bool) bool {
	switch target {
	case TargetMailbox, TargetChat, TargetWorkspace:
	default:
		return false
	}
	r, ok := table[subject][action]
	if !ok {
		return false
	}
	return r.any || (r.own && own)
}
