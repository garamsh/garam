package app_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

func TestPlatformOf_LinuxAloneRunsBots(t *testing.T) {
	assert.Equal(t, app.Platform{OS: "linux", BotsHere: true}, app.PlatformOf("linux"))
	for _, goos := range []string{"darwin", "windows"} {
		assert.Equal(t, app.Platform{OS: goos, NoBots: app.NoBotsNotYet}, app.PlatformOf(goos))
	}
}

// A unit left enabled is what Linux would start: where no bot runs,
// systemctl is never reached.
func TestStartUnrunDaemon_WithNoRunnerStartsNothing(t *testing.T) {
	s := app.NewDaemonService(app.NoRunner{}, app.DaemonFolders{})

	app.StartUnrunDaemon(t.Context(), s)

	assert.Equal(t, app.StartFailed, s.Start(t.Context()).Outcome)
}

func TestPlatformService_SaysThatAMacCameToRunBotsAndThatItRunsThemNoMore(t *testing.T) {
	s := app.NewPlatformService(app.PlatformOf("darwin"))

	s.SetNoBots(app.NoBotsNotSetUp, "")
	notSetUp := s.Platform(t.Context())
	assert.Equal(t, app.Platform{OS: "darwin", NoBots: app.NoBotsNotSetUp}, notSetUp)
	s.SetBotsHere(true)
	assert.Equal(t, app.Platform{OS: "darwin", BotsHere: true, BotsApart: true}, s.Platform(t.Context()))
	s.SetBotsHere(false)
	assert.Equal(t, notSetUp, s.Platform(t.Context()))
}
