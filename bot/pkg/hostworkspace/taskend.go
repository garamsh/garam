package hostworkspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// taskEndFile is where a workspace's runner keeps the end of its Bot's last task as it ends by itself, in the
// workspace's folder and outside its sandbox.
const taskEndFile = "task-end.json"

// taskEndWait bounds the read of that end from the adapter.
const taskEndWait = 10 * time.Second

func saveTaskEnd(path string, events []agent.Event) error {
	raw, err := json.Marshal(events)
	if err != nil {
		return err
	}
	tmp := path + ".new"
	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(raw)
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}

	return os.Rename(tmp, path)
}

// TaskEnd is the end of a task that the workspace's runner kept as it ended with nobody to read it: what the
// task said, that it called a tool, and its end. It is none where no end was kept, and is kept until DropTaskEnd.
func (p *Provider) TaskEnd(name v1alpha1.Name) ([]agent.Event, error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(p.cfg.dir(name), taskEndFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var events []agent.Event
	if err := json.Unmarshal(raw, &events); err != nil {
		return nil, fmt.Errorf("workspace %s: the end of its last task: %w", name, err)
	}

	return events, nil
}

// DropTaskEnd removes what TaskEnd answers.
func (p *Provider) DropTaskEnd(name v1alpha1.Name) error {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(p.cfg.dir(name), taskEndFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// forgetTaskEnd drops the end of one of runs. One that cannot be read may be.
func (p *Provider) forgetTaskEnd(name v1alpha1.Name, runs []string) error {
	events, err := p.TaskEnd(name)
	if err == nil && (len(events) == 0 || !slices.Contains(runs, events[0].Task)) {
		return nil
	}

	return p.DropTaskEnd(name)
}
