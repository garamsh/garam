package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// launchPrefix begins the variables that garam's launcher gives a daemon it starts (garam ADR-0395,
// garam-launch/internal/launch/contract.go).
const launchPrefix = "GARAM_LAUNCH_"

// launched is the daemon's side of the launcher that started it: the marks it leaves of its run in dir, by
// which the launcher tells whether the version starts and goes on, and what a version on trial goes by. A
// daemon that no launcher started leaves none.
type launched struct {
	dir, tool string
	// trial is how long the version has to run on yet, where onTrial.
	onTrial bool
	trial   time.Duration
	// wasReady is whether the version on trial started before.
	wasReady bool
	// before and beforeDir are the version the launcher may go back to, and its folder.
	before, beforeDir string
	passed            atomic.Bool
	began             time.Time
	log               *slog.Logger
}

// newLaunched reads what the launcher says in the environment, and takes it out: what the daemon starts was
// started by no launcher.
func newLaunched(log *slog.Logger) *launched {
	given := map[string]string{}
	for _, v := range os.Environ() {
		if name, value, _ := strings.Cut(v, "="); strings.HasPrefix(name, launchPrefix) {
			given[strings.TrimPrefix(name, launchPrefix)] = value
			_ = os.Unsetenv(name)
		}
	}
	l := &launched{dir: given["RUN"], tool: given["TOOL"], began: time.Now(), log: log}
	if left, err := strconv.Atoi(given["TRIAL"]); err == nil && l.dir != "" {
		l.onTrial, l.trial = true, time.Duration(left)*time.Second
		l.before, l.beforeDir, l.wasReady = given["BEFORE"], given["BEFORE_DIR"], given["WAS_READY"] != ""
	}

	return l
}

// ready marks that the daemon has started, before it begins anything that writes more than its start did: the
// data of a version that was never ready is put back whole, so such a one does not go on unmarked. From then on
// it is watched for the rest of its trial, until ctx ends.
func (l *launched) ready(ctx context.Context) error {
	if l.dir == "" {
		return nil
	}
	if err := l.mark("ready", ""); err != nil {
		err = fmt.Errorf("tell the launcher that the daemon is ready: %w", err)
		if l.onTrial && !l.wasReady {
			return err
		}
		l.log.Error("the daemon goes on", "error", err)
	}
	if l.onTrial {
		go l.pass(ctx)
	}

	return nil
}

func (l *launched) pass(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(l.trial - time.Since(l.began)):
	}
	if err := l.mark("passed", ""); err != nil {
		l.log.Error("the launcher is not told that this version has passed its trial", "error", err)
		return
	}
	l.passed.Store(true)
	l.log.Info("this version of the daemon has passed its trial")
	if out, err := exec.CommandContext(ctx, l.tool, "settle").CombinedOutput(); err != nil { //nolint:gosec // the launcher names itself
		l.log.Warn("the launcher does not tidy up after the trial; it does at the next start", "error", err, "said", string(out))
	}
}

// ends marks that the daemon was told to end, and for how long it ran.
func (l *launched) ends() {
	if l.dir == "" {
		return
	}
	if err := l.mark("ended", strconv.Itoa(int(time.Since(l.began).Seconds()))); err != nil {
		l.log.Error("the launcher is not told that the daemon was asked to end; it counts as a failure of its version", "error", err)
	}
}

// runs is the version that what the daemon starts is of, and its folder: the one before while its own is on
// trial, so that going back meets nothing newer than itself, and none given for its own.
func (l *launched) runs() (version, dir string) {
	if l == nil || l.passed.Load() {
		return "", ""
	}

	return l.before, l.beforeDir
}

// mark leaves the mark name, on the disk before it returns.
func (l *launched) mark(name, content string) error {
	f, err := os.OpenFile(filepath.Join(l.dir, name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	dir, err := os.Open(l.dir)
	if err != nil {
		return err
	}

	return errors.Join(dir.Sync(), dir.Close())
}
