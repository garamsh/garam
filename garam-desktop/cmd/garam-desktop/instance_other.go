//go:build !linux

package main

import (
	"os"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/folders"
	"github.com/garamsh/garam/garam-desktop/internal/instance"
)

// claimInstance makes this launch the one app of its account, or hands
// args to the app that is it (internal/instance). Windows starts a
// process for each address opened; macOS tells the app that runs, and
// starts one only from a command line. No launcher watches a run here,
// so joins says nothing.
func claimInstance(links *app.Links, args []string, _ bool) (handed bool, err error) {
	dir, err := folders.Run(folders.Env{Getenv: os.Getenv, Home: os.UserHomeDir})
	if err != nil {
		return false, err
	}
	handed, _, err = instance.Claim(dir, args, instanceWait, links.Launched)
	return handed, err
}

// instanceWait is how long a later launch waits for the app that runs.
const instanceWait = 5 * time.Second

// followInstance is for an app that takes a running one's place, which
// only the Linux package's update does.
func followInstance(*app.Links) {}

func sayNotAnswering(string) {}
