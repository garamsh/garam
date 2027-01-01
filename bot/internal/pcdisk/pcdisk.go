// Package pcdisk reads the free room of the disk of the PC that this Linux runs in. On macOS and Windows garam's
// bots work in a Linux of garam's own (garam ADR-0477), whose disk takes room on the PC as it is written: what is
// free inside it says nothing of what the PC can still take. The file has the form of pctold with one member of its
// own, "free", in bytes, and "full", set while the PC has the bots stopped for want of room.
package pcdisk

import (
	"fmt"

	"github.com/garamsh/garam/bot/internal/pctold"
)

// Variable names the file the disk is told in. A PC that runs its bots itself does not set it.
const Variable = "GARAM_PC_DISK"

// Told is where the PC's disk is read. Its zero value is a PC that runs its bots itself.
type Told struct{ file pctold.File }

// FromEnvironment is the file the environment names, or the zero Told.
func FromEnvironment() Told { return Told{file: pctold.Named(Variable)} }

// Set reports whether the PC's disk is told from outside this Linux.
func (t Told) Set() bool { return t.file.Set() }

// Disk is the PC's disk as told now.
type Disk struct {
	// Free is the bytes that the disk can still take.
	Free uint64
	// Full is set while the PC has every bot stopped, until the room is back.
	Full bool
}

// Read is the disk as told now, and pctold.Err where it is not told.
func (t Told) Read() (Disk, error) {
	var d struct {
		Free *uint64 `json:"free"`
		Full bool    `json:"full"`
	}
	if err := t.file.Read(&d); err != nil {
		return Disk{}, fmt.Errorf("the PC's disk: %w", err)
	}
	if d.Free == nil {
		return Disk{}, fmt.Errorf("the PC's disk: %w: no free room is named", pctold.Err)
	}

	return Disk{Free: *d.Free, Full: d.Full}, nil
}
