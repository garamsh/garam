//go:build cgo && !purego

package webkitgtk

import "C"

// Its own file: one that exports may define nothing in its preamble.
//
//export webkitgtkSide
func webkitgtkSide(by C.int) {
	// The press is on GTK's thread, which the event must not hold.
	go walked(int(by))
}
