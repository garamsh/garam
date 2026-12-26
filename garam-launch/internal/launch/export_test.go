package launch

import "time"

// AfterStep has the launcher call f after each step that a loss of power
// can come after.
func (l *Launcher) AfterStep(f func()) { l.step = f }

// Sleep has the launcher call f where it waits.
func (l *Launcher) Sleep(f func()) { l.sleep = func(time.Duration) { f() } }
