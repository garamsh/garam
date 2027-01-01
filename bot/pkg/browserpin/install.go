package browserpin

import (
	"archive/zip"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/garamsh/garam/bot/pkg/pinfetch"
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

// ErrDigest is a download that is not the build the pin names.
var ErrDigest = pinfetch.ErrUnverified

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
	digest, err := pinfetch.ParseDigest("sha256:" + pin.SHA256)
	if err != nil {
		return err
	}
	if err := pinfetch.Download(ctx, client, buildURL(base, pin.Version), archive, maxZip, digest, nil); err != nil {
		return fmt.Errorf("fetch the build: %w", err)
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
	return pinfetch.Place(dir, staging, target)
}

// BinaryPath is where version's browser is under dir.
func BinaryPath(dir, version string) string {
	return filepath.Join(dir, version, Binary)
}

func buildURL(base, version string) string {
	return strings.TrimRight(base, "/") + "/" + version + "/linux64/chrome-headless-shell-linux64.zip"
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
		name, err := pinfetch.Inside(entry.Name)
		if err != nil {
			return err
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

func extract(entry *zip.File, destination string, mode os.FileMode) error {
	source, err := entry.Open()
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	// The declared size is not trusted: a file is cut at what the archive said it holds.
	return pinfetch.Write(destination, mode, source, int64(entry.UncompressedSize64)) //nolint:gosec // unpack has held the total under maxUnpacked
}

// Prune removes every version's folder of dir that is not keep and that inUse does not name, so a
// build a task is running is left until the task is done (ADR 0366: between tasks). A nil inUse names
// none. A version's folder is one named as a pin names a version; dir holds other things, the Bots'
// browser folders among them, and nothing else is removed.
func Prune(dir, keep string, inUse func(version string) bool) error {
	return pinfetch.Prune(dir, versionPattern.MatchString, func(name string) bool {
		return name == keep || (inUse != nil && inUse(name))
	})
}
