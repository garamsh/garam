// Package diskusage measures a volume's room, for the default cluster's manager to stop a Bot whose
// Machine's data volume is full (garam ADR-0310). The runtime binary measures it inside the Machine as
// `garam-bot disk PATH`, which prints a Usage as JSON, and the manager runs that command through the
// Machine's exec and reads it back with Parse.
package diskusage

import (
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// Command is the runtime's verb that prints the Usage of the volume holding the path it is given.
const Command = "disk"

// Usage is a volume's size and the room left on it for a process that is not root.
type Usage struct {
	SizeBytes      uint64 `json:"sizeBytes"`
	AvailableBytes uint64 `json:"availableBytes"`
}

// Full reports whether the volume holds no more for a process that is not root: a write of the runtime
// there fails.
func (u Usage) Full() bool { return u.AvailableBytes == 0 }

// Measure reads the Usage of the volume holding path.
func Measure(path string) (Usage, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return Usage{}, fmt.Errorf("read the volume of %s: %w", path, err)
	}
	block := uint64(stat.Bsize) //nolint:gosec // a block size is never negative.

	return Usage{SizeBytes: stat.Blocks * block, AvailableBytes: stat.Bavail * block}, nil
}

// Parse reads the Usage Command printed.
func Parse(out []byte) (Usage, error) {
	var usage Usage
	if err := json.Unmarshal(out, &usage); err != nil {
		return Usage{}, fmt.Errorf("read the disk usage: %w", err)
	}
	if usage.SizeBytes == 0 {
		return Usage{}, errors.New("read the disk usage: it names no size")
	}

	return usage, nil
}
