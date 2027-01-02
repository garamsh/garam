package bodyadapter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// record is what the adapter keeps on the body's volume: the name of the conversation the body talks
// in, empty once it was forgotten, the input it last gave, so a task given again says the same, and
// the keys under which the body still has something of a conversation to delete.
type record struct {
	Conversation string `json:"conversation"`
	Task         string `json:"task"`
	Heard        string `json:"heard"`
	// Source and Attachments are the rest of that input. A record without a source is a person's.
	Source      string       `json:"source,omitempty"`
	Attachments []attachment `json:"attachments,omitempty"`
	Forgets     []string     `json:"forgets,omitempty"`
}

// readRecord returns the record at path, nil where there is none. One that cannot be read as a record
// is an error, so the body takes no turn rather than another conversation.
func readRecord(path string) (*record, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the conversation's name: %w", err)
	}
	var held record
	if err := json.Unmarshal(raw, &held); err != nil {
		return nil, fmt.Errorf("read the conversation's name: %w", err)
	}

	return &held, nil
}

// writeRecord replaces the record at path and returns once it is on the disk.
func writeRecord(path string, held record) (err error) {
	raw, err := json.Marshal(held)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("write the conversation's name: %w", err)
	}
	defer func() {
		_ = file.Close()
		if err != nil {
			_ = os.Remove(file.Name())
			err = fmt.Errorf("write the conversation's name: %w", err)
		}
	}()
	if _, err := file.Write(raw); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()

	return dir.Sync()
}
