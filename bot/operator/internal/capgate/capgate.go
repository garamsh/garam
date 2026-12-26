// Package capgate turns the connector's functions on by what the cluster announces (cluster-connection
// REP-16, garam root ADR 0356): the capabilities its RuntimeClass names that garam knows, at a version it
// knows. A function whose capability is not announced stays off, and the gate says so in the log, once for
// each change, so a function that is off is never off silently.
package capgate

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

// Read answers the capabilities the last pass read of the cluster's RuntimeClass, each entry as announced,
// and whether it read them: nil entries are not read (no class, or it could not be read), an empty
// non-nil list is a class that announces none.
type Read func() (entries []string, read bool)

// Gate answers whether a capability is on.
type Gate struct {
	read Read
	log  *slog.Logger

	mu   sync.Mutex
	last map[string]bool
}

// New is a Gate over read, logging each change to log.
func New(read Read, log *slog.Logger) *Gate {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Gate{read: read, log: log, last: map[string]bool{}}
}

// Reason answers whether name is on, and where it is not, why. A cluster whose announcement is not read is
// not known to lack anything, so every capability is on: the connector acts as it did before it read one.
func (g *Gate) Reason(name string) (bool, string) {
	entries, read := g.read()
	if !read {
		return true, ""
	}
	return reason(name, entries)
}

// reason answers whether entries announce name at a version garam knows, and where they do not, why.
func reason(name string, entries []string) (bool, string) {
	announced := make([]connection.Capability, 0, len(entries))
	for _, entry := range entries {
		if c, ok := connection.ParseCapability(entry); ok {
			announced = append(announced, c)
		}
	}
	if connection.Enabled(announced)[name] > 0 {
		return true, ""
	}
	if len(entries) == 0 {
		return false, fmt.Sprintf("the cluster's RuntimeClass announces no capability, so %s is off", name)
	}
	return false, fmt.Sprintf("the cluster's RuntimeClass announces %s and not %s at a version garam knows, so %s is off",
		strings.Join(entries, ","), name, name)
}

// On answers whether name is on, and logs a change of that answer since the last call.
func (g *Gate) On(name string) bool {
	on, why := g.Reason(name)
	g.note(name, on, why)
	return on
}

// Announced answers whether the cluster announces name, and whether its announcement was read, for a
// function that must stay as it is, and not turn on, while it is not. It logs a change of that answer
// as On does.
func (g *Gate) Announced(name string) (announced, read bool) {
	entries, read := g.read()
	if !read {
		return false, false
	}
	on, why := reason(name, entries)
	g.note(name, on, why)
	return on, true
}

// note logs whether name is on where that differs from the last answer noted for it.
func (g *Gate) note(name string, on bool, why string) {
	g.mu.Lock()
	previous, seen := g.last[name]
	g.last[name] = on
	g.mu.Unlock()
	switch {
	case !on && (!seen || previous):
		g.log.Warn("a capability is off", "capability", name, "reason", why)
	case on && seen && !previous:
		g.log.Info("a capability is on", "capability", name)
	}
}
