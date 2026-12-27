package daemon

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

func TestTellStops_SaysWhatWasEndedWhileTheTaskRan(t *testing.T) {
	started := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	done := started.Add(time.Minute)
	command := func(at time.Time) hostworkspace.MemoryStop {
		return hostworkspace.MemoryStop{At: at, Kind: hostworkspace.MemoryStopCommand}
	}
	turn := func(at time.Time) hostworkspace.MemoryStop {
		return hostworkspace.MemoryStop{At: at, Kind: hostworkspace.MemoryStopTurn}
	}
	for _, test := range []struct {
		name    string
		outcome string
		reason  string
		stops   []hostworkspace.MemoryStop
		command bool
		want    string
	}{
		{name: "a command of a task that went on", outcome: v1alpha1.OutcomeDone, stops: []hostworkspace.MemoryStop{command(started.Add(time.Second))}, command: true},
		{name: "a turn that failed", outcome: v1alpha1.OutcomeFailed, stops: []hostworkspace.MemoryStop{turn(done.Add(time.Second))}, want: v1alpha1.ReasonOutOfMemory},
		{name: "a task that went on after it", outcome: v1alpha1.OutcomeDone, stops: []hostworkspace.MemoryStop{turn(started)}},
		{name: "a failure that has its reason", outcome: v1alpha1.OutcomeFailed, reason: v1alpha1.ReasonSignInLost, stops: []hostworkspace.MemoryStop{turn(started)}, want: v1alpha1.ReasonSignInLost},
		{name: "another task's", outcome: v1alpha1.OutcomeFailed, stops: []hostworkspace.MemoryStop{
			command(started.Add(-time.Second)), turn(done.Add(memoryStopSlack + time.Second)),
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := v1alpha1.Message{Outcome: test.outcome, Reason: test.reason, StartedAt: &started, DoneAt: &done}

			tellStops(&m, test.stops)

			assert.Equal(t, test.command, m.StoppedForMemory)
			assert.Equal(t, test.want, m.Reason)
		})
	}
}
