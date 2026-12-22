package disk

import (
	"context"
	"errors"
	"io/fs"
)

// heldTasksBlob is the name of the sealed record of the tasks bots give
// others that wait for the owner.
const heldTasksBlob = "held-tasks"

// HeldTasks answers what KeepHeldTasks kept last, nil for nothing. What
// it says is a Cowork's words, so it is sealed with the Cowork's other
// files (ADR-0371).
func (s *Store) HeldTasks(_ context.Context) ([]byte, error) {
	data, err := s.vault.Blob(heldTasksBlob)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// KeepHeldTasks keeps data in place of what was kept.
func (s *Store) KeepHeldTasks(_ context.Context, data []byte) error {
	return s.vault.PutBlob(heldTasksBlob, data)
}
