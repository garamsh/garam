package update

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/garamsh/garam/lib/versions"
)

// slowest is how long a version may take to say what it is.
const slowest = 20 * time.Second

// runs has a version on the disk say what it is, by the app and the
// daemon both. A home that runs no programs, a policy that refuses them
// and a library the PC lacks each show here, before a person presses.
// It goes by what was said and not by the exit alone.
func runs(ctx context.Context, dir, version string) error {
	for _, name := range []string{versions.App, versions.Daemon} {
		said, err := say(ctx, filepath.Join(dir, name))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("%w: %s: %w", ErrBarred, name, err)
		}
		if err != nil {
			return fmt.Errorf("%w: %s: %w", ErrRuns, name, err)
		}
		if want := VersionLine(name, version); said != want {
			return fmt.Errorf("%w: %s says %.80q", ErrRuns, name, said)
		}
	}
	return nil
}

// VersionLine is what a program of garam's prints for `--version`.
func VersionLine(name, version string) string { return name + " version " + version }

func say(ctx context.Context, program string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, slowest)
	defer cancel()
	for {
		var out, problem bytes.Buffer
		cmd := exec.CommandContext(ctx, program, "--version") //nolint:gosec // a version that was just checked
		cmd.Stdout, cmd.Stderr, cmd.WaitDelay = &out, &problem, time.Second
		err := cmd.Run()
		if errors.Is(err, syscall.ETXTBSY) && ctx.Err() == nil {
			// Another start of a program held the file open as it was
			// written, for a moment.
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if err != nil {
			return "", fmt.Errorf("%w: %.200s", err, strings.TrimSpace(problem.String()))
		}
		return strings.TrimSpace(out.String()), nil
	}
}
