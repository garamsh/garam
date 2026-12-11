package product

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

func (s *service) HandOn(ctx context.Context, actor, task, id string, next []string) (Item, error) {
	kept, _, err := s.repository.Item(ctx, id)
	if err != nil {
		return Item{}, err
	}
	p, processes, err := s.layout(ctx, kept.Product)
	if err != nil {
		return Item{}, err
	}
	from, err := process(processes, kept.Process)
	if err != nil {
		return Item{}, err
	}
	if err := s.allow(ctx, actor, p.Manager, from.Owner); err != nil {
		return Item{}, err
	}
	next = once(next)
	if len(next) == 0 {
		return Item{}, ErrNotNext
	}
	for _, n := range next {
		if !slices.Contains(from.Next, n) {
			return Item{}, fmt.Errorf("%w: %q is not next after %q", ErrNotNext, n, from.Name)
		}
	}
	if err := s.waker.Acts(ctx, actor, task); err != nil {
		return Item{}, err
	}
	now := s.now().UTC()
	var made []Record
	err = s.repository.Advance(ctx, id, func(f Family) (Change, error) {
		if err := actable(f.Item, from.ID); err != nil {
			return Change{}, err
		}
		c := handOn(f.Item, actor, task, p, from, next, processes, now)
		made = c.Records
		return c, nil
	})
	if err != nil {
		return Item{}, err
	}
	s.wake(ctx, made)
	moved, _, err := s.repository.Item(ctx, id)
	return moved, err
}

// handOn answers the change that moves item from its process to the
// one next, or splits it into a sub-item in each of several, the parent
// waiting. The parent's move of a split wakes nobody: its sub-items'
// moves wake their owners.
func handOn(
	item Item, actor, task string, p Product, from Process, next []string,
	processes map[string]Process, now time.Time,
) Change {
	item.ChangedAt = now
	if len(next) == 1 {
		to := processes[next[0]]
		item.Process = to.ID
		r := record(actor, task, item, from, to, now,
			wakeText(fmt.Sprintf("The item was handed on to you from the process %q.", from.Name),
				p, item, to, processes))
		return Change{Items: []Item{item}, Records: []Record{r}}
	}
	item.State = StateWaiting
	c := Change{Records: []Record{{Move: Move{
		ID: rand.Text(), Item: item.ID, From: from.ID, To: next, By: actor, At: now, Woken: WokenNobody,
	}}}}
	for _, n := range next {
		to := processes[n]
		sub := Item{
			ID: rand.Text(), Product: item.Product, Process: to.ID, Parent: item.ID,
			Title: item.Title, Content: item.Content, State: StateOpen, SubItems: []string{}, ChangedAt: now,
		}
		item.SubItems = append(item.SubItems, sub.ID)
		c.Items = append(c.Items, sub)
		c.Records = append(c.Records, record(actor, task, sub, from, to, now,
			wakeText(fmt.Sprintf("The item %q (id %s) was handed on from the process %q and split "+
				"into a sub-item in each next process; this sub-item is yours.", item.Title, item.ID, from.Name),
				p, sub, to, processes)))
	}
	c.Items = append([]Item{item}, c.Items...)
	return c
}

func (s *service) Finish(ctx context.Context, actor, task, id string) (Item, error) {
	kept, _, err := s.repository.Item(ctx, id)
	if err != nil {
		return Item{}, err
	}
	p, processes, err := s.layout(ctx, kept.Product)
	if err != nil {
		return Item{}, err
	}
	at, err := process(processes, kept.Process)
	if err != nil {
		return Item{}, err
	}
	if err := s.allow(ctx, actor, p.Manager, at.Owner); err != nil {
		return Item{}, err
	}
	if err := s.waker.Acts(ctx, actor, task); err != nil {
		return Item{}, err
	}
	now := s.now().UTC()
	var made []Record
	err = s.repository.Advance(ctx, id, func(f Family) (Change, error) {
		if err := actable(f.Item, at.ID); err != nil {
			return Change{}, err
		}
		if len(at.Next) > 0 {
			return Change{}, ErrNotFinal
		}
		done := f.Item
		done.State, done.ChangedAt = StateDone, now
		c := Change{Items: []Item{done}}
		if f.Parent.State != StateWaiting || slices.ContainsFunc(f.Siblings, func(i Item) bool {
			return i.ID != done.ID && i.State != StateDone
		}) {
			return c, nil
		}
		// The last sub-item done is the one join: the parent opens again
		// in its own process, handed on from this one.
		parent := f.Parent
		parent.State, parent.ChangedAt = StateOpen, now
		to, err := process(processes, parent.Process)
		if err != nil {
			return Change{}, err
		}
		c.Items = append(c.Items, parent)
		c.Records = []Record{record(actor, task, parent, at, to, now,
			wakeText("All the sub-items of the item are done, so it is open again in your process.",
				p, parent, to, processes))}
		made = c.Records
		return c, nil
	})
	if err != nil {
		return Item{}, err
	}
	s.wake(ctx, made)
	done, _, err := s.repository.Item(ctx, id)
	return done, err
}

func (s *service) Resume(ctx context.Context) error {
	wakes, err := s.repository.Unwoken(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, w := range wakes {
		if err := s.ask(ctx, w); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// wake asks the wakes of the moves just kept. An unanswered one leaves
// the item where it moved, and Resume asks it again.
func (s *service) wake(ctx context.Context, made []Record) {
	for _, r := range made {
		if r.Move.Woken != "" {
			continue
		}
		if err := s.ask(ctx, r.Wake); err != nil {
			slog.Error("wake the owner an item reached", "error", err)
		}
	}
}

// ask asks the waker for w and keeps its answer.
func (s *service) ask(ctx context.Context, w Wake) error {
	woken, err := s.waker.Wake(ctx, w)
	if err == nil {
		err = s.repository.Woke(ctx, w.ID, woken)
	}
	if err != nil {
		return errorx.Wrap(err, fmt.Sprintf("wake for the move %q of the item %q", w.ID, w.Item))
	}
	return nil
}

// actable answers nil where i, as a step reads it, is open at the
// process at.
func actable(i Item, at string) error {
	switch {
	case i.State == StateDone:
		return ErrDone
	case i.State == StateWaiting:
		return ErrWaiting
	case i.Process != at:
		return ErrMoved
	}
	return nil
}

// record answers the move of item from a process, none for a creation,
// to another, with the wake it asks of to's owner.
func record(actor, task string, item Item, from, to Process, at time.Time, text string) Record {
	id := rand.Text()
	return Record{
		Move: Move{ID: id, Item: item.ID, From: from.ID, To: []string{to.ID}, By: actor, At: at},
		Wake: Wake{ID: id, Actor: actor, Task: task, From: from.Owner, To: to.Owner, Item: item.ID, Text: text},
	}
}

// wakeText is what the owner of to reads of item: why it is theirs, and
// the tools to act on it with.
func wakeText(why string, p Product, item Item, to Process, processes map[string]Process) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\nItem: %q (id %s)\nProduct: %q (id %s)\nProcess: %q (id %s)\n\n",
		why, item.Title, item.ID, p.Name, p.ID, to.Name, to.ID)
	if len(to.Next) == 0 {
		b.WriteString("This process is final. Read the item with read_item and, once its work is done, " +
			"finish it with finish_item.")
		return b.String()
	}
	next := make([]string, 0, len(to.Next))
	for _, n := range to.Next {
		next = append(next, fmt.Sprintf("%q (id %s)", processes[n].Name, n))
	}
	fmt.Fprintf(&b, "Read the item with read_item and, once its work here is done, hand it on with "+
		"hand_on_item to one or more of the next processes: %s. Handing it to several splits it into "+
		"a sub-item in each.", strings.Join(next, ", "))
	return b.String()
}
