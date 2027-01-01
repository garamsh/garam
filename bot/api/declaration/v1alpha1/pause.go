package v1alpha1

// Paused is whether someone answerable for the bot had it stop and nobody has had it start since: its
// WorkspaceStop is not before its WorkspaceStart (PAUSE-1).
func (s *BotSpec) Paused() bool {
	return s.WorkspaceStop != nil && (s.WorkspaceStart == nil || !s.WorkspaceStart.After(s.WorkspaceStop.Time))
}
