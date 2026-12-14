package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// pkexecUIDEnv is the variable pkexec sets, to the uid of the account that ran it, in the
// environment of the program it runs (pkexec(1)). pkexec clears the rest of the environment, so a
// caller cannot unset it.
const pkexecUIDEnv = "PKEXEC_UID"

// The packaged daemon's engine login folder: the one its start script names (ADR 0089), in the
// unit's state directory, which its account owns and may write under ProtectSystem=strict.
const defaultEngineLoginDir = "/var/lib/garam-bot-daemon/engines"

// daemonEnvFile is the packaged unit's settings, whose flags name another engine login folder
// where the owner gives one.
const daemonEnvFile = "/etc/garam-bot/daemon.env"

// The packaged unit's account and group, which own what the daemon keeps.
const (
	daemonAccount = "garam-bot"
	daemonGroup   = "garam-bot-users"
)

// maxImportedLogin is the most bytes of a login the import takes on its standard input, as
// hostworkspace reads a login file.
const maxImportedLogin = 1 << 20

// packagedTarget is where an import run by pkexec writes, and whose the copy is made.
type packagedTarget struct {
	// envFile is the unit's settings, read for an --engine-login-dir the owner gave.
	envFile string
	// defaultDir is the folder the start script names where the settings name none.
	defaultDir string
	// own gives a path the daemon's account, without following a link.
	own func(path string) error
}

// packagedEngineLogin is the packaged daemon's target.
var packagedEngineLogin = packagedTarget{envFile: daemonEnvFile, defaultDir: defaultEngineLoginDir, own: ownByDaemon}

// importPackaged is `garam-bot engine-login import HARNESS` run by pkexec (ADR 0089): the login is
// the auth.json the caller gives on the standard input, which the app read as the person from
// their own engine, and the folder is the packaged daemon's. Root reads no path of the caller's and
// runs none of their programs. The copy is the daemon's account's, with private modes, and nothing
// of it is printed.
func importPackaged(cmd *cobra.Command, harness string, target packagedTarget) error {
	if _, ok := hostworkspace.EnginePath[harness]; !ok {
		return fmt.Errorf("%q has no known engine login: codex or opencode", harness)
	}
	dir, err := engineLoginDirOf(target.envFile, target.defaultDir)
	if err != nil {
		return err
	}
	staged, err := os.MkdirTemp("", "garam-engine-login-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(staged) }()
	raw, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), maxImportedLogin+1))
	switch {
	case err != nil:
		return fmt.Errorf("read the login from the standard input: %w", err)
	case len(raw) == 0:
		return errors.New("the standard input holds no login")
	case len(raw) > maxImportedLogin:
		return errors.New("the login on the standard input is too large")
	}
	if err := os.WriteFile(filepath.Join(staged, "auth.json"), raw, 0o600); err != nil {
		return err
	}
	made, err := makeDir(dir)
	if err != nil {
		return err
	}
	if made {
		if err := target.own(dir); err != nil {
			return err
		}
	}
	if err := hostworkspace.ImportLogin(harness, staged, dir); err != nil {
		return err
	}
	store := filepath.Join(dir, harness)
	if err := filepath.WalkDir(store, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return target.own(path)
	}); err != nil {
		return fmt.Errorf("give the login to the daemon's account: %w", err)
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "the %s login was copied to %s\n", harness, store)
	return err
}

// makeDir makes dir, mode 0700, where it is not there, and reports whether it made it.
func makeDir(dir string) (bool, error) {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return false, fmt.Errorf("the engine login folder %q is not a clean absolute path", dir)
	}
	if _, err := os.Lstat(dir); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}

	return true, nil
}

// ownByDaemon gives path the packaged unit's account and group, without following a link.
func ownByDaemon(path string) error {
	account, err := user.Lookup(daemonAccount)
	if err != nil {
		return fmt.Errorf("the daemon's account: %w", err)
	}
	group, err := user.LookupGroup(daemonGroup)
	if err != nil {
		return fmt.Errorf("the daemon's group: %w", err)
	}
	uid, err := strconv.Atoi(account.Uid)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(group.Gid)
	if err != nil {
		return err
	}

	return os.Lchown(path, uid, gid)
}

// engineLoginDirOf is the engine login folder the packaged daemon is started with: the last
// --engine-login-dir its settings give, in the order the unit passes them (the workspace flags, then
// the extra flags, after the start script's own), and defaultDir where they give none or there is
// no settings file.
func engineLoginDirOf(envFile, defaultDir string) (string, error) {
	f, err := os.Open(envFile)
	if errors.Is(err, fs.ErrNotExist) {
		return defaultDir, nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	// A later assignment of a variable replaces an earlier one, as systemd reads the file.
	values := map[string]string{}
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[strings.TrimSpace(key)] = unquote(strings.TrimSpace(value))
	}
	if err := lines.Err(); err != nil {
		return "", err
	}
	dir := defaultDir
	for _, key := range []string{"DAEMON_WORKSPACE_FLAGS", "DAEMON_EXTRA_FLAGS"} {
		words := strings.Fields(values[key])
		for i, word := range words {
			switch {
			case strings.HasPrefix(word, "--engine-login-dir="):
				dir = strings.TrimPrefix(word, "--engine-login-dir=")
			case word == "--engine-login-dir" && i+1 < len(words):
				dir = words[i+1]
			}
		}
	}

	return dir, nil
}

// unquote takes the double or single quotes around a whole value away.
func unquote(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}

	return value
}
