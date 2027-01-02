package hostworkspace

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// runID is what a task's identifier may be: one component of a path, with no leading dot.
var runID = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,127}$`)

// ForgetRuns removes what the place keeps of the tasks runs of the workspace name: each task's
// worktree, branch and files in the workspace, and the records Claude Code and Codex keep of it, in
// the workspace, in its engine folder and in the person's own engine folders (bot ADR 0113). Of each
// conversation, named by its folder in the workspace, it removes those records and which session it
// is, and leaves the folder, the work of all its turns (bot ADR 0141). The Bot's memory and every
// other task's records stay. It follows no link out of a folder it removes from, needs no running
// workspace, and done again it removes what was left.
func (p *Provider) ForgetRuns(ctx context.Context, name v1alpha1.Name, runs, conversations []string) error {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return err
	}
	l := p.layout(name, false)
	engines := []string{l.engine, l.sharedFolder(".claude", "claude"), p.cfg.LoginDir}
	// A sharer shows its own engine folder over what its home's HOME holds.
	if l.shares == "" {
		engines = append(engines, filepath.Join(l.data, ".home", ".codex"))
	}
	for _, e := range p.cfg.Engines {
		engines = append(engines, e.LoginDir)
	}
	if p.cfg.ClaudeAccounts != "" {
		accounts, err := os.ReadDir(p.cfg.ClaudeAccounts)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for _, account := range accounts {
			if account.IsDir() {
				engines = append(engines, filepath.Join(p.cfg.ClaudeAccounts, account.Name()))
			}
		}
	}

	if err := p.forgetTaskEnd(name, runs); err != nil {
		return err
	}
	if err := p.forgetReached(name, runs); err != nil {
		return err
	}

	return forgetRuns(ctx, l.data, engines, runs, conversations)
}

// conversationsFolder holds the folder of each conversation and, beside it, which of the engine's
// sessions it is (package agenthome).
const conversationsFolder = "conversations"

// forgetRuns removes the runs' trees and the conversations' sessions from the data folder of a
// workspace, and the records of both from each engine folder of engines. A folder that is not there
// holds nothing.
func forgetRuns(ctx context.Context, data string, engines, runs, conversations []string) error {
	for _, run := range runs {
		if !runID.MatchString(run) {
			return fmt.Errorf("%q is no task's identifier", run)
		}
	}
	workdirs := map[string]bool{}
	for _, run := range runs {
		workdirs[path.Join(v1alpha1.DataPath, "tasks", run)] = true
	}
	for _, conversation := range conversations {
		if !runID.MatchString(conversation) {
			return errors.New("a conversation's folder is no name of one")
		}
		workdirs[path.Join(v1alpha1.DataPath, conversationsFolder, conversation)] = true
	}
	slices.Sort(engines)
	for _, dir := range slices.Compact(engines) {
		if dir == "" {
			continue
		}
		if err := inRoot(dir, func(root *os.Root) error { return forgetRecords(ctx, root, workdirs) }); err != nil {
			return fmt.Errorf("remove the records in %s: %w", dir, err)
		}
	}
	if err := inRoot(data, func(root *os.Root) error { return forgetTrees(ctx, root, runs) }); err != nil {
		return fmt.Errorf("remove the tasks' folders: %w", err)
	}
	// Last, so that a removal cut short leaves the conversation known, and done again finds it.
	if err := inRoot(data, func(root *os.Root) error {
		for _, conversation := range conversations {
			if err := root.RemoveAll(path.Join(conversationsFolder, conversation+".json")); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		return fmt.Errorf("remove the conversations' sessions: %w", err)
	}

	return nil
}

func inRoot(dir string, do func(*os.Root) error) error {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	return do(root)
}

// forgetTrees removes each run's worktree, attached files and branch (package agenthome).
func forgetTrees(ctx context.Context, root *os.Root, runs []string) error {
	branches := map[string]bool{}
	for _, run := range runs {
		for _, at := range []string{
			path.Join("tasks", run),
			path.Join("attachments", run),
			agenthome.RunSessionPath(run),
			path.Join("repo/.git/worktrees", run),
			path.Join("repo/.git/refs/heads/task", run),
			path.Join("repo/.git/logs/refs/heads/task", run),
		} {
			if err := root.RemoveAll(at); err != nil {
				return err
			}
		}
		branches["refs/heads/task/"+run] = true
	}

	return dropPacked(ctx, root, "repo/.git/packed-refs", branches)
}

// maxPackedRefs bounds the read of the refs git packed, which the Bot writes.
const maxPackedRefs = 16 << 20

// packedWaits bounds the wait for git to be done with the packed refs, which
// a run of a workspace that shares them may be rewriting.
const packedWaits = 10 * time.Second

// lockPacked takes git's lock of the file of refs at: the file beside it that
// only one writer makes, which then holds what takes at's place.
func lockPacked(ctx context.Context, root *os.Root, at string, mode fs.FileMode) (*os.File, error) {
	ctx, cancel := context.WithTimeout(ctx, packedWaits)
	defer cancel()
	for {
		lock, err := root.OpenFile(at+".lock", os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if !errors.Is(err, fs.ErrExist) {
			return lock, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%s is locked: %w", at, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// dropPacked takes the branches out of the refs git packed into one file. It takes git's lock only
// where the file names one of them, so that a lock a killed git left fails no other removal.
func dropPacked(ctx context.Context, root *os.Root, at string, branches map[string]bool) (err error) {
	_, mode, found, err := withoutRefs(root, at, branches)
	if err != nil || !found {
		return err
	}
	lock, err := lockPacked(ctx, root, at, mode)
	if err != nil {
		return err
	}
	renamed := false
	defer func() {
		closed := lock.Close()
		if !renamed {
			err = errors.Join(err, closed, root.Remove(at+".lock"))
		}
	}()
	// Read again under the lock, so that no writer's change is lost under this one.
	kept, _, found, err := withoutRefs(root, at, branches)
	if err != nil || !found {
		return err
	}
	if _, err := lock.Write(kept); err != nil {
		return err
	}
	if err := root.Rename(at+".lock", at); err != nil {
		return err
	}
	renamed = true

	return nil
}

// withoutRefs reads the file of refs at and answers it without the branches, with the file's mode,
// and whether it named any of them.
func withoutRefs(root *os.Root, at string, branches map[string]bool) ([]byte, fs.FileMode, bool, error) {
	info, err := root.Lstat(at)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxPackedRefs {
		return nil, 0, false, fmt.Errorf("%s is no file of refs", at)
	}
	raw, err := root.ReadFile(at)
	if err != nil {
		return nil, 0, false, err
	}
	var kept bytes.Buffer
	dropped := false
	peeled := false
	for line := range bytes.Lines(raw) {
		fields := strings.Fields(string(line))
		// A line that begins with ^ is of the ref above it.
		if bytes.HasPrefix(line, []byte("^")) && peeled {
			continue
		}
		peeled = len(fields) == 2 && branches[fields[1]]
		if peeled {
			dropped = true
			continue
		}
		kept.Write(line)
	}

	return kept.Bytes(), info.Mode().Perm(), dropped, nil
}

// forgetRecords removes what Claude Code and Codex keep in the engine folder root of what ran in the
// working folders.
func forgetRecords(ctx context.Context, root *os.Root, workdirs map[string]bool) error {
	if err := forgetProjects(root, workdirs); err != nil {
		return err
	}

	return forgetRollouts(ctx, root, workdirs)
}

// forgetProjects removes Claude Code's folders of the working folders, and of the folders below
// them, where a subagent in a worktree of its own ran.
func forgetProjects(root *os.Root, workdirs map[string]bool) error {
	projects, err := fs.ReadDir(root.FS(), "projects")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range projects {
		for workdir := range workdirs {
			name := guest.FolderName(workdir)
			at := path.Join("projects", entry.Name())
			below := false
			if strings.HasPrefix(entry.Name(), name+"-") && entry.IsDir() {
				// Another task's identifier may begin the same way, so the records say where it ran.
				if below, err = ranBelow(root, at, workdir); err != nil {
					return err
				}
			}
			if entry.Name() != name && !below {
				continue
			}
			if err := forgetProject(root, at); err != nil {
				return err
			}

			break
		}
	}

	return nil
}

// ranBelow reports whether a session of the project folder says it worked below workdir.
func ranBelow(root *os.Root, project, workdir string) (bool, error) {
	sessions, err := fs.ReadDir(root.FS(), project)
	if err != nil {
		return false, err
	}
	for _, entry := range sessions {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		cwd, err := sessionWorkdir(root, path.Join(project, entry.Name()))
		if err != nil {
			return false, err
		}
		if strings.HasPrefix(cwd, workdir+"/") {
			return true, nil
		}
	}

	return false, nil
}

// sessionWorkdir is the working folder the first line of a Claude Code record that names one says.
func sessionWorkdir(root *os.Root, at string) (string, error) {
	file, err := root.Open(at)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	lines := bufio.NewReader(io.LimitReader(file, maxRecordLine))
	for {
		line, err := lines.ReadBytes('\n')
		var said struct {
			Cwd string `json:"cwd"`
		}
		// A line that is no such object says no working folder.
		if json.Unmarshal(line, &said) == nil && said.Cwd != "" {
			return path.Clean(said.Cwd), nil
		}
		if errors.Is(err, io.EOF) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
	}
}

// forgetProject removes Claude Code's folder of a working folder, and first what it keeps elsewhere
// under each session the folder names, so that a removal cut short still finds them.
func forgetProject(root *os.Root, project string) error {
	info, err := root.Lstat(project)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		sessions, err := fs.ReadDir(root.FS(), project)
		if err != nil {
			return err
		}
		todos, err := fs.ReadDir(root.FS(), "todos")
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for _, entry := range sessions {
			session, ok := strings.CutSuffix(entry.Name(), ".jsonl")
			if !ok || !runID.MatchString(session) {
				continue
			}
			kept := []string{
				path.Join("file-history", session), path.Join("session-env", session),
				path.Join("tasks", session), path.Join("debug", session+".txt"),
			}
			for _, todo := range todos {
				if strings.HasPrefix(todo.Name(), session+"-") {
					kept = append(kept, path.Join("todos", todo.Name()))
				}
			}
			for _, at := range kept {
				if err := root.RemoveAll(at); err != nil {
					return err
				}
			}
		}
	}

	return root.RemoveAll(project)
}

// forgetRollouts removes each file Codex recorded a run in one of the working folders, or below, in.
func forgetRollouts(ctx context.Context, root *os.Root, workdirs map[string]bool) error {
	if info, err := root.Lstat("sessions"); errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		return nil
	} else if err != nil {
		return err
	}

	return fs.WalkDir(root.FS(), "sessions", func(at string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if ok, err := path.Match("rollout-*.jsonl", entry.Name()); err != nil || !ok || !entry.Type().IsRegular() {
			return err
		}
		workdir, err := rolloutWorkdir(root, at)
		if err != nil || !underOne(workdirs, workdir) {
			return err
		}

		return root.Remove(at)
	})
}

// underOne reports whether dir is one of the working folders or below one.
func underOne(workdirs map[string]bool, dir string) bool {
	for ; dir != "/" && dir != "."; dir = path.Dir(dir) {
		if workdirs[dir] {
			return true
		}
	}

	return false
}

// maxRecordLine bounds what is read of an engine's record for its working folder. Codex's first line
// holds the run's instructions too.
const maxRecordLine = 16 << 20

// rolloutWorkdir is the working folder the first line of a Codex record says, empty where it says none.
func rolloutWorkdir(root *os.Root, at string) (string, error) {
	file, err := root.Open(at)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	line, err := bufio.NewReader(io.LimitReader(file, maxRecordLine)).ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	var first struct {
		Payload struct {
			Cwd string `json:"cwd"`
		} `json:"payload"`
	}
	// A line that is no such object says no working folder.
	if json.Unmarshal(line, &first) != nil {
		return "", nil
	}

	return path.Clean(first.Payload.Cwd), nil
}
