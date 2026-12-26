package workspaceaccess

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

// pins holds the key pinned to each workload instance (PIN-1): to each Pod, with the runtime container the
// pin was made in, which a later container's key takes over. The stores are the authority, across a
// restart too (ADR 0131): what is held in memory was read from them or written to them first.
type pins struct {
	stores keypins.Stores
	now    func() time.Time

	mu sync.Mutex
	// since is when each store began, and zero for one not yet read.
	since []time.Time
	held  map[pinnedPod]keypins.Pin
}

// pinnedPod is the Pod a key is pinned to, by its namespace, name and UID.
type pinnedPod struct {
	bot       Bot
	name, uid string
}

func (p pinnedPod) key() podKey { return podKey{namespace: p.bot.Namespace, name: p.name} }

// subject is the Pod as a store names it. No part of it holds a slash.
func (p pinnedPod) subject() string {
	return strings.Join([]string{p.bot.Namespace, p.bot.Name, p.name, p.uid}, "/")
}

// podOfSubject is the Pod subject names, and false where it names none.
func podOfSubject(subject string) (pinnedPod, bool) {
	parts := strings.Split(subject, "/")
	if len(parts) != 4 {
		return pinnedPod{}, false
	}
	return pinnedPod{bot: Bot{Namespace: parts[0], Name: parts[1]}, name: parts[2], uid: parts[3]}, true
}

func newPins(stores keypins.Stores, now func() time.Time) *pins {
	return &pins{stores: stores, now: now, since: make([]time.Time, len(stores)), held: map[pinnedPod]keypins.Pin{}}
}

// begun answers when the pins of bot began to be kept.
func (p *pins) begun(ctx context.Context, bot Bot) (time.Time, error) {
	return p.open(ctx, p.stores.Part(bot.String()))
}

// openAll reads every store not yet read.
func (p *pins) openAll(ctx context.Context) error {
	failed := make([]error, len(p.stores))
	var parts sync.WaitGroup
	for part := range p.stores {
		parts.Go(func() { _, failed[part] = p.open(ctx, part) })
	}
	parts.Wait()
	return errors.Join(failed...)
}

// open answers when the store part began, and holds what it keeps the first time it is read.
func (p *pins) open(ctx context.Context, part int) (time.Time, error) {
	p.mu.Lock()
	since := p.since[part]
	p.mu.Unlock()
	if !since.IsZero() {
		return since, nil
	}
	kept, err := keypins.Open(ctx, p.stores[part], p.now)
	if err != nil {
		return time.Time{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.since[part].IsZero() {
		return p.since[part], nil
	}
	p.since[part] = kept.Since
	for subject, pin := range kept.Pins {
		if pod, ok := podOfSubject(subject); ok {
			p.held[pod] = pin
		}
	}
	return kept.Since, nil
}

// close forgets the store part, so it is read again: it no longer keeps what is held.
func (p *pins) close(part int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.since[part] = time.Time{}
	for pod := range p.held {
		if p.stores.Part(pod.bot.String()) == part {
			delete(p.held, pod)
		}
	}
}

// take pins thumbprint to pod where none is pinned, or where the pin was made in an earlier container than
// in, and answers whether the pin is thumbprint's. A pin is kept before it is answered.
func (p *pins) take(ctx context.Context, pod pinnedPod, in keypins.Container, thumbprint string) (bool, error) {
	p.mu.Lock()
	held, ok := p.held[pod]
	p.mu.Unlock()
	if ok {
		if next, served := held.Take(thumbprint, in); !served || next == held {
			return served, nil
		}
	}
	part := p.stores.Part(pod.bot.String())
	since, err := p.open(ctx, part)
	if err != nil {
		return false, err
	}
	var pin keypins.Pin
	var served, began bool
	err = p.stores[part].Change(ctx, func(kept *keypins.Entry) (bool, error) {
		if began = !kept.Since.Equal(since); began {
			return false, fmt.Errorf("%w: they began again", keypins.ErrUnavailable)
		}
		before, ok := kept.Pins[pod.subject()]
		pin, served = keypins.Pin{Key: thumbprint, Container: in}, true
		if ok {
			pin, served = before.Take(thumbprint, in)
		}
		if ok && pin == before {
			return false, nil
		}
		kept.Pins[pod.subject()] = pin
		return true, nil
	})
	if err != nil {
		if ctx.Err() == nil && began {
			p.close(part)
		}
		return false, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.held[pod] = pin
	return served, nil
}

// pods answers every Pod a key is pinned to.
func (p *pins) pods() []pinnedPod {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]pinnedPod, 0, len(p.held))
	for pod := range p.held {
		out = append(out, pod)
	}
	return out
}

// drop forgets the pins of the Pods gone, in their store first, so one that could not be dropped there is
// still among pods.
func (p *pins) drop(ctx context.Context, gone []pinnedPod) error {
	parts := map[int][]pinnedPod{}
	for _, pod := range gone {
		part := p.stores.Part(pod.bot.String())
		parts[part] = append(parts[part], pod)
	}
	var failed []error
	for part, pods := range parts {
		err := p.stores[part].Change(ctx, func(kept *keypins.Entry) (bool, error) {
			before := len(kept.Pins)
			for _, pod := range pods {
				delete(kept.Pins, pod.subject())
			}
			return len(kept.Pins) != before, nil
		})
		failed = append(failed, err)
		if err != nil {
			continue
		}
		p.mu.Lock()
		for _, pod := range pods {
			delete(p.held, pod)
		}
		p.mu.Unlock()
	}
	return errors.Join(failed...)
}
