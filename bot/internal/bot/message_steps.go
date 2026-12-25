package bot

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The files beside a message's record that hold its steps, and that a stop of it was asked.
const (
	stepsSuffix = ".steps"
	stopSuffix  = ".stop"
)

// Steps answers what KeepSteps last kept of the steps of id, nil where it kept nothing.
func (r *MessageRecords) Steps(id string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(r.dir, id+stepsSuffix))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the steps of the message %s: %w", id, err)
	}

	return data, nil
}

// KeepSteps keeps data as the steps of id, for its owner alone to read. Take and Remove drop it.
func (r *MessageRecords) KeepSteps(id string, data []byte) error {
	return r.note(id+stepsSuffix, string(data))
}

// AskStop keeps that the task of id is to stop.
func (r *MessageRecords) AskStop(id string) error { return r.note(id+stopSuffix, "") }

// WithSteps are the identifiers KeepSteps kept steps of.
func (r *MessageRecords) WithSteps() ([]string, error) { return r.suffixed(stepsSuffix) }

// StopsAsked are the identifiers AskStop was given.
func (r *MessageRecords) StopsAsked() ([]string, error) { return r.suffixed(stopSuffix) }

func (r *MessageRecords) suffixed(suffix string) ([]string, error) {
	files, err := os.ReadDir(r.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the messages: %w", err)
	}
	var ids []string
	for _, file := range files {
		if id, ok := strings.CutSuffix(file.Name(), suffix); ok && ValidTaskID(id) {
			ids = append(ids, id)
		}
	}

	return ids, nil
}

// dropSteps removes the steps of id and the stop asked of it.
func (r *MessageRecords) dropSteps(id string) error {
	for _, suffix := range []string{stepsSuffix, stopSuffix} {
		if err := os.Remove(filepath.Join(r.dir, id+suffix)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove the steps of the message %s: %w", id, err)
		}
	}

	return nil
}
