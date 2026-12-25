package launch

// AfterStep has the launcher call f after each step that a loss of power
// can come after.
func (l *Launcher) AfterStep(f func()) { l.step = f }
