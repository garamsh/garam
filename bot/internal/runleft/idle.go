package runleft

import (
	"context"
	"sync"
	"time"
)

// idleEvery is how often ReapIdle looks.
const idleEvery = 200 * time.Millisecond

// own keeps ReapIdle from collecting a process that this one started and waits for.
var own struct {
	sync.Mutex
	started bool
}

// Starting is called before this process starts one that it waits for. ReapIdle collects nothing from
// then on: Reap does, after each run.
func Starting() {
	own.Lock()
	defer own.Unlock()
	own.started = true
}

// ReapIdle reaps until ctx ends or Starting is called. It is for a program whose sandbox serves as a
// computer: it starts no engine there, and what others detach becomes its child and would stay a
// zombie, which whoever looks for it in /proc takes for one that runs.
func ReapIdle(ctx context.Context) {
	tick := time.NewTicker(idleEvery)
	defer tick.Stop()
	for reapUnlessStarted() {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// reapUnlessStarted is one turn of ReapIdle, false once this process has started one.
func reapUnlessStarted() bool {
	own.Lock()
	defer own.Unlock()
	if own.started {
		return false
	}
	Reap(0)

	return true
}
