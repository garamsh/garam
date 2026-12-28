// Package pcaddresstest writes, for a test, what pcaddress reads.
package pcaddresstest

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// Tell puts the PC's addresses, a JSON list, at file, to hold for left.
func Tell(t *testing.T, file, networks string, left time.Duration) {
	t.Helper()
	Write(t, file, Content(t, networks, left, 0))
}

// Content is a file's content that holds for left, whose wall clock is off by so much.
func Content(t *testing.T, networks string, left, off time.Duration) string {
	t.Helper()
	raw, err := os.ReadFile("/proc/uptime")
	if err != nil {
		t.Fatal(err)
	}
	var up float64
	if _, err := fmt.Sscan(string(raw), &up); err != nil {
		t.Fatal(err)
	}
	until := up + left.Seconds()
	wall := (time.Duration(time.Now().UnixNano()) + left + off).Seconds()

	return fmt.Sprintf(`{"until":%f,"wall":%f,"networks":%s}`, until, wall, networks)
}

// Write replaces file whole.
func Write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.WriteFile(file+".new", []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(file+".new", file); err != nil {
		t.Fatal(err)
	}
}
