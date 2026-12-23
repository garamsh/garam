package usage

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"
)

const (
	// podsReadEvery is how often Run lists the Pods, well inside a report's period, so a Pod that is gone
	// before its first event arrives is remembered.
	podsReadEvery = 30 * time.Second
	// podsReadFloor is the least time between two lists, however many unknown UIDs arrive.
	podsReadFloor = 5 * time.Second
	// PodsKept is how long a Pod is remembered after the last list that held it: an event arrives minutes
	// after the calls it counts, and the gateway holds one a sink did not take.
	PodsKept = time.Hour
	// MaxPods bounds the Pods remembered, and apart from them the UIDs known to name none: past it the
	// longest unseen are forgotten.
	MaxPods = 10000
	// maxUID bounds a workspace read as a Pod UID, which is a UUID.
	maxUID = 64
)

// PodsConfig is what a Pods is made from.
type PodsConfig struct {
	// List answers the Pods of this release's workspaces, by UID, with the Bot each one's labels name.
	List func(ctx context.Context) (map[string]Workspace, error)
	Log  *slog.Logger
	// Now is time.Now when nil.
	Now func() time.Time
	// Wait waits d or until ctx ends: a timer when nil.
	Wait func(ctx context.Context, d time.Duration) error
}

// Pods answers the Bot the Pod of a UID runs, which is how the gateway names a workspace, and remembers
// the Pods it listed for a while after they are gone (operator ADR 0132).
type Pods struct {
	cfg PodsConfig

	// reading holds one list at a time and guards readAt, when the last one started.
	reading sync.Mutex
	readAt  time.Time
	// failed is the number of the last list that failed, with failure.
	failed  uint64
	failure error

	mu sync.Mutex
	// started and listed number the lists: the last one begun, and the last one that answered.
	started, listed uint64
	held            map[string]heldPod
	// absent are the UIDs a list begun after their event did not hold, and when that was.
	absent map[string]time.Time
}

type heldPod struct {
	workspace Workspace
	seen      time.Time
}

// NewPods returns a Pods under cfg, holding none until it lists.
func NewPods(cfg PodsConfig) *Pods {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Wait == nil {
		cfg.Wait = waitFor
	}
	return &Pods{cfg: cfg, held: map[string]heldPod{}, absent: map[string]time.Time{}}
}

func waitFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Run lists the Pods, and again every podsReadEvery, until ctx ends.
func (p *Pods) Run(ctx context.Context) error {
	for {
		p.reading.Lock()
		err := p.read(ctx)
		p.reading.Unlock()
		if err != nil && ctx.Err() == nil {
			p.cfg.Log.Warn("the workspaces' Pods were not listed for the usage events", "error", err)
		}
		if err := p.cfg.Wait(ctx, podsReadEvery); err != nil {
			return err
		}
	}
}

// mark is taken as events arrive: a list begun after it can hold every Pod those events name.
func (p *Pods) mark() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.started
}

// lookup answers the Bot the Pod of uid runs, listing the Pods where uid is not remembered and no list
// begun since mark answered. Where one begun since mark failed, it answers that failure and lists no
// more, so the events of one post wait for one list.
func (p *Pods) lookup(ctx context.Context, uid string, mark uint64) (Workspace, bool, error) {
	if len(uid) > maxUID {
		return Workspace{}, false, nil
	}
	if w, ok, known := p.remembered(uid, mark); known {
		return w, ok, nil
	}
	p.reading.Lock()
	defer p.reading.Unlock()
	// Another lookup may have listed while this one waited.
	if w, ok, known := p.remembered(uid, mark); known {
		return w, ok, nil
	}
	if p.failed > mark {
		return Workspace{}, false, p.failure
	}
	if err := p.read(ctx); err != nil {
		return Workspace{}, false, err
	}
	w, ok, _ := p.remembered(uid, mark)
	return w, ok, nil
}

// remembered answers uid from what the lists held, and false as known where only another list can tell.
func (p *Pods) remembered(uid string, mark uint64) (w Workspace, ok, known bool) {
	now := p.cfg.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	if pod, held := p.held[uid]; held && now.Sub(pod.seen) <= PodsKept {
		return pod.workspace, true, true
	}
	if at, absent := p.absent[uid]; absent && now.Sub(at) <= PodsKept {
		return Workspace{}, false, true
	}
	if p.listed <= mark {
		return Workspace{}, false, false
	}
	p.absent[uid] = now
	forget(p.absent, func(at time.Time) time.Time { return at }, now)
	return Workspace{}, false, true
}

// read lists the Pods, no sooner than podsReadFloor after the last list began. The caller holds reading.
func (p *Pods) read(ctx context.Context) error {
	if d := podsReadFloor - p.cfg.Now().Sub(p.readAt); d > 0 {
		if err := p.cfg.Wait(ctx, d); err != nil {
			return err
		}
	}
	p.readAt = p.cfg.Now()
	p.mu.Lock()
	p.started++
	number := p.started
	p.mu.Unlock()
	pods, err := p.cfg.List(ctx)
	if err != nil {
		p.failed, p.failure = number, err
		return err
	}
	now := p.cfg.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.listed = number
	for uid, w := range pods {
		p.held[uid] = heldPod{workspace: w, seen: now}
		delete(p.absent, uid)
	}
	forget(p.held, func(pod heldPod) time.Time { return pod.seen }, now)
	return nil
}

// forget drops the entries older than PodsKept, and past MaxPods the longest unseen.
func forget[V any](m map[string]V, at func(V) time.Time, now time.Time) {
	maps.DeleteFunc(m, func(_ string, v V) bool { return now.Sub(at(v)) > PodsKept })
	over := len(m) - MaxPods
	if over <= 0 {
		return
	}
	uids := slices.SortedFunc(maps.Keys(m), func(a, b string) int { return at(m[a]).Compare(at(m[b])) })
	for _, uid := range uids[:over] {
		delete(m, uid)
	}
}
