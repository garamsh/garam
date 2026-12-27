package daemon

import (
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// memoryStopSlack is how long after a task ended something ended for memory is still its: the runner
// looks at the conversation's group a little after the kernel ends something of it, and a message's
// times are whole seconds.
const memoryStopSlack = 2 * time.Second

// memoryStopLook is how long a message that just failed for no known reason
// waits to be asked about again: longer than the runner takes to look.
const memoryStopLook = 300 * time.Millisecond

// tellMemoryStops says of a done message what was ended for memory while its task ran (MSG-18). What
// cannot be read is not told of: the message is answered all the same.
func (h *handler) tellMemoryStops(name string, m *v1alpha1.Message) {
	if h.memory == nil || m.StartedAt == nil || m.DoneAt == nil {
		return
	}
	h.readStops(name, m)
	if m.Outcome == v1alpha1.OutcomeFailed && m.Reason == "" && time.Since(*m.DoneAt) < memoryStopSlack {
		time.Sleep(memoryStopLook)
		h.readStops(name, m)
	}
}

func (h *handler) readStops(name string, m *v1alpha1.Message) {
	stops, err := h.memory.MemoryStops(name)
	if err != nil {
		h.log.Warn("what was ended for memory is not read", "bot", name, "error", err)
		return
	}
	tellStops(m, stops)
}

// tellStops adds to the done message m what of stops fell within its task.
func tellStops(m *v1alpha1.Message, stops []hostworkspace.MemoryStop) {
	for _, stop := range stops {
		if stop.At.Before(*m.StartedAt) || stop.At.After(m.DoneAt.Add(memoryStopSlack)) {
			continue
		}
		switch stop.Kind {
		case hostworkspace.MemoryStopCommand:
			m.StoppedForMemory = true
		case hostworkspace.MemoryStopTurn:
			// A task that went on after it, or that failed for a reason already known, keeps that.
			if m.Outcome == v1alpha1.OutcomeFailed && m.Reason == "" {
				m.Reason = v1alpha1.ReasonOutOfMemory
			}
		}
	}
}
