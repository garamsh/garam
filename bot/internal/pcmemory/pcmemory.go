// Package pcmemory reads the memory of the PC that this Linux runs in. On macOS and Windows garam's bots work in
// a Linux of garam's own (garam ADR-0477), which sees the memory it was given and not the PC's, and the rule
// that all bots have at most half of it is the PC's. The file has the form of pctold with two members of its
// own, "total" and "available", in bytes.
package pcmemory

import (
	"context"
	"fmt"
	"time"

	"github.com/garamsh/garam/bot/internal/pctold"
)

// Variable names the file the memory is told in. A PC that runs its bots itself does not set it, and what its
// own kernel says is all there is to know.
const Variable = "GARAM_PC_MEMORY"

// asks is how often Wait reads the file.
const asks = 200 * time.Millisecond

// Told is where the PC's memory is read. Its zero value is a PC that runs its bots itself.
type Told struct{ file pctold.File }

// FromEnvironment is the file the environment names, or the zero Told.
func FromEnvironment() Told { return Told{file: pctold.Named(Variable)} }

// Set reports whether the PC's memory is told from outside this Linux.
func (t Told) Set() bool { return t.file.Set() }

// Memory is the PC's memory in bytes: all of it, and what it can still give out.
type Memory struct {
	Total     uint64 `json:"total"`
	Available uint64 `json:"available"`
}

// Now is the PC's memory as it is told now, and pctold.Err where it is not.
func (t Told) Now() (Memory, error) {
	var m Memory
	if err := t.file.Read(&m); err != nil {
		return Memory{}, fmt.Errorf("the PC's memory: %w", err)
	}
	if m.Total == 0 || m.Available > m.Total {
		return Memory{}, fmt.Errorf("the PC's memory: %w: %d of %d bytes is no memory", pctold.Err, m.Available, m.Total)
	}

	return m, nil
}

// Wait is Now once it is told, and why it is not where ctx ends before.
func (t Told) Wait(ctx context.Context) (Memory, error) {
	ticker := time.NewTicker(asks)
	defer ticker.Stop()
	for {
		m, err := t.Now()
		if err == nil {
			return m, nil
		}
		select {
		case <-ctx.Done():
			return Memory{}, err
		case <-ticker.C:
		}
	}
}
