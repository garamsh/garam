package bodyadapter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/garamsh/garam/bot/internal/conversationfolder"
)

// recordName is the record's file in a conversation's folder, beside what the core keeps there.
const recordName = "adapter.json"

// kind is what a conversation is of, which decides whether time removes it.
type kind string

const (
	// kindChat is one a person spoke in. It stays until it is forgotten.
	kindChat kind = "chat"
	// kindWork is one garam alone spoke in.
	kindWork kind = "work"
)

// record is what the adapter keeps of a conversation in its folder: the input it last gave, so a task
// given again says the same, and the keys under which the body still has something of it to delete.
type record struct {
	Kind kind `json:"kind"`
	// Last is when the last turn began, or the folder was made.
	Last time.Time `json:"last"`
	// Task is the last task's name, empty where the brain has heard nothing, and Begun whether the
	// conversation began with that task.
	Task  string `json:"task,omitempty"`
	Begun bool   `json:"begun,omitempty"`
	// Heard, Source and Attachments are that task's input.
	Heard       string       `json:"heard,omitempty"`
	Source      string       `json:"source,omitempty"`
	Attachments []attachment `json:"attachments,omitempty"`
	Forgets     []string     `json:"forgets,omitempty"`
}

// errBroken is a record that was read whole and is none, or a folder without one. Any other error says
// nothing of the record.
var errBroken = errors.New("the conversation's record does not check")

// readRecord returns the record at path.
func readRecord(path string) (*record, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errBroken
	}
	if err != nil {
		return nil, fmt.Errorf("read the conversation's record: %w", err)
	}
	var held record
	if err := json.Unmarshal(raw, &held); err != nil {
		return nil, fmt.Errorf("%w: %w", errBroken, err)
	}
	if held.Kind != kindChat && held.Kind != kindWork || held.Last.IsZero() {
		return nil, errBroken
	}

	return &held, nil
}

// writeRecord replaces the record at path and returns once it is on the disk.
func writeRecord(path string, held record) error {
	raw, err := json.Marshal(held)
	if err != nil {
		return err
	}
	if err := conversationfolder.Replace(path, raw); err != nil {
		return fmt.Errorf("write the conversation's record: %w", err)
	}

	return nil
}
