package remote

import (
	"cmp"
	"fmt"
	"time"
)

// Span is a time in which a bot is known to have run isolated and
// without an organization, as its chat has it. What was said in none of
// its spans stays on this PC (ADR-0457 decision 21).
type Span struct {
	ID int64
	// After and Through are places of the hub's messages, and Began and
	// Till times in milliseconds. A message is of the span by both: a place
	// may be given again, and a clock may be set.
	After, Through, Began, Till int64
	// Looked is the time of the look that the span was first seen at, 0 for
	// not known. Began is 0 where it is not known when it began.
	Looked int64
	// Run is the Bot's.
	Run string
}

// Look is one look at which bots the devices may know of.
type Look struct {
	At, Place int64
	Run       string
}

// Sees answers a bot's last span once now saw it, last being nil where it
// has none. It is another span, without an ID, where the bot may have run
// otherwise since the last one: what was said between them is in neither.
// A bot that was not there at the look before, nil for none, is known from
// that look on, and any other without a span from now on.
func (now Look) Sees(b Bot, last *Span, before *Look) Span {
	switch {
	case last == nil && before != nil && b.Run != "" && b.Run == before.Run:
		return Span{After: before.Place, Through: now.Place, Began: before.At, Till: now.At, Looked: now.At, Run: b.Run}
	case last == nil:
		return Span{After: now.Place, Through: now.Place, Till: now.At, Looked: now.At, Run: b.Run}
	case b.Run != "" && b.Run == last.Run:
		same := *last
		same.Through, same.Till = max(last.Through, now.Place), max(last.Till, now.At)
		return same
	}
	// A time out of order is of a clock that was set.
	since := b.Since.UnixMilli()
	if b.Run == "" || b.Since.IsZero() || since <= last.Till || since > now.At {
		return Span{After: max(last.Through, now.Place), Through: max(last.Through, now.Place), Till: now.At, Looked: now.At, Run: b.Run}
	}
	return Span{After: last.Through, Through: max(last.Through, now.Place), Began: since, Till: now.At, Looked: now.At, Run: b.Run}
}

// madeShown says whether a device may be told of what a bot made at a
// time, by the bot's spans. What was asked in a turn that is told of may
// still have been made after its bot ran isolated no more.
func madeShown(spans []Span, at time.Time, now int64) bool {
	made := at.UnixMilli()
	for i, one := range spans {
		from := cmp.Or(one.Began, one.Looked)
		switch {
		case from == 0:
			// Nothing says what is of it.
		case made < from:
			return false
		case made <= one.Till || i == len(spans)-1 && made > now:
			return true
		}
	}
	return false
}

// standing is what a chat's message is to the devices.
type standing int

const (
	// standsLater is a message newer than the last look.
	standsLater standing = iota
	standsShown
	standsHere
)

// stands answers what a message at a place, said at a time, is. Where it
// stays here, line names the one line in the place of all that stays with
// it.
func stands(spans []Span, place int64, at time.Time, now int64) (is standing, line string) {
	said := at.UnixMilli()
	for i, one := range spans {
		switch last := i == len(spans)-1; {
		case place <= one.After || said < one.Began:
			return standsHere, fmt.Sprint("line ", one.ID)
		case last && (place > one.Through || said > one.Till && said <= now):
			return standsLater, ""
		case last || place <= one.Through && said <= one.Till:
			return standsShown, ""
		}
	}
	return standsLater, ""
}
