package engine

import (
	"context"
	"slices"
	"strings"
)

// Service answers the catalog as this PC has it.
type Service interface {
	// List answers every engine, in the catalog's order, each with
	// whether it is installed, and opencode with the models it says need
	// no key.
	List(ctx context.Context) []Engine
}

type service struct {
	finder  Finder
	keyless *keyless
}

// NewService returns the Service that asks finder for each engine's
// command and models for opencode's models that need no key.
func NewService(finder Finder, models KeylessModels) Service {
	return &service{finder: finder, keyless: &keyless{models: models}}
}

func (s *service) List(ctx context.Context) []Engine {
	all := make([]Engine, 0, len(catalog))
	for _, e := range catalog {
		e = clone(e)
		if missing, named := s.finder.Missing(e.ID); named {
			e.Installed = len(missing) == 0
			if !e.Installed {
				e.Missing, e.Elsewhere, e.Advice = missing, s.finder.Elsewhere(missing), s.finder.Advice(missing)
			}
		} else {
			e.Installed = s.finder.Find(e.Command)
		}
		if e.Installed && e.SignIn.Kind == SignInKey {
			if ids := s.keyless.list(ctx); len(ids) > 0 {
				e.KeylessKnown = true
				e.Models = append(slices.DeleteFunc(e.Models, func(m Model) bool {
					return strings.HasPrefix(m.ID, KeylessProvider+"/")
				}), free(ids...)...)
			}
		}
		all = append(all, e)
	}
	return all
}

type fetched struct {
	installed func(ctx context.Context) map[string]bool
}

// NewFetchedService returns the Service of a place that fetches the
// engines, where installed answers the ids of those it holds. Nothing
// of this PC's own programs is looked for.
func NewFetchedService(installed func(ctx context.Context) map[string]bool) Service {
	return &fetched{installed: installed}
}

func (s *fetched) List(ctx context.Context) []Engine {
	held := s.installed(ctx)
	all := make([]Engine, 0, len(catalog))
	for _, e := range catalog {
		e = clone(e)
		e.Fetched, e.Installed = true, held[e.ID]
		all = append(all, e)
	}
	return all
}
