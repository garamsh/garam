//go:build !windows

package holder

// busy says that no open file keeps another from removing it.
var busy = func(error) bool { return false }
