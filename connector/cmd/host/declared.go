package main

import (
	"maps"
	"slices"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/report"
)

// declared hands the report what carrying the declarations out came to.
type declared struct{ declarations declaration.Service }

// Declared implements report.Declarations.
func (d declared) Declared() report.Declared {
	outcomes, orphaned := d.declarations.Snapshot()
	out := report.Declared{Record: outcomes.Record, Orphaned: orphaned}
	for _, id := range slices.Sorted(maps.Keys(outcomes.ByID)) {
		outcome := outcomes.ByID[id]
		out.Outcomes = append(out.Outcomes, report.Outcome{ID: id,
			Generation: outcome.Generation,
			Outcome:    string(outcome.Result), Message: outcome.Message})
	}
	return out
}
