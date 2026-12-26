package daemon

// HeldSuggestion is the suggestion s holds in memory for the Bot's message, whether or not the
// message answers it.
func HeldSuggestion(s Service, bot, message string) string {
	held := s.(*service)
	held.mu.Lock()
	defer held.mu.Unlock()

	return held.suggestions[bot][message]
}
