package browserpin

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// DefaultBuildBase is Chrome for Testing's public storage, which a build is fetched from.
const DefaultBuildBase = "https://storage.googleapis.com/chrome-for-testing-public"

// Binary is where the browser is inside a version's folder.
const Binary = "chrome-headless-shell-linux64/chrome-headless-shell"

// maxZip and maxUnpacked bound a download and what it unpacks to, so a build that is not the browser
// cannot fill the person's disk.
var (
	maxZip      int64  = 512 << 20
	maxUnpacked uint64 = 1 << 30
)

// ErrDigest is a download whose sha256 is not the pin's.
var ErrDigest = errors.New("the download's sha256 is not the pin's")

// Install fetches the build the pin names and unpacks it into dir/<version>, once: a version already
// unpacked is left as it is. It writes into a folder of its own and renames it in place, so a failed
// install leaves no half-built version. Another version's folder is left for Prune, which does not
// remove a build a task is running.
func Install(ctx context.Context, client *http.Client, base, dir string, pin Pin) error {
	target := filepath.Join(dir, pin.Version)
	// A version's folder exists only after its zip passed the pin's sha256 and was renamed in whole,
	// so a binary found there is the pinned build and is not hashed again.
	if info, err := os.Stat(filepath.Join(target, Binary)); err == nil && info.Mode().IsRegular() {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("make the browser folder: %w", err)
	}
	archive, err := os.CreateTemp(dir, ".download-*.zip")
	if err != nil {
		return fmt.Errorf("make the download file: %w", err)
	}
	defer func() { _ = os.Remove(archive.Name()) }()
	defer func() { _ = archive.Close() }()
	if err := download(ctx, client, buildURL(base, pin.Version), archive, pin.SHA256); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(dir, ".unpack-*")
	if err != nil {
		return fmt.Errorf("make the unpack folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(staging) }()
	if err := unpack(archive, staging); err != nil {
		return err
	}
	if info, err := os.Stat(filepath.Join(staging, Binary)); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("the build holds no %s", Binary)
	}
	return place(dir, staging, target)
}

// place renames staging to target. A folder already at target, which holds no binary, is renamed aside
// first and removed after, and put back where staging cannot be renamed in, so target is never
// half-removed.
func place(dir, staging, target string) error {
	var aside string
	if _, err := os.Lstat(target); err == nil {
		holder, err := os.MkdirTemp(dir, ".old-*")
		if err != nil {
			return fmt.Errorf("make room for the build: %w", err)
		}
		defer func() { _ = os.RemoveAll(holder) }()
		aside = filepath.Join(holder, "old")
		if err := os.Rename(target, aside); err != nil {
			return fmt.Errorf("make room for the build: %w", err)
		}
	}
	if err := os.Rename(staging, target); err != nil {
		if aside != "" {
			_ = os.Rename(aside, target)
		}
		return fmt.Errorf("put the build in place: %w", err)
	}
	return nil
}

// BinaryPath is where version's browser is under dir.
func BinaryPath(dir, version string) string {
	return filepath.Join(dir, version, Binary)
}

func buildURL(base, version string) string {
	return strings.TrimRight(base, "/") + "/" + version + "/linux64/chrome-headless-shell-linux64.zip"
}

// download writes the body of url to dst and answers ErrDigest where its sha256 is not want.
func download(ctx context.Context, client *http.Client, url string, dst *os.File, want string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("ask for the build: %w", err)
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("fetch the build: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch the build: %s", response.Status)
	}
	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(dst, hash), io.LimitReader(response.Body, maxZip+1))
	if err != nil {
		return fmt.Errorf("fetch the build: %w", err)
	}
	if written > maxZip {
		return fmt.Errorf("the build is larger than %d bytes", maxZip)
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != want {
		return fmt.Errorf("%w: got %s", ErrDigest, got)
	}
	return nil
}

// unpack extracts archive into dir. It refuses a path that leaves dir, a link, and an archive that
// unpacks beyond maxUnpacked, and it gives a file no mode but its owner's read and write, and execute
// where the archive gave the owner it.
func unpack(archive *os.File, dir string) error {
	info, err := archive.Stat()
	if err != nil {
		return err
	}
	reader, err := zip.NewReader(archive, info.Size())
	if err != nil {
		return fmt.Errorf("read the build: %w", err)
	}
	var total uint64
	for _, entry := range reader.File {
		name := path.Clean(entry.Name)
		if name == "." || path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return fmt.Errorf("the build names %q, which leaves its folder", entry.Name)
		}
		if entry.Mode()&os.ModeSymlink != 0 || (!entry.Mode().IsRegular() && !entry.FileInfo().IsDir()) {
			return fmt.Errorf("the build holds %q, which is a link or a special file", entry.Name)
		}
		destination := filepath.Join(dir, filepath.FromSlash(name))
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(destination, 0o700); err != nil {
				return err
			}
			continue
		}
		total += entry.UncompressedSize64
		if total > maxUnpacked {
			return fmt.Errorf("the build unpacks to more than %d bytes", maxUnpacked)
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
			return err
		}
		mode := os.FileMode(0o600)
		if entry.Mode().Perm()&0o100 != 0 {
			mode = 0o700
		}
		if err := extract(entry, destination, mode); err != nil {
			return err
		}
	}
	return nil
}

func extract(entry *zip.File, destination string, mode os.FileMode) (err error) {
	source, err := entry.Open()
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	file, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	// The declared size is not trusted: a file is cut at what the archive said it holds.
	copied, err := io.Copy(file, io.LimitReader(source, int64(entry.UncompressedSize64)+1))
	if err != nil {
		return err
	}
	if uint64(copied) != entry.UncompressedSize64 {
		return fmt.Errorf("the build's %q is not the size it declares", entry.Name)
	}
	return nil
}

// Prune removes every version's folder of dir that is not keep and that inUse does not name, so a
// build a task is running is left until the task is done (ADR 0366: between tasks). A nil inUse names
// none. A version's folder is one named as a pin names a version; dir holds other things, the Bots'
// browser folders among them, and nothing else is removed.
func Prune(dir, keep string, inUse func(version string) bool) error {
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
		if name == keep || !entry.IsDir() || !versionPattern.MatchString(name) || (inUse != nil && inUse(name)) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
