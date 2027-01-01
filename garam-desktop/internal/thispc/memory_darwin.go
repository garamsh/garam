package thispc

import (
	"context"
	"encoding/binary"
	"fmt"

	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// Memory is the PC's, and what it can still give out: what is free, what
// holds a file's content, which is on the disk too, and what programs said
// may be thrown away. Activity Monitor counts the rest as used. It is
// nothing while macOS says that memory is short: macOS makes room by its
// compressor and its swap, and these pages go on counting as available.
func Memory(context.Context) (bridge.Memory, error) {
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return bridge.Memory{}, fmt.Errorf("read the PC's memory: %w", err)
	}
	var pages uint64
	for _, name := range []string{"vm.page_free_count", "vm.page_pageable_external_count", "vm.page_purgeable_count"} {
		n, err := count(name)
		if err != nil {
			return bridge.Memory{}, fmt.Errorf("read the PC's memory, %s: %w", name, err)
		}
		pages += n
	}
	pressure, err := unix.SysctlUint32("kern.memorystatus_vm_pressure_level")
	if err != nil {
		return bridge.Memory{}, fmt.Errorf("read whether the PC's memory is short: %w", err)
	}
	size := uint64(unix.Getpagesize()) //nolint:gosec // it is positive
	return memoryOf(total, pages*size, pressure), nil
}

// count is a number of the system's, which one macOS gives in 32 bits and
// another in 64.
func count(name string) (uint64, error) {
	raw, err := unix.SysctlRaw(name)
	if err != nil {
		return 0, err
	}
	switch len(raw) {
	case 4:
		return uint64(binary.NativeEndian.Uint32(raw)), nil
	case 8:
		return binary.NativeEndian.Uint64(raw), nil
	}
	return 0, fmt.Errorf("it is of %d bytes", len(raw))
}

// normal is DISPATCH_MEMORYPRESSURE_NORMAL; the levels above it are that
// memory is short.
const normal = 1

func memoryOf(total, available uint64, pressure uint32) bridge.Memory {
	if pressure > normal {
		available = 0
	}
	// The counts are of moments that differ.
	return bridge.Memory{Total: total, Available: min(available, total)}
}
