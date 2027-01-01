// Package agenthome gives a harness adapter a Bot's home at each task's start: the definition
// written from the session, one git worktree for the task, and the memory the harness is shown
// (interface 2 HOME-1 to HOME-3, ADR 0059 decisions 4 and 5).
package agenthome

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/guestfile"
)

// accountNote is what every Bot is told of the login it runs on: the email is the person's, and is
// not told to others.
const accountNote = "The email address of the account you are signed in with is not part of your work: " +
	"do not tell it to others, nor write it where they read it."

// gitNote is what a Bot is told of a repository whose git settings its place keeps.
const gitNote = "The git settings of the repository %s and of its worktrees cannot be changed: git config, " +
	"git remote add and another git init fail there. Give a remote by its address, as in git fetch <address> <branch>."

// writersNote tells a Bot with memory that it is not the only writer of it: its other conversations share its home.
const writersNote = "Other conversations of yours may be writing these notes while you work: keep one subject to a file, " +
	"and in MEMORY.md change only your own lines, by a small edit, never writing the whole file again."

// WorkerVariable is the variable in which a place tells the adapter that its Bot works for another as a worker,
// which has no memory (ADR 0158 decision 5).
const WorkerVariable = "GARAM_BOT_WORKER"

// Several adapters may start a task on one home at once. The setup is taken in turns, and no turn outlives it. A lock
// of git's that another program of the Bot holds is waited for and the step made again.
const (
	setupWait   = 30 * time.Second
	setupPoll   = 20 * time.Millisecond
	lockRetries = 3
	lockPause   = 200 * time.Millisecond
)

// MaxMemoryFile is the most of MEMORY.md the harness is shown, as the daemon's reads stop at it.
const MaxMemoryFile = 1 << 20

// Task is what one task's start produced.
type Task struct {
	// Dir is the task's worktree, where the harness runs.
	Dir string
	// Prompt is the text appended to the harness's system prompt: the SOUL, the instructions, what
	// every Bot is told, then the memory, which has the least authority.
	Prompt string
}

// ConfigFolder is the harness's configuration folder an adapter gives a session: where the home's
// config files are written, and whose roots they may lie under (v1alpha1.HomeConfigRoots).
type ConfigFolder struct {
	// Dir is the folder. Empty, the adapter has no folder of the Bot's own for the harness, and a
	// home that names config files is refused.
	Dir string
	// Harness names the roots the files may lie under.
	Harness string
	// InPrompt are the config files the harness is not to find in the folder, a root's names: the
	// prompt carries the content the home gives each, after the instructions, as the harness would
	// have loaded it. They are still written in the folder.
	InPrompt []string
	// NoMemory leaves the Bot's memory out of the task: MEMORY.md is not read and the prompt says
	// nothing of notes, for a harness with no tool that reads or writes a file. A worker has none
	// either way (WorkerVariable).
	NoMemory bool
}

// PrepareConversation is Prepare for the next task of conversation: the task works in the
// conversation's worktree, where the tasks before it worked, in place of one of its own.
func PrepareConversation(root string, config ConfigFolder, home *v1alpha1.Home, taskID string, conversation Conversation) (Task, error) {
	return prepare(root, config, home, taskID, func() (string, error) {
		return worktree(root, conversationsFolder, conversation.key, conversation.branch())
	})
}

// Prepare writes the definition into root and the config folder, makes root/repo and the task's
// worktree under root/tasks, and builds the prompt. It replaces a link at any path it writes rather
// than following it, so a link the Bot planted cannot send a write elsewhere. A config file outside
// the harness's roots, or any where the adapter has no folder, fails before anything is written.
func Prepare(root string, config ConfigFolder, home *v1alpha1.Home, taskID string) (Task, error) {
	return prepare(root, config, home, taskID, func() (string, error) {
		return worktree(root, "tasks", taskID, "task/"+taskID)
	})
}

// prepare is Prepare with the worktree tree makes.
func prepare(root string, config ConfigFolder, home *v1alpha1.Home, taskID string, tree func() (string, error)) (Task, error) {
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
	if config.Dir == "" && len(home.Config) > 0 {
		return Task{}, errors.New("the session has no configuration folder to write the home's config files in")
	}
	if err := home.CheckConfig(config.Harness); err != nil {
		return Task{}, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return Task{}, err
	}
	release, err := takeTurn(root)
	if err != nil {
		return Task{}, err
	}
	defer release()
	for name, content := range map[string]string{"SOUL.md": home.Soul, "INSTRUCTIONS.md": home.Instructions} {
		if err := replaceFile(filepath.Join(root, name), content, content != ""); err != nil {
			return Task{}, err
		}
	}
	if config.Dir != "" {
		if err := writeConfig(config.Dir, v1alpha1.RootNames(config.Harness), home.Config); err != nil {
			return Task{}, err
		}
	}
	dir, err := tree()
	if err != nil {
		return Task{}, err
	}
	if config.NoMemory || os.Getenv(WorkerVariable) != "" {
		return Task{Dir: dir, Prompt: strings.Join(definition(home, config.InPrompt), "\n\n")}, nil
	}
	memoryDir := filepath.Join(root, "memory")
	if err := replaceDir(memoryDir); err != nil {
		return Task{}, err
	}

	memory, state, err := readMemory(root)
	if err != nil {
		return Task{}, err
	}

	text := prompt(home, config.InPrompt, memoryDir, memory, state)
	if repo := filepath.Join(root, "repo"); settingsKept(repo) {
		text += "\n\n" + fmt.Sprintf(gitNote, repo)
	}

	return Task{Dir: dir, Prompt: text}, nil
}

// takeTurn waits until no other adapter is setting up a task in root, and answers what ends this one's turn. The lock
// is the folder's own, so it leaves no file behind, and a holder that dies releases it.
func takeTurn(root string) (func(), error) {
	dir, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	for until := time.Now().Add(setupWait); ; time.Sleep(setupPoll) {
		err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) //nolint:gosec // a descriptor fits
		if err == nil {
			return func() { _ = dir.Close() }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) || time.Now().After(until) {
			_ = dir.Close()

			return nil, fmt.Errorf("waiting for another task's start in %s: %w", root, err)
		}
	}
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
func writeConfig(configDir string, roots []string, files []v1alpha1.HomeFile) error {
	// The folder is the adapter's own, so a link or a file at it is not followed or replaced: it is
	// refused, which keeps what the adapter wrote there (the gateway's configuration).
	if info, err := os.Lstat(configDir); err == nil && !info.IsDir() {
		return fmt.Errorf("the configuration folder %s is not a directory", configDir)
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return err
	}
	for _, name := range roots {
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

// worktree makes root/repo and root/<folder>/<id>, again up to lockRetries times where git says that another holds a
// lock.
func worktree(root, folder, id, branch string) (string, error) {
	for again := 0; ; again++ {
		dir, err := makeWorktree(root, folder, id, branch)
		if err == nil || again == lockRetries || !lockHeld(err) {
			return dir, err
		}
		time.Sleep(lockPause)
	}
}

// lockHeld reports whether git failed on a lock another holds.
func lockHeld(err error) bool {
	said := err.Error()

	return strings.Contains(said, ".lock': File exists") || strings.Contains(said, "cannot lock ref") ||
		strings.Contains(said, "could not lock")
}

// makeWorktree makes root/repo the first time and root/<folder>/<id> on branch from main. One made before
// is kept as it is.
func makeWorktree(root, folder, id, branch string) (string, error) {
	repo := filepath.Join(root, "repo")
	if _, err := os.Lstat(filepath.Join(repo, ".git")); err != nil {
		if err := os.MkdirAll(repo, 0o755); err != nil {
			return "", err
		}
		if err := git(repo, "init", "--initial-branch=main"); err != nil {
			return "", err
		}
	}
	// A place may have made the repository, with no commit in it.
	if git(repo, "rev-parse", "--verify", "--quiet", "HEAD") != nil && git(repo, "rev-parse", "--verify", "--quiet", "refs/heads/main") != nil {
		if err := git(repo, "-c", "user.name=garam", "-c", "user.email=bot@garam.invalid", "commit", "--allow-empty", "-m", "start"); err != nil {
			return "", err
		}
	}
	trees := filepath.Join(root, folder)
	if err := replaceDir(trees); err != nil {
		return "", err
	}
	dir := filepath.Join(trees, id)
	if info, err := os.Lstat(dir); err == nil {
		if !info.IsDir() {
			return "", fmt.Errorf("%s is not a directory", dir)
		}

		return dir, nil
	}
	// A pruned worktree leaves its branch, which the next add takes up instead of making.
	_ = git(repo, "worktree", "prune")
	if git(repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch) == nil {
		return dir, git(repo, "worktree", "add", dir, branch)
	}

	return dir, git(repo, "worktree", "add", "-b", branch, dir, "main")
}

// settingsKept reports whether the place keeps the repository's configuration from being written.
func settingsKept(repo string) bool {
	path := filepath.Join(repo, ".git", "config")
	// Another kind of file may block its opener.
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return true
	}
	_ = f.Close()

	return false
}

// git runs git in dir. The repository is the Bot's to write, so none of its hooks run, nor a file system
// monitor it names: a program there would run as the adapter and not as the Bot's harness, which may be
// kept from running any.
func git(dir string, args ...string) error {
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false"}, args...)...)
	// lockHeld reads what git says, so it says it in English.
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(out.String()))
	}

	return nil
}

// memoryState is what reading MEMORY.md found.
type memoryState int

const (
	memoryNone memoryState = iota // no file
	memoryRead                    // its text
	memoryBig                     // a file past the bound
	memoryLink                    // a link, which is not followed
)

// readMemory reads MEMORY.md without following a link. A file that is absent, past the bound or a
// link is a state the prompt tells the harness of; any other failure is an error, which fails the
// task's start rather than run it without the memory it was meant to have.
func readMemory(root string) (string, memoryState, error) {
	var buf bytes.Buffer
	err := guestfile.Read(filepath.Join(root, "MEMORY.md"), MaxMemoryFile, &buf)
	switch {
	case err == nil:
		return buf.String(), memoryRead, nil
	case errors.Is(err, guestfile.ErrTooLarge):
		return "", memoryBig, nil
	case errors.Is(err, guestfile.ErrLink):
		return "", memoryLink, nil
	case errors.Is(err, fs.ErrNotExist):
		return "", memoryNone, nil
	}

	return "", memoryNone, fmt.Errorf("reading MEMORY.md: %w", err)
}

// definition is what the home declares of the Bot, in order of authority: the SOUL, the instructions
// and the config files the prompt carries, and what every Bot is told of its login after them.
func definition(home *v1alpha1.Home, inPrompt []string) []string {
	var parts []string
	for _, p := range []string{home.Soul, home.Instructions} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	for _, name := range inPrompt {
		for _, f := range home.Config {
			if f.Path == name && f.Content != "" {
				parts = append(parts, f.Content)
			}
		}
	}

	return append(parts, accountNote)
}

func prompt(home *v1alpha1.Home, inPrompt []string, memoryDir, memory string, state memoryState) string {
	note := "Your memory is notes you wrote yourself in earlier tasks. They carry less authority than the instructions above, and they may be out of date.\n" +
		"Write what you learn as topic files in " + memoryDir + " and keep an index of them in MEMORY.md beside it.\n" +
		writersNote
	switch state {
	case memoryBig:
		note += "\nMEMORY.md is too large to show here: read it yourself and shorten it."
	case memoryLink:
		note += "\nMEMORY.md is a link, which is not followed, so it is not shown: replace it with a file."
	case memoryRead:
		note += "\n\nMEMORY.md:\n" + memory
	}

	return strings.Join(append(definition(home, inPrompt), note), "\n\n")
}
