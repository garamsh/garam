package presence_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/presence"
)

// ready is a bot that takes tasks and has none.
func ready() place.Bot {
	return place.Bot{Name: "scout", Available: &place.Availability{Status: "True", Reason: "Available"}}
}

// busy is ready with a task in hand.
func busy() place.Bot {
	b := ready()
	b.Activity.Current = &v1alpha1.CurrentTask{Summary: "a private first line"}
	return b
}

// blocked is busy refusing tasks for reason.
func blocked(reason string) place.Bot {
	b := busy()
	b.Available = &place.Availability{Status: "False", Reason: reason}
	return b
}

func TestStateOf(t *testing.T) {
	unresponsive := blocked("Unresponsive")
	unresponsive.Fault = place.Unresponsive
	stopped := busy()
	stopped.Stopped = true
	unreported := busy()
	unreported.Available = nil

	type test struct {
		name  string
		bot   place.Bot
		facts presence.Facts
		want  presence.State
	}
	tests := []test{
		{"a silent daemon, whatever was in hand", busy(), presence.Facts{Silent: true}, presence.Offline},
		{"an unresponsive bot with a task", unresponsive, presence.Facts{}, presence.Offline},
		{"a stopped bot", stopped, presence.Facts{}, presence.Offline},
		{"a bot switched off at garam", busy(), presence.Facts{Off: true}, presence.Offline},
		{"a bot the daemon says nothing of", unreported, presence.Facts{}, presence.Offline},
		{"a task in hand", busy(), presence.Facts{}, presence.Working},
		{"a task waiting for an answer or a permission", busy(), presence.Facts{Waiting: true}, presence.Online},
		{"a task that is another workspace's", busy(), presence.Facts{Elsewhere: true}, presence.Online},
		{"no task", ready(), presence.Facts{}, presence.Online},
	}
	for _, reason := range []string{
		"WaitingForWorkspace", "WaitingForGateway", "MessageSourceUnavailable", "NoMessageSource",
		"NoWorkspace", "HarnessMismatch", "AdapterUnavailable", "AuthExhausted", "EgressLimit",
		"DiskFull", "Starting", "Stopped", "Queued", "Failed", place.ReasonBotInvalid,
	} {
		tests = append(tests, test{reason, blocked(reason), presence.Facts{}, presence.Offline})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, presence.StateOf(tt.bot, tt.facts))
		})
	}
}
