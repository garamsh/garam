package main

import (
	"syscall"
	"unsafe"
)

// systemLocale is the locale name Windows is set to for the user, such
// as "ko-KR", empty when Windows does not answer.
func systemLocale() string {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName")
	const localeNameMax = 85
	name := make([]uint16, localeNameMax)
	n, _, _ := proc.Call(uintptr(unsafe.Pointer(&name[0])), localeNameMax)
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(name)
}
