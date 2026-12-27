package accounts

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"
)

// The windows a usage limit is known to count over.
const (
	WindowFiveHour = "fiveHour"
	WindowWeek     = "week"
	// WindowMonth is thirty days, what Codex counts a free account's limit over.
	WindowMonth = "month"
)

// windows are the known windows, the shorter first, and how long each is.
var windows = []struct {
	name   string
	length time.Duration
}{{WindowFiveHour, 5 * time.Hour}, {WindowWeek, UnnamedWindow}, {WindowMonth, 30 * 24 * time.Hour}}

// UnnamedWindow is the longest a limit rests an account where its engine did not say which window it is
// of: a week.
const UnnamedWindow = 7 * 24 * time.Hour

// WindowLength is how long the window of a usage limit is, none for one that is not known.
func WindowLength(window string) time.Duration {
	for _, w := range windows {
		if w.name == window {
			return w.length
		}
	}

	return 0
}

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

// holds reports whether what was said is still of the window that runs at now, which began before it was
// said and so ends within the window's length.
func (u Usage) holds(now time.Time) bool {
	return now.Before(u.AsOf.Add(WindowLength(u.Window))) && (u.ResetsAt == nil || u.ResetsAt.After(now))
}

// usageBook is what the engines said of the accounts of one harness.
type usageBook struct {
	said map[string][]Usage
	// written is what the file says, and kept is false while that is not enough of said.
	written map[string][]Usage
	kept    bool
}

// staleAfter is how much older the file may say a value is than it is. One with no reset is held by its
// age, so a daemon started again would drop it early.
const staleAfter = 10 * time.Minute

// fresh reports whether the file says the values of the account, each no older than staleAfter.
func (b *usageBook) fresh(id string) bool {
	return sameUsage(b.written[id], b.said[id]) && !slices.ContainsFunc(b.said[id], func(u Usage) bool {
		i := slices.IndexFunc(b.written[id], func(w Usage) bool { return w.Window == u.Window })
		return u.AsOf.Sub(b.written[id][i].AsOf) > staleAfter
	})
}

// sameUsage reports whether a and b say the same, whenever each was said.
func sameUsage(a, b []Usage) bool {
	return slices.EqualFunc(a, b, func(a, b Usage) bool {
		a.AsOf, b.AsOf = time.Time{}, time.Time{}
		return reflect.DeepEqual(a, b)
	})
}

// usagePath is the file of what is known of the harness's accounts' usage. No account has a dot in its name.
func (s *Store) usagePath(harness string) string { return filepath.Join(s.Dir(harness), ".usage") }

// usageLocked is the harness's book, read from its file the first time. s.mu is held.
func (s *Store) usageLocked(harness string) *usageBook {
	if b := s.usage[harness]; b != nil {
		return b
	}
	b := &usageBook{said: map[string][]Usage{}, kept: true}
	if s.Dir(harness) != "" {
		if raw, err := os.ReadFile(s.usagePath(harness)); err == nil && json.Unmarshal(raw, &b.said) != nil {
			b.said = map[string][]Usage{}
		}
	}
	b.written = maps.Clone(b.said)
	s.usage[harness] = b

	return b
}

// usageOfLocked is what still holds of what was said of the account. s.mu is held.
func (s *Store) usageOfLocked(harness, id string) []Usage {
	var held []Usage
	for _, u := range s.usageLocked(harness).said[id] {
		if u.holds(s.now()) {
			held = append(held, u)
		}
	}

	return held
}

// Used takes what the account's engine said of its usage limits, and answers whether it is news. It writes
// nothing: KeepUsage does. A window the engine did not name stays as it was last said. One it named with
// no value is not reached: that lifts what said it was, and leaves an earlier value. A window that is not
// known is left out, and one said to begin anew later than its length allows does so then.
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
	was := s.usageOfLocked(harness, id)
	var now []Usage
	for _, w := range windows {
		i := slices.IndexFunc(was, func(u Usage) bool { return u.Window == w.name })
		for _, u := range said {
			if u.Window != w.name {
				continue
			}
			if end := u.AsOf.Add(w.length); u.ResetsAt != nil && u.ResetsAt.After(end) {
				u.ResetsAt = &end
			}
			switch {
			case u.Percent == nil && !u.Limited:
				if i >= 0 && was[i].Limited {
					i = -1
				}
			case u.holds(s.now()):
				now, i = append(now, u), -1
			}
		}
		if i >= 0 {
			now = append(now, was[i])
		}
	}
	b := s.usageLocked(harness)
	b.said[id] = now
	b.kept = b.kept && b.fresh(id)

	return !sameUsage(was, now), nil
}

// forgetUsageLocked drops what was said of the account. s.mu is held.
func (s *Store) forgetUsageLocked(harness, id string) {
	if b := s.usageLocked(harness); len(b.said[id]) > 0 {
		delete(b.said, id)
		b.kept = false
	}
}

// KeepUsage writes what Used took and was not written yet, so that a daemon started again knows it. The
// store is not held while it writes, and neither should its caller hold anything.
func (s *Store) KeepUsage(harness string) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	s.mu.Lock()
	b := s.usageLocked(harness)
	if b.kept || s.Dir(harness) == "" {
		// A place with no folder of further accounts has nowhere to keep it.
		s.mu.Unlock()
		return nil
	}
	raw, err := json.Marshal(b.said)
	// Before the write: what is said meanwhile is compared with what the file will say.
	b.written, b.kept = maps.Clone(b.said), true
	s.mu.Unlock()
	if err == nil {
		err = os.MkdirAll(s.Dir(harness), 0o700)
	}
	if err == nil {
		err = writeWhole(s.usagePath(harness), raw)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		b.kept = false
	}

	return err
}
