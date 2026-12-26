package ask

import (
	"context"
	"strings"
)

// memo is the World of one call: each read is made once. A call reads
// ahead of the messages' lock, so that under it nothing waits on a
// server.
type memo struct {
	World
	read map[string]func() (any, error)
}

func (s *Service) memo() *memo {
	return &memo{World: s.world, read: map[string]func() (any, error){}}
}

func once[T any](m *memo, key string, read func() (T, error)) (T, error) {
	kept, ok := m.read[key]
	if !ok {
		v, err := read()
		kept = func() (any, error) { return v, err }
		m.read[key] = kept
	}
	v, err := kept()
	out, _ := v.(T)
	return out, err
}

// Contacts implements World.
func (m *memo) Contacts(ctx context.Context, bot string, ids []string) (map[string]string, error) {
	return once(m, strings.Join(append([]string{"contacts", bot}, ids...), "\x00"),
		func() (map[string]string, error) { return m.World.Contacts(ctx, bot, ids) })
}

// Name implements World.
func (m *memo) Name(ctx context.Context, id string) (string, error) {
	return once(m, "name\x00"+id, func() (string, error) { return m.World.Name(ctx, id) })
}

type skillRead struct {
	offer Offer
	ok    bool
}

// Skill implements World.
func (m *memo) Skill(ctx context.Context, bot, id string) (Offer, bool, error) {
	r, err := once(m, "skill\x00"+bot+"\x00"+id, func() (skillRead, error) {
		offer, ok, err := m.World.Skill(ctx, bot, id)
		return skillRead{offer, ok}, err
	})
	return r.offer, r.ok, err
}

type heldRead struct {
	held  Held
	waits bool
}

// Held implements World.
func (m *memo) Held(ctx context.Context, ref Ref, id string) (Held, bool, error) {
	r, err := once(m, "held\x00"+string(ref)+"\x00"+id, func() (heldRead, error) {
		held, waits, err := m.World.Held(ctx, ref, id)
		return heldRead{held, waits}, err
	})
	return r.held, r.waits, err
}

// Asking implements World.
func (m *memo) Asking(ctx context.Context, page, question string) (bool, error) {
	return once(m, "asking\x00"+page+"\x00"+question,
		func() (bool, error) { return m.World.Asking(ctx, page, question) })
}
