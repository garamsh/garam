package product

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

func (s *service) Items(ctx context.Context, f Filter) ([]Item, error) {
	if f.State != "" && !slices.Contains([]State{StateOpen, StateWaiting, StateDone}, f.State) {
		return nil, ErrState
	}
	var err error
	if _, f.Organizations, err = s.joined(ctx); err != nil {
		return nil, err
	}
	items, err := s.repository.Items(ctx, f)
	if err != nil || f.Owner == "" {
		return items, err
	}
	owned := map[string]bool{}
	picked := []Item{}
	for _, i := range items {
		mine, seen := owned[i.Process]
		if !seen {
			if mine, err = s.owns(ctx, f.Owner, i.Process); err != nil {
				return nil, err
			}
			owned[i.Process] = mine
		}
		if mine {
			picked = append(picked, i)
		}
	}
	return picked, nil
}

// owns reports whether the process is owned by owner, or by a group
// owner leads.
func (s *service) owns(ctx context.Context, owner, process string) (bool, error) {
	p, err := s.repository.Process(ctx, process)
	if err != nil {
		return false, err
	}
	if p.Owner == owner {
		return true, nil
	}
	lead, err := s.participants.Resolve(ctx, p.Owner)
	if errors.Is(err, participant.ErrUnknown) {
		return false, nil
	}
	if err != nil {
		return false, errorx.Wrap(err, fmt.Sprintf("find who %q is", p.Owner))
	}
	return lead.ID == owner, nil
}

// Item implements Service. A move whose wake was held reads what the
// owner's answer made of it, which is kept once it is read.
func (s *service) Item(ctx context.Context, id string) (Item, []Move, error) {
	i, moves, err := s.repository.Item(ctx, id)
	if err != nil {
		return Item{}, nil, err
	}
	if _, _, err := s.within(ctx, i.Product); err != nil {
		return Item{}, nil, ErrUnknownItem
	}
	for n, m := range moves {
		if m.Woken != WokenHeld {
			continue
		}
		now, err := s.waker.Outcome(ctx, m.ID)
		if err != nil {
			return Item{}, nil, errorx.Wrap(err, fmt.Sprintf("read what the held wake of the move %q came to", m.ID))
		}
		if now == WokenHeld {
			continue
		}
		if err := s.repository.Decided(ctx, m.ID, now); err != nil {
			return Item{}, nil, err
		}
		moves[n].Woken = now
	}
	return i, moves, nil
}

func (s *service) CreateItem(ctx context.Context, actor, task string, d ItemDraft) (Item, error) {
	d, err := d.valid()
	if err != nil {
		return Item{}, err
	}
	at, err := s.repository.Process(ctx, d.Process)
	if err != nil {
		return Item{}, err
	}
	if d.Product != "" && d.Product != at.Product {
		return Item{}, fmt.Errorf("%w: %q is no process of the product %q", ErrUnknownProcess, at.ID, d.Product)
	}
	p, processes, err := s.layout(ctx, at.Product)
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
	i := Item{
		ID: cmp.Or(d.ID, rand.Text()), Product: at.Product, Process: at.ID, Title: d.Title, Content: d.Content,
		State: StateOpen, SubItems: []string{}, ChangedAt: now,
	}
	r := record(actor, task, i, Process{}, at, now,
		wakeText("A new item was created in a process of yours.", p, i, at, processes))
	if err := s.repository.AddItem(ctx, i, r); err != nil {
		return Item{}, err
	}
	s.wake(ctx, []Record{r})
	return i, nil
}

func (s *service) ChangeItem(ctx context.Context, actor, id string, d ItemDraft) (Item, error) {
	d, err := d.valid()
	if err != nil {
		return Item{}, err
	}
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
	var changed Item
	err = s.repository.Advance(ctx, id, func(f Family) (Change, error) {
		switch {
		case f.Item.State == StateDone:
			return Change{}, ErrDone
		case f.Item.Process != at.ID:
			return Change{}, ErrMoved
		}
		changed = f.Item
		changed.Title, changed.Content, changed.ChangedAt = d.Title, d.Content, s.now().UTC()
		return Change{Items: []Item{changed}}, nil
	})
	if err != nil {
		return Item{}, err
	}
	return changed, nil
}

// layout answers the product id with its processes by identifier.
func (s *service) layout(ctx context.Context, id string) (Product, map[string]Process, error) {
	p, processes, err := s.within(ctx, id)
	if err != nil {
		return Product{}, nil, err
	}
	byID := make(map[string]Process, len(processes))
	for _, process := range processes {
		byID[process.ID] = process
	}
	return p, byID, nil
}

// process answers the process id of processes.
func process(processes map[string]Process, id string) (Process, error) {
	p, ok := processes[id]
	if !ok {
		return Process{}, fmt.Errorf("%w: %q", ErrUnknownProcess, id)
	}
	return p, nil
}
