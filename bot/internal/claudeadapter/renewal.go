package claudeadapter

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

const (
	// renewalLock is what Claude Code (2.1.354) holds in the folder of its login while it renews the login.
	// It dates it anew every five seconds, so one that was not dated for renewalStale was left behind, as was
	// one dated ahead by more than two clocks of a machine differ.
	renewalLock  = ".oauth_refresh.lock"
	renewalStale = 12 * time.Second
	renewalAhead = 2 * time.Second
	// renewalWait is longer than Claude Code goes on with a renewal, half a minute.
	renewalWait = 35 * time.Second
	renewalPoll = 20 * time.Millisecond
)

// afterRenewal is ctx for a run of the harness: it ends once ctx did and no login of the place's is being
// renewed. A run that is asked to end waits two seconds for the answer to its renewal, and with a provider
// that takes longer the login would be lost to every Bot of the account.
func afterRenewal(ctx context.Context) (context.Context, context.CancelFunc) {
	run, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() {
		defer cancel()
		limit := time.After(renewalWait)
		for renewing(os.Getenv(loginDirVariable)) {
			select {
			case <-run.Done():
				return
			case <-limit:
				return
			case <-time.After(renewalPoll):
			}
		}
	})

	return run, func() {
		stop()
		cancel()
	}
}

// renewing reports whether a run of the harness, this one or another of the account, renews the login
// kept in dir, empty where the place keeps none.
func renewing(dir string) bool {
	if dir == "" {
		return false
	}
	lock, err := os.Stat(filepath.Join(dir, renewalLock))
	if err != nil {
		return false
	}
	age := time.Since(lock.ModTime())

	return age > -renewalAhead && age < renewalStale
}
