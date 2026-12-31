// Package pctoldtest writes, for a test, what pctold reads.
package pctoldtest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Tell puts members, those of the JSON object that are its own, at file, to hold for left.
func Tell(t *testing.T, file, members string, left time.Duration) {
	t.Helper()
	Write(t, file, Content(t, members, left, 0))
}

// Content is a file's content with members that holds for left, whose wall clock is off by so much.
func Content(t *testing.T, members string, left, off time.Duration) string {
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

	return fmt.Sprintf(`{"until":%f,"wall":%f,%s}`, until, wall, members)
}

// Write replaces file whole, in a folder that no other account may write.
func Write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.Chmod(filepath.Dir(file), 0o700); err != nil { //nolint:gosec // a folder has to be opened
		t.Fatal(err)
	}
	if err := os.WriteFile(file+".new", []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(file+".new", file); err != nil {
		t.Fatal(err)
	}
}
