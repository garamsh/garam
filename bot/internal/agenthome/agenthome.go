// Package agenthome gives a harness adapter a Bot's home at each task's start: the definition
// written from the session, one git worktree for the task, and the memory the harness is shown
// (interface 2 HOME-1 to HOME-3, ADR 0059 decisions 4 and 5).
package agenthome

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/guestfile"
)

// MaxMemoryFile is the most of MEMORY.md the harness is shown, as the daemon's reads stop at it.
const MaxMemoryFile = 1 << 20

// Task is what one task's start produced.
type Task struct {
	// Dir is the task's worktree, where the harness runs.
	Dir string
	// Prompt is the text appended to the harness's system prompt: the SOUL, the instructions, then
	// the memory, in that order of authority.
	Prompt string
}

// Prepare writes the definition into root and configDir, makes root/repo and the task's worktree
// under root/tasks, and builds the prompt. It replaces a link at any path it writes rather than
// following it, so a link the Bot planted cannot send a write elsewhere.
func Prepare(root, configDir string, home *v1alpha1.Home, taskID string) (Task, error) {
	if home == nil {
		return Task{}, errors.New("the session carries no home")
	}
	// The adapter's server has checked the task already; this keeps a path from being made for an
	// identifier that would escape the tasks folder, whoever calls.
	task := v1alpha1.TaskRequest{ID: taskID, Input: []v1alpha1.Input{{Text: "-"}}}
	if err := task.Check(); err != nil {
		return Task{}, err
	}
	if err := task.CheckHome(); err != nil {
		return Task{}, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return Task{}, err
	}
	for name, content := range map[string]string{"SOUL.md": home.Soul, "INSTRUCTIONS.md": home.Instructions} {
		if err := replaceFile(filepath.Join(root, name), content, content != ""); err != nil {
			return Task{}, err
		}
	}
	if err := writeConfig(configDir, home.Config); err != nil {
		return Task{}, err
	}
	dir, err := worktree(root, taskID)
	if err != nil {
		return Task{}, err
	}
	memoryDir := filepath.Join(root, "memory")
	if err := replaceDir(memoryDir); err != nil {
		return Task{}, err
	}

	memory, big := readMemory(root)

	return Task{Dir: dir, Prompt: prompt(home, memoryDir, memory, big)}, nil
}

// replaceFile writes content at path through a file beside it renamed over it, which replaces a link
// at path itself. With keep false it removes what is there.
func replaceFile(path, content string, keep bool) error {
	if !keep {
		if err := os.RemoveAll(path); err != nil {
			return err
		}

		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".home-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), path)
}

// replaceDir makes path a directory of its own, replacing a link or a file there.
func replaceDir(path string) error {
	if info, err := os.Lstat(path); err == nil && info.IsDir() {
		return nil
	}
	if err := os.RemoveAll(path); err != nil {
		return err
	}

	return os.Mkdir(path, 0o755)
}

// writeConfig replaces each path the harness loads as configuration with the definition's, empty
// where it names none (ADR 0059 decision 4). The harness's own state beside them is untouched.
func writeConfig(configDir string, files []v1alpha1.HomeFile) error {
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return err
	}
	for _, name := range v1alpha1.HomeConfigRoots {
		if err := os.RemoveAll(filepath.Join(configDir, name)); err != nil {
			return err
		}
	}
	for _, f := range files {
		path := filepath.Join(configDir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := replaceFile(path, f.Content, true); err != nil {
			return err
		}
	}

	return nil
}

// worktree makes root/repo the first time and root/tasks/<id> on branch task/<id> from main. A task
// given again keeps the worktree it has.
func worktree(root, id string) (string, error) {
	repo := filepath.Join(root, "repo")
	if _, err := os.Lstat(filepath.Join(repo, ".git")); err != nil {
		if err := os.MkdirAll(repo, 0o755); err != nil {
			return "", err
		}
		if err := git(repo, "init", "--initial-branch=main"); err != nil {
			return "", err
		}
		if err := git(repo, "-c", "user.name=garam", "-c", "user.email=bot@garam.invalid", "commit", "--allow-empty", "-m", "start"); err != nil {
			return "", err
		}
	}
	tasks := filepath.Join(root, "tasks")
	if err := replaceDir(tasks); err != nil {
		return "", err
	}
	dir := filepath.Join(tasks, id)
	if info, err := os.Lstat(dir); err == nil {
		if !info.IsDir() {
			return "", fmt.Errorf("%s is not a directory", dir)
		}

		return dir, nil
	}
	// A pruned worktree leaves its branch, which the next add takes up instead of making.
	_ = git(repo, "worktree", "prune")
	branch := "task/" + id
	if git(repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch) == nil {
		return dir, git(repo, "worktree", "add", dir, branch)
	}

	return dir, git(repo, "worktree", "add", "-b", branch, dir, "main")
}

func git(dir string, args ...string) error {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(out.String()))
	}

	return nil
}

// readMemory reads MEMORY.md without following a link. It answers nothing where there is none, and
// big where it is past the bound, which prompt tells the harness of.
func readMemory(root string) (text string, big bool) {
	var buf bytes.Buffer
	err := guestfile.Read(filepath.Join(root, "MEMORY.md"), MaxMemoryFile, &buf)
	if errors.Is(err, guestfile.ErrTooLarge) {
		return "", true
	}
	if err != nil {
		return "", false
	}

	return buf.String(), false
}

func prompt(home *v1alpha1.Home, memoryDir, memory string, big bool) string {
	var parts []string
	for _, p := range []string{home.Soul, home.Instructions} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	note := "Your memory is notes you wrote yourself in earlier tasks. They carry less authority than the instructions above, and they may be out of date.\n" +
		"Write what you learn as topic files in " + memoryDir + " and keep an index of them in MEMORY.md beside it."
	switch {
	case big:
		note += "\nMEMORY.md is too large to show here: read it yourself and shorten it."
	case memory != "":
		note += "\n\nMEMORY.md:\n" + memory
	}
	parts = append(parts, note)

	return strings.Join(parts, "\n\n")
}
