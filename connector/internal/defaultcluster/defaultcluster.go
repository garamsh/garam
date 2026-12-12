// Package defaultcluster serves every default-cluster instance from one
// connector (ADR-0246 decision 3). It lists the instances the
// deployment's operator may read, registers a key for each, long-polls
// each one's declarations after the cursor it kept and reports for each.
// One instance's failure stops no other.
package defaultcluster

import (
	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

// Instance is one organization's default-cluster instance.
type Instance struct {
	// GRN is the instance's GRN.
	GRN string
	// Org is the GRN of the owner the instance belongs to: the
	// organization's, or for a person's own instance the person's.
	Org string
}

// InstancePage is one page of the instances the operator may read.
type InstancePage struct {
	Instances []Instance
	// Next is the cursor of the page after this one; empty on the last.
	Next string
}

// State is everything the connector keeps between runs.
type State struct {
	// ListCursor is where an interrupted listing resumes; empty once a
	// listing has read to its end.
	ListCursor string
	// Held is what each registered instance keeps, by instance GRN.
	Held map[string]*Held
	// Withdrawn holds the instances whose key garam withdrew and that
	// the list still names: they are not registered again until a
	// listing no longer names them.
	Withdrawn map[string]bool
}

// Held is what the connector keeps of one instance.
type Held struct {
	// Org is the instance's organization.
	Org string
	// Identity is the instance's key and record.
	Identity identity.State
	// Cursor is where the instance's declarations are read from.
	Cursor string
	// Outcomes is the outcome of each declaration last received, by
	// declaration id.
	Outcomes map[string]declaration.Outcome
}

// ErrInstanceDropped ends the service of an instance whose key garam
// withdrew.
var ErrInstanceDropped = errorx.New(errorx.KindFailedPrecondition,
	"defaultcluster: garam withdrew the instance's key")
