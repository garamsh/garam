package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The slice the person names for the Bots' to stand under (garam ADR-0469
// decision 12). The Bots' units go in a slice of their own below it, which
// systemd nests by the dashes of its name, so that what is read and set is
// the Bots' alone and nothing of the named slice's own.

// ownSliceSuffix ends the name of the Bots' slice below a named one.
const ownSliceSuffix = "-garambots.slice"

// sliceName is a slice's unit name, its parts joined by single dashes.
var sliceName = regexp.MustCompile(`^[A-Za-z0-9_.:]+(-[A-Za-z0-9_.:]+)*\.slice$`)

// slicedUnder is the slice the Bots' units stand in for the named one:
// botsSlice where none is named, or a name that is no slice's.
func slicedUnder(named string, log *slog.Logger) string {
	switch {
	case named == "" || named == botsSlice:
		return botsSlice
	case len(named)+len(ownSliceSuffix) > 255 || !sliceName.MatchString(named):
		log.Warn("the slice named for the bots is no slice's name", "slice", named)
		return botsSlice
	}

	return strings.TrimSuffix(named, ".slice") + ownSliceSuffix
}

// placeUnder has the units of the template unit stand in slice until the
// service manager ends: by a drop-in below runtime, which is removed where
// slice is the package's own. The manager reads its units again only where
// that changed.
func placeUnder(ctx context.Context, runtime, unit, slice string) error {
	if runtime == "" {
		return nil
	}
	dir := filepath.Join(runtime, "systemd", "user", unit+".d")
	file := filepath.Join(dir, "50-garam-slice.conf")
	before, err := os.ReadFile(file) //nolint:gosec // the daemon's own file
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if slice == botsSlice {
		if before == nil {
			return nil
		}
		if err := os.Remove(file); err != nil {
			return err
		}
	} else {
		content := "[Service]\nSlice=" + slice + "\n"
		if string(before) == content {
			return nil
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			return err
		}
	}
	_, err = systemctl(ctx, "--user", "daemon-reload")

	return err
}
