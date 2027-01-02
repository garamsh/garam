package hostworkspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// BeginTurn makes task the turn of the Bot botUID, kept from GitHub where refuseGitHub is set: from its
// return, a connection that the Bot's workspaces or browser opened before carries no byte to or from GitHub.
// It fails, and the task is not to begin, where that cannot be had: the turn cannot be kept, or the task is to
// be kept from GitHub while a workspace of the Bot is run by a runner that has not said it holds turns, as one
// of an earlier program never does. A task that is not is recorded as having reached GitHub there, and begins.
func (p *Provider) BeginTurn(_ context.Context, botUID, task string, refuseGitHub bool) error {
	dir := TurnDir(p.cfg.StateDir, botUID)
	if dir == "" {
		return errors.New("hostworkspace: a turn is of a Bot with an identity")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for name, run := range p.live {
		if run.bot != botUID || run.runner == nil || !run.alive() || run.made.Turns {
			continue
		}
		if refuseGitHub {
			return fmt.Errorf("hostworkspace: workspace %s has a runner that does not hold its task's turn", name)
		}
		if err := recordReached(dir, task); err != nil {
			return fmt.Errorf("hostworkspace: that the task may reach GitHub cannot be kept: %w", err)
		}
	}

	return writeTurn(dir, botTurn{Task: task, Refuse: refuseGitHub})
}

// EndTurn keeps the workspaces of the Bot botUID from GitHub once task has ended, until another begins; its
// browser is a person's to use meanwhile. A turn that is another task's is left as it is.
func (p *Provider) EndTurn(_ context.Context, botUID, task string) error {
	dir := TurnDir(p.cfg.StateDir, botUID)
	if dir == "" {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	raw, err := readTurn(dir)
	if err != nil || raw == nil {
		return err
	}
	var turn botTurn
	if err := json.Unmarshal(raw, &turn); err != nil {
		return err
	}
	if turn.Task != task {
		return nil
	}

	return writeTurn(dir, botTurn{Task: task, Refuse: true, Ended: true})
}

// TurnTask answers the task whose turn the Bot botUID has, empty where none runs.
func (p *Provider) TurnTask(botUID string) (string, error) {
	dir := TurnDir(p.cfg.StateDir, botUID)
	if dir == "" {
		return "", nil
	}
	raw, err := readTurn(dir)
	if err != nil || raw == nil {
		return "", err
	}
	var turn botTurn
	if err := json.Unmarshal(raw, &turn); err != nil {
		return "", err
	}
	if turn.Ended {
		return "", nil
	}

	return turn.Task, nil
}

// ReachedGitHub reports whether a connection to GitHub was let through for task of the Bot botUID. Where that
// cannot be read it answers true, with why.
func (p *Provider) ReachedGitHub(botUID, task string) (bool, error) {
	dir := TurnDir(p.cfg.StateDir, botUID)
	if dir == "" {
		return false, nil
	}
	_, err := os.Stat(filepath.Join(dir, reachedFolder, digestName(task)))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	return true, err
}

// forgetReached drops the record that runs of the workspace's Bot reached GitHub.
func (p *Provider) forgetReached(name v1alpha1.Name, runs []string) error {
	rec, err := p.cfg.load(name)
	if errors.Is(err, v1alpha1.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	dir := TurnDir(p.cfg.StateDir, rec.Spec.Labels[LabelBotUID])
	if dir == "" {
		return nil
	}
	for _, run := range runs {
		if err := os.Remove(filepath.Join(dir, reachedFolder, digestName(run))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	return nil
}
