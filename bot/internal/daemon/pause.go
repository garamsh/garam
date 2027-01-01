package daemon

// pausedLocked reports whether someone answerable for the Bot name, or for the one it works for, had it stop by
// its declaration (interface 1 PAUSE-1), which a start through the local API does not undo. s.mu is held.
func (s *service) pausedLocked(name string) bool {
	bot, ok := s.botLocked(name)
	if !ok {
		return false
	}
	lead, _ := s.leadLocked(name)

	return bot.Spec.Paused() || lead != "" && s.pausedLocked(lead)
}

// offLocked reports whether nothing is to run the Bot name: it is stopped through the local API, or paused with no
// task in hand, or the one it works for is stopped or gone. s.mu is held.
func (s *service) offLocked(name string) bool {
	if lead, held := s.leadLocked(name); lead != "" && (!held || s.stops[lead] == stopDone) {
		return true
	}

	return s.stops[name] == stopDone || s.pausedLocked(name) && !s.activity[name].busy()
}

// drainLocked reports whether the host takes no new message for the Bot name, and the message of the task in hand
// that it takes all the same where the Bot's part starts anew. s.mu is held.
func (s *service) drainLocked(name string) (bool, string) {
	if s.stops[name] == stopPending {
		return true, s.awaited[name]
	}
	lead, _ := s.leadLocked(name)
	if s.pausedLocked(name) || s.stops[lead] == stopPending {
		// The stop changed the declaration, which starts the part anew.
		return true, s.activity[name].message()
	}

	return false, s.awaited[name]
}

// pausedMessage is what Available says of a paused Bot.
const pausedMessage = "Someone stopped the bot. Once it is started again, it takes the messages that wait for it."
