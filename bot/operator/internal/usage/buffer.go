package usage

import (
	"sync"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
)

// MaxHeld bounds the events held for the reports: past it the oldest are dropped and counted, so a
// garam that does not take reports cannot grow the connector.
const MaxHeld = 10000

// Buffer holds the events taken until a report garam accepted carried them (REP-14). It is the
// declarations domain's Usage. It remembers the source and id of the last MaxHeld events accepted, so one
// the gateway posts again is not reported again.
type Buffer struct {
	changed chan struct{}

	mu      sync.Mutex
	seq     int64
	held    []heldEvent
	dropped int
	// seen holds the source and id of each event held or in accepted, so one posted again is left out.
	seen     map[eventKey]bool
	accepted []eventKey
}

type heldEvent struct {
	seq   int64
	event connection.UsageEvent
}

type eventKey struct{ source, id string }

var _ declaration.Usage = (*Buffer)(nil)

// NewBuffer returns an empty Buffer.
func NewBuffer() *Buffer {
	return &Buffer{changed: make(chan struct{}, 1), seen: map[eventKey]bool{}}
}

// Hold takes events, oldest first, dropping the oldest held past MaxHeld. An event held already, by its
// source and id, or accepted already, is not held again.
func (b *Buffer) Hold(events []connection.UsageEvent) {
	if len(events) == 0 {
		return
	}
	b.mu.Lock()
	for _, e := range events {
		key := eventKey{e.Source, e.ID}
		if b.seen[key] {
			continue
		}
		b.seq++
		b.seen[key] = true
		b.held = append(b.held, heldEvent{seq: b.seq, event: e})
	}
	if over := len(b.held) - MaxHeld; over > 0 {
		for _, h := range b.held[:over] {
			delete(b.seen, eventKey{h.event.Source, h.event.ID})
		}
		b.held = append([]heldEvent(nil), b.held[over:]...)
		b.dropped += over
	}
	b.mu.Unlock()
	select {
	case b.changed <- struct{}{}:
	default:
	}
}

// Pending answers the oldest events held, at most limit, the drops since the last accepted report, and
// the mark Taken takes back.
func (b *Buffer) Pending(limit int) ([]connection.UsageEvent, int, declaration.UsageMark) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := min(limit, len(b.held))
	events := make([]connection.UsageEvent, 0, n)
	var through int64
	for _, h := range b.held[:n] {
		events = append(events, h.event)
		through = h.seq
	}
	return events, b.dropped, declaration.UsageMark{Through: through, Dropped: b.dropped}
}

// Taken forgets the events up to mark.Through and the drops a report garam accepted carried.
func (b *Buffer) Taken(mark declaration.UsageMark) {
	b.mu.Lock()
	defer b.mu.Unlock()
	i := 0
	for i < len(b.held) && b.held[i].seq <= mark.Through {
		b.accepted = append(b.accepted, eventKey{b.held[i].event.Source, b.held[i].event.ID})
		i++
	}
	if over := len(b.accepted) - MaxHeld; over > 0 {
		for _, key := range b.accepted[:over] {
			delete(b.seen, key)
		}
		b.accepted = append([]eventKey(nil), b.accepted[over:]...)
	}
	b.held = append([]heldEvent(nil), b.held[i:]...)
	b.dropped = max(b.dropped-mark.Dropped, 0)
}

// Changed is signalled when events are held.
func (b *Buffer) Changed() <-chan struct{} { return b.changed }
