package pinfetch

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Every file and folder is on the disk before it is renamed into place, and
// the rename after it.
func TestPlacePutsItOnTheDisk(t *testing.T) {
	dir := t.TempDir()
	staging, target := filepath.Join(dir, "staging"), filepath.Join(dir, "target")
	if err := Write(filepath.Join(staging, "bin", "tool"), 0o700, http.NoBody, 0); err != nil {
		t.Fatal(err)
	}
	var synced []string
	fsync = func(file *os.File) error {
		name, err := filepath.Rel(dir, file.Name())
		if err != nil {
			return err
		}
		if _, err := os.Stat(target); err == nil {
			name += " after"
		}
		synced = append(synced, name)
		return file.Sync()
	}
	t.Cleanup(func() { fsync = (*os.File).Sync })
	if err := Place(dir, staging, target); err != nil {
		t.Fatal(err)
	}
	want := []string{"staging", "staging/bin", "staging/bin/tool", ". after"}
	if !slices.Equal(synced, want) {
		t.Fatalf("synced %q", synced)
	}
}

// An address that sends a byte and no more is given up.
func TestDownloadGivesUpASilentAddress(t *testing.T) {
	idle = 50 * time.Millisecond
	t.Cleanup(func() { idle = time.Minute })
	digest, err := ParseDigest("sha256:0000000000000000000000000000000000000000000000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	for name, send := range map[string]int{"no answer": 0, "a byte of it": 1} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if send > 0 {
				_, _ = w.Write([]byte("x"))
				w.(http.Flusher).Flush()
			}
			<-r.Context().Done()
		}))
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		err := Download(ctx, server.Client(), server.URL, io.Discard, 10, digest, nil)
		if !errors.Is(err, ErrFetch) || ctx.Err() != nil || errors.Is(err, context.Canceled) {
			t.Errorf("%s: Download = %v", name, err)
		}
		cancel()
		server.Close()
	}
}
