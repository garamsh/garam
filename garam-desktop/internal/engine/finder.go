package engine

// Finder finds an engine's program on the host.
type Finder interface {
	// Find reports whether command is a program the host can run.
	Find(command string) bool
}
