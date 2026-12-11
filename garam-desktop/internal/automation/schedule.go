package automation

import (
	"slices"
	"time"
)

// Every is the shape of a Schedule.
type Every string

// The shapes of a schedule.
const (
	EveryMinutes Every = "minutes"
	EveryHours   Every = "hours"
	EveryDay     Every = "daily"
	EveryWeek    Every = "weekly"
)

// maxInterval keeps an interval well inside a time.Duration.
const maxInterval = 100_000

const timeOfDay = "15:04"

// Schedule says when an automation is due: every Interval minutes or
// hours, daily at At, or weekly on Days at At. At is "HH:MM" in the
// computer's local time.
type Schedule struct {
	Every    Every          `json:"every"`
	Interval int            `json:"interval"`
	At       string         `json:"at"`
	Days     []time.Weekday `json:"days"`
}

// normalized answers s with only what its shape has, its days sorted and
// each once, or ErrSchedule.
func (s Schedule) normalized() (Schedule, error) {
	switch s.Every {
	case EveryMinutes, EveryHours:
		if s.Interval < 1 || s.Interval > maxInterval {
			return Schedule{}, ErrSchedule
		}
		return Schedule{Every: s.Every, Interval: s.Interval}, nil
	case EveryDay, EveryWeek:
		at, err := time.Parse(timeOfDay, s.At)
		if err != nil {
			return Schedule{}, ErrSchedule
		}
		n := Schedule{Every: s.Every, At: at.Format(timeOfDay)}
		if s.Every == EveryDay {
			return n, nil
		}
		n.Days = slices.Compact(slices.Sorted(slices.Values(s.Days)))
		if len(n.Days) == 0 || n.Days[0] < time.Sunday || n.Days[len(n.Days)-1] > time.Saturday {
			return Schedule{}, ErrSchedule
		}
		return n, nil
	}
	return Schedule{}, ErrSchedule
}

func (s Schedule) equal(o Schedule) bool {
	return s.Every == o.Every && s.Interval == o.Interval && s.At == o.At && slices.Equal(s.Days, o.Days)
}

// due answers the due time that a normalized s has after since and not
// after now, and false for none. Of several it answers one that stands
// for all, so that what was missed fires once: an interval keeps its
// beat from since, and a time of day answers now. now's location is the
// local time.
func (s Schedule) due(since, now time.Time) (time.Time, bool) {
	switch s.Every {
	case EveryMinutes, EveryHours:
		step := s.step()
		beats := now.Sub(since) / step
		return since.Add(beats * step), beats > 0
	}
	next := s.next(since.In(now.Location()))
	return now, !next.After(now)
}

// upcoming answers when a normalized s fires next: its first due time
// after since, or now where that has come and waits for a firing.
func (s Schedule) upcoming(since, now time.Time) time.Time {
	var first time.Time
	switch s.Every {
	case EveryMinutes, EveryHours:
		first = since.Add(s.step()).In(now.Location())
	default:
		first = s.next(since.In(now.Location()))
	}
	if first.Before(now) {
		return now
	}
	return first
}

// step answers the interval of an EveryMinutes or EveryHours s.
func (s Schedule) step() time.Duration {
	unit := time.Minute
	if s.Every == EveryHours {
		unit = time.Hour
	}
	return time.Duration(s.Interval) * unit
}

// next answers the first due time of day of s after since, in since's
// location.
func (s Schedule) next(since time.Time) time.Time {
	at, err := time.Parse(timeOfDay, s.At)
	if err != nil {
		panic(err) // normalized parsed it.
	}
	year, month, day := since.Date()
	// A week from since holds every weekday, and the eighth day since's
	// own again.
	for i := range 8 {
		// Noon exists on every day, so it names the day's weekday.
		noon := time.Date(year, month, day+i, 12, 0, 0, 0, since.Location())
		if s.Every == EveryWeek && !slices.Contains(s.Days, noon.Weekday()) {
			continue
		}
		due := time.Date(year, month, day+i, at.Hour(), at.Minute(), 0, 0, since.Location())
		if due.After(since) {
			return due
		}
	}
	panic("a schedule has a day within a week")
}
