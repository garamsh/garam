package remote

import (
	"maps"
	"slices"
)

// Numbers is what a device keeps of the numbers of one sender: the
// Marks, and a row for each kept number that was used. Both are stored,
// and each Change says which of them to write.
type Numbers struct {
	Marks
	rows map[int64]Row
}

// Marks are the numbers of one sender that only rise.
type Marks struct {
	// Through is the highest kept number up to which every one is used
	// or has ended. This device's own words carry it as received.
	Through int64 `json:"through"`
	// Known is the highest kept number there is known to be.
	Known int64 `json:"known"`
	// Live and Latest are the highest numbers taken of those classes.
	Live   int64 `json:"live"`
	Latest int64 `json:"latest"`
	// Received is up to which the other device has this one's kept
	// words, which then need not be kept.
	Received int64 `json:"received"`
}

// Row is one kept number that was used or has ended. The caller stores
// the receipt it gave beside it, and finds that by the number and never
// by the word's ID.
type Row struct {
	Number int64 `json:"number"`
	// ID is the word's, nil where none could be read.
	ID *RandomID `json:"id,omitempty"`
	// Until is when the envelope ends, after which none of this number
	// is opened any longer.
	Until int64 `json:"until"`
	// Ended says that the number ended and no word came.
	Ended bool `json:"ended,omitempty"`
}

// Change is all that an envelope changes of the Numbers of its sender.
// It is stored in one transaction with what the word did and the
// receipt, and only then applied.
type Change struct {
	Marks Marks `json:"marks"`
	// Put are rows to write, over those with the same number.
	Put []Row `json:"put,omitempty"`
	// Forget are the numbers whose rows, with their receipts, are
	// deleted.
	Forget []int64 `json:"forget,omitempty"`
}

// ReadNumbers makes Numbers of what was stored.
func ReadNumbers(marks Marks, rows []Row) *Numbers {
	n := &Numbers{Marks: marks, rows: map[int64]Row{}}
	for _, row := range rows {
		n.rows[row.Number] = row
	}
	return n
}

// Apply makes n what was stored with c. A change is applied before the
// next envelope of the sender is opened.
func (n *Numbers) Apply(c Change) {
	if n.rows == nil {
		n.rows = map[int64]Row{}
	}
	n.Marks = c.Marks
	for _, row := range c.Put {
		n.rows[row.Number] = row
	}
	for _, number := range c.Forget {
		delete(n.rows, number)
	}
}

// Missing are the numbers to ask for again, at most limit of them.
func (n *Numbers) Missing(limit int) []int64 {
	var missing []int64
	for number := n.Through + 1; number <= n.Known && len(missing) < limit; number++ {
		if _, came := n.rows[number]; !came {
			missing = append(missing, number)
		}
	}
	return missing
}

// take notes in c the opened kept word id of a number. With ErrAgain it
// was taken before, and with ErrIDUsed the number is used all the same.
// With any other error nothing changes.
func (n *Numbers) take(c *Change, number, until int64, id *RandomID) error {
	row, came := n.rows[number]
	switch {
	case came && row.Ended || !came && number <= n.Through:
		return ErrEnded
	case came && !sameID(row.ID, id):
		return ErrNumberUsed
	case came:
		if until > row.Until {
			row.Until = until
			c.Put = append(c.Put, row)
		}
		return ErrAgain
	}
	c.Put = append(c.Put, Row{Number: number, ID: id, Until: until})
	if id == nil {
		return nil
	}
	for _, other := range n.rows {
		if sameID(other.ID, id) {
			return ErrIDUsed
		}
	}
	return nil
}

func sameID(a, b *RandomID) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// end notes in c that a number ended, unless it was used.
func (n *Numbers) end(c *Change, number, until int64) {
	if _, came := n.rows[number]; !came && number > n.Through {
		c.Put = append(c.Put, Row{Number: number, Until: until, Ended: true})
	}
}

// settle moves the marks of c on, by its rows and by the oldest number
// the sender still keeps, and forgets each row that no envelope can ask
// for any longer.
func (n *Numbers) settle(c *Change, oldest, now int64) {
	rows := maps.Clone(n.rows)
	if rows == nil {
		rows = map[int64]Row{}
	}
	m := &c.Marks
	for _, row := range c.Put {
		rows[row.Number] = row
		m.Known = max(m.Known, row.Number)
	}
	m.Through = max(m.Through, oldest-1)
	for {
		if _, came := rows[m.Through+1]; !came {
			break
		}
		m.Through++
	}
	m.Known = max(m.Known, m.Through)
	over := func(row Row) bool {
		return row.Number <= m.Through && (row.Ended || past(row.Until, now))
	}
	c.Put = slices.DeleteFunc(c.Put, over)
	for number := range n.rows {
		if over(rows[number]) {
			c.Forget = append(c.Forget, number)
		}
	}
	slices.Sort(c.Forget)
}

// past says whether an end is so far behind the clock now that an
// envelope with it is refused.
func past(until, now int64) bool { return until < now-ClockTolerance.Milliseconds() }
