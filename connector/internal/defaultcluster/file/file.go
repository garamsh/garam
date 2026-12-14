// Package file keeps the default cluster's state in one file only the
// connector's account reads.
package file

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/defaultcluster"
	identityfile "github.com/garamsh/garam/connector/internal/identity/file"
	"github.com/garamsh/garam/lib/errorx"
)

// stateName is the file in the directory identityfile holds.
const stateName = "default-cluster.json"

// Store is a defaultcluster.Store over a directory identityfile.Store
// holds, so that its file is read and written as the host's identity
// file is.
type Store struct{ files *identityfile.Store }

var _ defaultcluster.Store = (*Store)(nil)

// New returns a Store that keeps its file in files' directory.
func New(files *identityfile.Store) *Store { return &Store{files: files} }

type stored struct {
	ListCursor string                `json:"listCursor,omitempty"`
	Instances  map[string]storedHeld `json:"instances,omitempty"`
	Withdrawn  []string              `json:"withdrawn,omitempty"`
}

type storedHeld struct {
	Org      string                   `json:"org"`
	Identity json.RawMessage          `json:"identity"`
	Cursor   string                   `json:"cursor,omitempty"`
	Outcomes map[string]storedOutcome `json:"outcomes,omitempty"`
}

type storedOutcome struct {
	Generation int64  `json:"generation"`
	Result     string `json:"result"`
	Message    string `json:"message,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// Load implements defaultcluster.Store.
func (s *Store) Load(context.Context) (defaultcluster.State, error) {
	data, found, err := s.files.ReadFile(stateName)
	if err != nil || !found {
		return defaultcluster.State{}, err
	}
	var read stored
	if json.Unmarshal(data, &read) != nil {
		return defaultcluster.State{}, corrupt()
	}
	state := defaultcluster.State{ListCursor: read.ListCursor,
		Held: map[string]*defaultcluster.Held{}, Withdrawn: map[string]bool{}}
	for _, grn := range read.Withdrawn {
		state.Withdrawn[grn] = true
	}
	for grn, held := range read.Instances {
		id, err := identityfile.Unmarshal(held.Identity)
		if err != nil {
			return defaultcluster.State{}, err
		}
		kept := &defaultcluster.Held{Org: held.Org, Identity: id,
			Cursor:   held.Cursor,
			Outcomes: map[string]declaration.Outcome{}}
		for key, outcome := range held.Outcomes {
			kept.Outcomes[key] = declaration.Outcome{
				Generation: outcome.Generation,
				Result:     declaration.Result(outcome.Result),
				Message:    outcome.Message,
				Reason:     outcome.Reason}
		}
		state.Held[grn] = kept
	}
	return state, nil
}

// Save implements defaultcluster.Store.
func (s *Store) Save(_ context.Context, state defaultcluster.State) error {
	out := stored{ListCursor: state.ListCursor,
		Instances: map[string]storedHeld{}}
	for grn, held := range state.Held {
		id, err := identityfile.Marshal(held.Identity)
		if err != nil {
			return err
		}
		kept := storedHeld{Org: held.Org, Identity: id, Cursor: held.Cursor,
			Outcomes: map[string]storedOutcome{}}
		for key, outcome := range held.Outcomes {
			kept.Outcomes[key] = storedOutcome{Generation: outcome.Generation,
				Result: string(outcome.Result), Message: outcome.Message,
				Reason: outcome.Reason}
		}
		out.Instances[grn] = kept
	}
	out.Withdrawn = slices.Sorted(maps.Keys(state.Withdrawn))
	data, err := json.Marshal(out)
	if err != nil {
		return errorx.Wrap(err, "encode the default cluster's state",
			errorx.KindInternal)
	}
	return s.files.WriteFile(stateName, data)
}

func corrupt() error {
	return errorx.New(errorx.KindDataLoss,
		"the default cluster's state file is unreadable")
}
