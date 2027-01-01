//go:build cgo

package linuxsetup

/*
#include <libproc.h>
*/
import "C"

import (
	"strings"
	"unsafe"
)

// IsHolder says whether the process pid runs the program that holds
// garam's Linux, of this app or of one that stood where it did.
func IsHolder(pid int) bool {
	var path [C.PROC_PIDPATHINFO_MAXSIZE]byte
	n := C.proc_pidpath(C.int(pid), unsafe.Pointer(&path[0]), C.uint32_t(len(path)))
	return n > 0 && strings.HasSuffix(string(path[:n]), "/garam-linux-holder.app/Contents/MacOS/garam-linux-holder")
}
