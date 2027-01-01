// Package pinfetch puts on the disk a file somebody else publishes: it
// takes no more than a limit, holds the bytes to a digest the caller
// knows beforehand, refuses a name that leaves its folder, renames a
// finished folder into place and removes old ones.
package pinfetch

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// The failures a caller tells apart. Any other is of this PC's disk.
var (
	// ErrFetch is a file that could not be had from its address.
	ErrFetch = errors.New("the file could not be fetched")
	// ErrUnverified is a file that is not the one named: its digest or its
	// size differs, or it names what may not be written.
	ErrUnverified = errors.New("the file is not the one named")
)

// Digest is what a file's bytes must hash to, written "sha256:<hex>" or
// "sha512:<hex>". The zero Digest matches nothing.
type Digest struct{ algorithm, sum string }

// ParseDigest reads a Digest.
func ParseDigest(s string) (Digest, error) {
	algorithm, sum, ok := strings.Cut(s, ":")
	size := map[string]int{"sha256": sha256.Size, "sha512": sha512.Size}[algorithm]
	raw, err := hex.DecodeString(sum)
	if !ok || size == 0 || err != nil || len(raw) != size || sum != hex.EncodeToString(raw) {
		return Digest{}, fmt.Errorf("%q is no sha256 or sha512 digest in lowercase hex", s)
	}
	return Digest{algorithm: algorithm, sum: sum}, nil
}

// String is d as ParseDigest reads it.
func (d Digest) String() string { return d.algorithm + ":" + d.sum }

// New is the hash d is of.
func (d Digest) New() hash.Hash {
	if d.algorithm == "sha512" {
		return sha512.New()
	}
	return sha256.New()
}

// Check answers ErrUnverified where h, fed a file, is not d's.
func (d Digest) Check(h hash.Hash) error {
	if got := hex.EncodeToString(h.Sum(nil)); got != d.sum {
		return fmt.Errorf("%w: its %s is %s", ErrUnverified, d.algorithm, got)
	}
	return nil
}

// Download writes the body of url to dst. It takes at most limit bytes
// and answers ErrUnverified for more, or for bytes that are not want's.
// wrote, where it is given, is told how many bytes have been written.
func Download(ctx context.Context, client *http.Client, url string, dst io.Writer, limit int64, want Digest, wrote func(int64)) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrFetch, err)
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrFetch, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s", ErrFetch, response.Status)
	}
	sum := want.New()
	written, err := Copy(io.MultiWriter(dst, sum, &counter{tell: wrote}), io.LimitReader(response.Body, limit+1))
	if err != nil {
		return err
	}
	if written > limit {
		return fmt.Errorf("%w: it is larger than %d bytes", ErrUnverified, limit)
	}
	return want.Check(sum)
}

// Copy is io.Copy that tells a failed read, which is ErrFetch, from a
// failed write, which is the disk's own.
func Copy(dst io.Writer, src io.Reader) (int64, error) {
	source := &reading{from: src}
	n, err := io.Copy(dst, source)
	if err != nil && source.failed != nil {
		return n, fmt.Errorf("%w: %w", ErrFetch, source.failed)
	}
	return n, err
}

type reading struct {
	from   io.Reader
	failed error
}

func (r *reading) Read(p []byte) (int, error) {
	n, err := r.from.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		r.failed = err
	}
	return n, err
}

type counter struct {
	n    int64
	tell func(int64)
}

func (c *counter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	if c.tell != nil {
		c.tell(c.n)
	}
	return len(p), nil
}

// Inside is name, a path of an archive or a list written with slashes,
// cleaned, and ErrUnverified where it is no path below the folder it is
// read into.
func Inside(name string) (string, error) {
	cleaned := path.Clean(name)
	if cleaned == "." || path.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("%w: it names %q, which leaves its folder", ErrUnverified, name)
	}
	return cleaned, nil
}

// Write makes destination, which must not be there, with mode and the
// size bytes of source, and the folders above it. A source that holds
// more or fewer is ErrUnverified.
func Write(destination string, mode os.FileMode, source io.Reader, size int64) (err error) {
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode) //nolint:gosec // the caller holds the path inside its folder
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	copied, err := io.Copy(file, io.LimitReader(source, size+1))
	if err != nil {
		return err
	}
	if copied != size {
		return fmt.Errorf("%w: %s is not the %d bytes it is said to be", ErrUnverified, filepath.Base(destination), size)
	}
	return nil
}

// Place renames staging to target. A folder already at target is renamed
// aside first and removed after, and put back where staging cannot be
// renamed in, so target is never half-removed. dir is where the folders
// it makes on the way are, on target's file system.
func Place(dir, staging, target string) error {
	var aside string
	if _, err := os.Lstat(target); err == nil {
		holder, err := os.MkdirTemp(dir, ".old-*")
		if err != nil {
			return fmt.Errorf("make room: %w", err)
		}
		defer func() { _ = os.RemoveAll(holder) }()
		aside = filepath.Join(holder, "old")
		if err := os.Rename(target, aside); err != nil {
			return fmt.Errorf("make room: %w", err)
		}
	}
	if err := os.Rename(staging, target); err != nil {
		if aside != "" {
			_ = os.Rename(aside, target)
		}
		return fmt.Errorf("put it in place: %w", err)
	}
	return nil
}

// Prune removes every folder of dir that is a version's and that keep
// does not answer true for. dir may hold other things, which are left,
// and may be missing.
func Prune(dir string, version, keep func(name string) bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var errs []error
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || !version(name) || keep(name) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
