package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

type daemonSays struct {
	SeatPlace
	status place.DaemonStatus
	err    error
}

func (d daemonSays) Daemon(context.Context) (place.DaemonStatus, error) { return d.status, d.err }

// A letter goes with no allow only to a bot the daemon says is isolated
// (ADR-0453), so what does not say counts as not.
func TestIsolatedBots(t *testing.T) {
	cases := map[string]struct {
		seats SeatPlace
		want  bool
	}{
		"no sandbox off": {daemonSays{status: place.DaemonStatus{DeveloperModeKnown: true}}, true},
		"developer mode": {daemonSays{status: place.DaemonStatus{DeveloperModeKnown: true, DeveloperMode: true}}, false},
		"does not say":   {daemonSays{}, false},
		"cannot be read": {daemonSays{err: errors.New("down")}, false},
		"no daemon":      {nil, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, isolatedBots(tc.seats)(t.Context(), "mira"))
		})
	}
}
