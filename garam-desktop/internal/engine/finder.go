package engine

// Finder finds an engine's program on the host.
type Finder interface {
	// Find reports whether command is a program the host can run.
	Find(command string) bool
	// Missing answers the programs of the engine harness that a bot
	// does not find, and named false where the engine's bots are not
	// held to programs of their own (engineprograms).
	Missing(harness string) (missing []string, named bool)
	// Elsewhere reports whether one of names is in a folder of the
	// person's own, where no bot reaches it.
	Elsewhere(names []string) bool
	// Advice answers what the person can do about names at the place
	// their installer puts them in.
	Advice(names []string) Advice
}
