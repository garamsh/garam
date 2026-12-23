package accounts

import (
	"cmp"
	"reflect"
	"slices"
	"time"
)

// The windows a usage limit is known to count over.
const (
	WindowFiveHour = "fiveHour"
	WindowWeek     = "week"
)

// Usage is what an account's engine last said of one of its usage limits.
type Usage struct {
	Window string `json:"window"`
	// Percent is how much of it was used, nil where the engine named none.
	Percent *float64 `json:"percent,omitempty"`
	Limited bool     `json:"limited,omitempty"`
	// ResetsAt is when the window begins anew, nil where the engine named none.
	ResetsAt *time.Time `json:"resetsAt,omitempty"`
	AsOf     time.Time  `json:"asOf"`
}

// holds reports whether what was said is still of the window that runs at now.
func (u Usage) holds(now time.Time) bool {
	if u.ResetsAt != nil {
		return u.ResetsAt.After(now)
	}
	length := 7 * 24 * time.Hour
	if u.Window == WindowFiveHour {
		length = 5 * time.Hour
	}

	return now.Sub(u.AsOf) < length
}

func holding(said []Usage, now time.Time) []Usage {
	var held []Usage
	for _, u := range said {
		if u.holds(now) {
			held = append(held, u)
		}
	}

	return held
}

// Used keeps what the account's engine said of its usage limits, and answers whether it is news. A window
// the engine did not name stays as it was last said. One it named with no value is not reached: that lifts
// what said it was, and leaves an earlier value.
func (s *Store) Used(harness, id string, said []Usage) (news bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return false, err
	}
	if !slices.ContainsFunc(list, func(a Account) bool { return a.ID == id }) {
		return false, ErrNotFound
	}
	if s.Dir(harness) == "" {
		// The place has nowhere to keep what it knows of the engine's own login.
		return false, nil
	}
	m := s.readMeta(harness, id)
	was := holding(m.Usage, s.now())
	now := slices.Clone(was)
	for _, u := range said {
		i := slices.IndexFunc(now, func(k Usage) bool { return k.Window == u.Window })
		switch {
		case u.Percent == nil && !u.Limited:
			if i >= 0 && now[i].Limited {
				now = slices.Delete(now, i, i+1)
			}
		case !u.holds(s.now()):
		case i >= 0:
			now[i] = u
		default:
			now = append(now, u)
		}
	}
	slices.SortStableFunc(now, func(a, b Usage) int {
		return cmp.Or(cmp.Compare(windowRank(a.Window), windowRank(b.Window)), cmp.Compare(a.Window, b.Window))
	})
	m.Usage = now
	if err := s.writeMeta(harness, id, m); err != nil {
		return false, err
	}

	return !slices.EqualFunc(was, now, func(a, b Usage) bool {
		a.AsOf, b.AsOf = time.Time{}, time.Time{}
		return reflect.DeepEqual(a, b)
	}), nil
}

// windowRank puts the shorter of the known windows first and a window that is not known last.
func windowRank(window string) int {
	if i := slices.Index([]string{WindowFiveHour, WindowWeek}, window); i >= 0 {
		return i
	}

	return 2
}
