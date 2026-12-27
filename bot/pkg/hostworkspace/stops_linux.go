package hostworkspace

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// conversationLook is how often the conversation's group is asked
	// whether the kernel ended something of it.
	conversationLook = 100 * time.Millisecond
	// maxFollowed is how many commands are served and waited for at once;
	// one past it neither waits for room nor is told of its end.
	maxFollowed = 256
)

// oomCounts are the events of a group itself, not of those below it: how
// often its own limit ran out, and how many of its processes were killed.
type oomCounts struct{ out, killed uint64 }

func oomEvents(dir string) oomCounts {
	raw, err := os.ReadFile(filepath.Join(dir, "memory.events.local")) //nolint:gosec // the kernel's file of a group
	if err != nil {
		return oomCounts{}
	}
	var c oomCounts
	for line := range bytes.Lines(raw) {
		name, value, _ := strings.Cut(strings.TrimSpace(string(line)), " ")
		n, _ := strconv.ParseUint(value, 10, 64)
		switch name {
		case "oom":
			c.out = n
		case "oom_kill":
			c.killed = n
		}
	}

	return c
}

// memoryMax is the memory limit of the group at dir, 0 where it has none.
func memoryMax(dir string) uint64 {
	raw, err := os.ReadFile(filepath.Join(dir, "memory.max")) //nolint:gosec // the kernel's file of a group
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)

	return n
}

// watched is what a command's group and the groups above it had counted as
// the command was moved into it.
type watched struct {
	dir                 string
	command, unit, over oomCounts
}

func (g *groups) watch(dir string) watched {
	return watched{dir: dir, command: oomEvents(dir), unit: oomEvents(g.dir), over: oomEvents(filepath.Dir(g.dir))}
}

// follow waits until the command of conn is over, or its connection is,
// which closes gone, and then answers which limit ended it, where one did,
// and keeps that it was. said tells whether the caller said the end: one
// gone without doing so was ended with its command running, and what is
// left of the command is ended with it. The group stays until then.
func (g *groups) follow(conn net.Conn, w watched, gone <-chan struct{}, said *bool) {
	_ = conn.SetDeadline(time.Time{})
	<-gone
	if w.dir == "" {
		return
	}
	defer g.release(w.dir)
	if !*said && filepath.Base(w.dir) != restGroup {
		// A kernel before 5.14 has no such file, and the caller's own death
		// ends the command's first process alone.
		if err := writeGroup(w.dir, "cgroup.kill", "1"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			g.log.Warn("what a cancelled command left is not ended", "error", err)
		}
	}
	if oomEvents(w.dir).killed <= w.command.killed {
		return
	}
	g.keep(MemoryStopCommand)
	_ = conn.SetWriteDeadline(time.Now().Add(moveAnswer))
	_, _ = io.WriteString(conn, g.reached(w)+"\n")
}

// reached says which limit ended the command of w: its own group's, the
// unit's, that of the slice over it, or none of these, the PC's.
func (g *groups) reached(w watched) string {
	const ended = "this command was ended, as "
	switch {
	case oomEvents(w.dir).out > w.command.out:
		limit := memoryMax(w.dir)
		words := ended + "it reached the memory limit of one command" + size(limit)
		if g.limits.Big > limit {
			words += "; `garam-big <command>` runs it with up to " + amount(g.limits.Big)
		}
		return words
	case oomEvents(g.dir).out > w.unit.out:
		return ended + "the bot's conversation and commands together reached their memory limit" + size(memoryMax(g.dir))
	case oomEvents(filepath.Dir(g.dir)).out > w.over.out:
		return ended + "all bots together reached their memory limit" + size(memoryMax(filepath.Dir(g.dir)))
	default:
		return ended + "the computer ran out of memory"
	}
}

// size is n bytes in brackets, and empty for none.
func size(n uint64) string {
	if n == 0 {
		return ""
	}

	return " (" + amount(n) + ")"
}

func (g *groups) keep(kind string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stops == "" {
		return
	}
	if err := keepMemoryStop(g.stops, MemoryStop{At: time.Now(), Kind: kind}); err != nil {
		g.log.Warn("that something was ended for memory is not kept", "error", err)
	}
}

// watchConversation keeps each time the kernel ends something of the
// conversation's group, until closed.
func (g *groups) watchConversation(dir string) {
	ticker := time.NewTicker(conversationLook)
	defer ticker.Stop()
	before := oomEvents(dir).killed
	for {
		select {
		case <-g.closed:
			return
		case <-ticker.C:
			if now := oomEvents(dir).killed; now > before {
				before = now
				g.keep(MemoryStopTurn)
			}
		}
	}
}

// hold keeps the group at dir from being removed until release.
func (g *groups) hold(dir string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.waited[dir]++
}

func (g *groups) release(dir string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.waited[dir]--; g.waited[dir] <= 0 {
		delete(g.waited, dir)
	}
}

func (g *groups) isHeld(dir string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.waited[dir] > 0
}
