package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// workerRecords is what is read of the workers to lend them secrets.
// *workersqlite.Repository is it.
type workerRecords interface {
	Workers(ctx context.Context, bot string) ([]worker.Worker, error)
	TurnsIn(ctx context.Context, state worker.TurnState) ([]worker.Turn, error)
}

// workerSides answers the workers that are not dismissed, as
// secret.Sides says.
type workerSides struct{ records workerRecords }

// Workers implements secret.Sides. A worker started by an automation is
// given none of the secrets picked for it (ADR-0505 decision 8). One
// that a marked turn starts is picked none, and one marked later keeps
// what an unmarked turn picked: a marked turn may not speak to it
// (decision 17).
func (s workerSides) Workers(ctx context.Context) ([]secret.SideUse, error) {
	turns, err := s.records.TurnsIn(ctx, worker.TurnGiven)
	if err != nil {
		return nil, err
	}
	inHand := map[string]bool{}
	for _, t := range turns {
		inHand[t.Worker] = true
	}
	all, err := s.records.Workers(ctx, "")
	if err != nil {
		return nil, err
	}
	var sides []secret.SideUse
	for _, w := range all {
		if w.State == worker.StateDismissed {
			continue
		}
		side := secret.SideUse{Side: w.SideBot, Bot: w.Bot, InHand: inHand[w.ID]}
		if w.Beginner.Kind != worker.BeginnerAutomation {
			for _, i := range w.Given {
				if i.Kind == worker.ItemSecret {
					side.Secrets = append(side.Secrets, i.ID)
				}
			}
		}
		sides = append(sides, side)
	}
	return sides, nil
}
