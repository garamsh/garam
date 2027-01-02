package thispc

import (
	"context"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// status is MEMORYSTATUSEX.
type status struct {
	length, load                                uint32
	total, available, paged, pagedFree, virtual uint64
	virtualFree, extendedVirtualFree            uint64
}

var globalMemoryStatus = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// Memory is the PC's, and what of it Windows can still give out.
func Memory(context.Context) (bridge.Memory, error) {
	s := status{length: uint32(unsafe.Sizeof(status{}))}
	if ok, _, err := globalMemoryStatus.Call(uintptr(unsafe.Pointer(&s))); ok == 0 {
		return bridge.Memory{}, fmt.Errorf("read the PC's memory: %w", err)
	}
	return bridge.Memory{Total: s.total, Available: min(s.available, s.total)}, nil
}
