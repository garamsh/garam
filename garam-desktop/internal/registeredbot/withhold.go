package registeredbot

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/garamsh/garam/lib/errorx"
)

// GivenKind says what a Given is.
type GivenKind string

// The kinds of what the owner gives a bot.
const (
	GivenConnector GivenKind = "connector"
	GivenSecret    GivenKind = "secret"
)

// Given is a connector or a secret of the owner's that a bot holds.
type Given struct {
	Kind GivenKind `json:"kind"`
	ID   string    `json:"id"`
	Name string    `json:"name"`
}

// withhold takes from each bot of a registration the owner's connectors
// and secrets, which one registered before seats may hold (ADR-0394
// decision 7). It asks garam nothing. What is taken is recorded first,
// so that the owner is told of it though the taking is cut short.
func (s *service) withhold(ctx context.Context) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range all {
		if r.Bot == "" {
			continue
		}
		if err := s.withholdFrom(ctx, r); err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("take your connectors and secrets from %q", r.Name)))
		}
	}
	return failed
}

func (s *service) withholdFrom(ctx context.Context, r Registration) error {
	given, err := s.hub.Given(ctx, r.Bot)
	if err != nil || len(given) == 0 {
		return err
	}
	for _, g := range given {
		if !slices.Contains(r.Withheld, g) {
			r.Withheld = append(r.Withheld, g)
		}
	}
	if err := s.repository.Save(ctx, r); err != nil {
		return err
	}
	for _, g := range given {
		err = errors.Join(err, s.hub.TakeBack(ctx, r.Bot, g))
	}
	return err
}

// SeenWithheld implements Service.
func (s *service) SeenWithheld(ctx context.Context, id string, shown []Given) error {
	done, err := s.alone(ctx)
	if err != nil {
		return err
	}
	defer done()
	r, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	// What was taken since the screen was read is still to be told.
	r.Withheld = slices.DeleteFunc(r.Withheld, func(g Given) bool { return slices.Contains(shown, g) })
	return s.repository.Save(ctx, r)
}
