package hostworkspace

import (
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
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
)

// opencode keeps the words of every session in one database and in files
// beside it, which only opencode itself can tell apart. Removing a session is
// therefore queued on the host and run in a sandbox that has the workspace's
// files, no network and no login (bot ADR 0113).

const (
	openCodeHarness  = "opencode"
	openCodeDatabase = "opencode.db"
	// queueFile is beside the workspace's folders, where no sandbox reaches.
	queueFile = "forget.json"
	// maxExport bounds what is read of one session's export.
	maxExport = 64 << 20
	// maxSessions bounds the sessions followed from the ones queued.
	maxSessions = 200
	// forgetTimeout bounds one command of opencode's or SQLite's.
	forgetTimeout = 2 * time.Minute
)

// ErrNoSQLite is a removal that needs the sqlite3 program where there is none.
// Nothing stays queued for it.
var ErrNoSQLite = errors.New("this computer has no sqlite3, which clearing opencode's database needs")

var (
	// An export is a text the Bot can write, so no path is taken from it: only
	// names of the two shapes opencode gives its output files.
	outputName   = regexp.MustCompile(`tool_[A-Za-z0-9]+|sh_[A-Za-z0-9]+\.out`)
	sessionName  = regexp.MustCompile(`ses_[A-Za-z0-9]+`)
	majorVersion = regexp.MustCompile(`(\d+)\.\d+\.\d+`)
)

// SessionQueue is what is still to remove of a workspace's opencode sessions.
type SessionQueue struct {
	// Bot is whose workspace it is, so that a removal waits for its task.
	Bot string `json:"bot"`
	// Sessions are those the home recorded for what was forgotten.
	Sessions []string `json:"sessions"`
	// Workdirs are the folders those ran in, whose snapshots go too.
	Workdirs []string `json:"workdirs"`
	// Files are the output files the sessions name, read before they are
	// removed, since afterwards nothing names them.
	Files []string `json:"files,omitempty"`
}

// QueueSessions records, before the tasks' records are removed, which of
// opencode's sessions are to be removed for them, and answers the tasks of
// runs whose session the workspace recorded. conversations are the names the
// conversations were given.
func (p *Provider) QueueSessions(ctx context.Context, name v1alpha1.Name, bot string, runs, conversations []string) ([]string, error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return nil, err
	}
	data := p.layout(name, false).data
	var recorded, sessions, workdirs []string
	for _, run := range runs {
		if !runID.MatchString(run) {
			return nil, fmt.Errorf("%q is no task's identifier", run)
		}
		if id := agenthome.RunSession(data, run); id != "" {
			recorded, sessions = append(recorded, run), append(sessions, id)
		}
		workdirs = append(workdirs, path.Join(v1alpha1.DataPath, "tasks", run))
	}
	for _, conversation := range conversations {
		kept := agenthome.NewConversation(data, conversation)
		if id := kept.Session(); id != "" {
			sessions = append(sessions, id)
		}
		workdirs = append(workdirs, path.Join(v1alpha1.DataPath, conversationsFolder, kept.Folder()))
	}
	if len(sessions) == 0 {
		return recorded, nil
	}
	p.forgetting.Lock()
	defer p.forgetting.Unlock()
	queue, err := p.readQueue(name)
	if err != nil {
		return nil, err
	}
	queue.Bot = bot
	queue.Sessions = union(queue.Sessions, sessions)
	queue.Workdirs = union(queue.Workdirs, workdirs)

	return recorded, p.writeQueue(name, queue)
}

// QueuedSessions are the workspaces that have sessions still to remove, each
// with its Bot.
func (p *Provider) QueuedSessions() (map[v1alpha1.Name]string, error) {
	found, err := filepath.Glob(p.cfg.dir("*") + string(filepath.Separator) + queueFile)
	if err != nil {
		return nil, err
	}
	queued := map[v1alpha1.Name]string{}
	for _, at := range found {
		name := v1alpha1.Name(filepath.Base(filepath.Dir(at)))
		p.forgetting.Lock()
		queue, err := p.readQueue(name)
		p.forgetting.Unlock()
		if err != nil {
			return nil, err
		}
		if len(queue.Sessions) > 0 {
			queued[name] = queue.Bot
		}
	}

	return queued, nil
}

// ForgetQueued removes the sessions queued for the workspace, with every word
// opencode keeps of them. It answers nil only where all of it is gone; what
// failed stays queued, to be done again. No run of the Bot may be in hand.
func (p *Provider) ForgetQueued(ctx context.Context, name v1alpha1.Name) error {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return err
	}
	p.forgetting.Lock()
	defer p.forgetting.Unlock()
	queue, err := p.readQueue(name)
	if err != nil || len(queue.Sessions) == 0 {
		return err
	}
	l := p.layout(name, false)
	stores, err := openCodeStores(l)
	if err != nil {
		return err
	}
	for _, store := range stores {
		engine, err := p.openCode(ctx, l, store)
		if err != nil {
			return err
		}
		err = engine.forget(ctx, &queue, func() error { return p.writeQueue(name, queue) })
		if errors.Is(err, ErrNoSQLite) {
			return errors.Join(err, p.dropQueue(name))
		}
		if err != nil {
			return err
		}
	}

	return p.dropQueue(name)
}

func (p *Provider) readQueue(name v1alpha1.Name) (SessionQueue, error) {
	raw, err := os.ReadFile(filepath.Join(p.cfg.dir(name), queueFile))
	if errors.Is(err, fs.ErrNotExist) {
		return SessionQueue{}, nil
	}
	if err != nil {
		return SessionQueue{}, err
	}
	var queue SessionQueue
	if err := json.Unmarshal(raw, &queue); err != nil {
		return SessionQueue{}, fmt.Errorf("read what is to be removed of %s: %w", name, err)
	}

	return queue, nil
}

func (p *Provider) writeQueue(name v1alpha1.Name, queue SessionQueue) error {
	raw, err := json.Marshal(queue)
	if err != nil {
		return err
	}
	at := filepath.Join(p.cfg.dir(name), queueFile)
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(at+".next", raw, 0o600); err != nil {
		return err
	}

	return os.Rename(at+".next", at)
}

func (p *Provider) dropQueue(name v1alpha1.Name) error {
	err := os.Remove(filepath.Join(p.cfg.dir(name), queueFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

func union(a, b []string) []string {
	all := slices.Concat(a, b)
	slices.Sort(all)

	return slices.Compact(all)
}

// openCodeStore is one folder opencode keeps its data in: host is where it is,
// and root and under name it for removal without a link followed out.
type openCodeStore struct {
	root, under string
	// login is set where the folder is the workspace's engine folder, which the
	// workspace shows over its HOME.
	login bool
}

func (s openCodeStore) host() string { return filepath.Join(s.root, filepath.FromSlash(s.under)) }

// openCodeStores are the folders of the workspace that hold a database: its
// engine folder where it has one, and the one in its HOME.
func openCodeStores(l layout) ([]openCodeStore, error) {
	all := []openCodeStore{
		{root: l.engine, under: ".", login: true},
		{root: l.data, under: ".home/.local/share/opencode"},
	}
	var found []openCodeStore
	for _, store := range all {
		err := inRoot(store.root, func(root *os.Root) error {
			if err := realFolder(root, store.under); err != nil {
				return err
			}
			info, err := root.Lstat(path.Join(store.under, openCodeDatabase))
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err == nil && !info.Mode().IsRegular() {
				return fmt.Errorf("%s is no file", openCodeDatabase)
			}
			if err == nil {
				found = append(found, store)
			}

			return err
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("look for opencode's database: %w", err)
		}
	}

	return found, nil
}

// realFolder reports an error where any component of dir is not a folder of its
// own: a link there could lead a removal into the Bot's worktrees.
func realFolder(root *os.Root, dir string) error {
	if dir == "." {
		return nil
	}
	at := ""
	for _, part := range strings.Split(dir, "/") {
		at = path.Join(at, part)
		info, err := root.Lstat(at)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%s is no folder of its own", at)
		}
	}

	return nil
}

// openCode is opencode as it is run on one store.
type openCode struct {
	store openCodeStore
	// run runs argv in the sandbox and answers its exit code and what it printed.
	run func(ctx context.Context, argv []string) (int, []byte, error)
	// program is the command opencode starts by.
	program []string
	// database is the database's path as the sandbox shows it.
	database string
}

// forget removes the queue's sessions from the store. save keeps the queue as
// it grows, so that a removal cut short goes on where it stopped.
func (o openCode) forget(ctx context.Context, queue *SessionQueue, save func() error) error {
	major, err := o.version(ctx)
	if err != nil {
		return err
	}
	// Since 2.0 a command would otherwise start a background server.
	var alone []string
	if major >= 2 {
		alone = []string{"--standalone"}
		if code, _, err := o.run(ctx, []string{"sqlite3", "-version"}); err != nil || code != 0 {
			return errors.Join(ErrNoSQLite, err)
		}
	}
	files, err := o.named(ctx, major, alone, queue.Sessions)
	if err != nil {
		return err
	}
	queue.Files = union(queue.Files, files)
	if err := save(); err != nil {
		return err
	}
	for _, session := range queue.Sessions {
		argv := slices.Concat(o.program, []string{"session", "delete"}, alone, []string{session})
		if _, err := o.must(ctx, argv); err != nil && !errors.Is(err, errNoSession) {
			return fmt.Errorf("remove a session: %w", err)
		}
	}
	if err := o.clear(ctx, major); err != nil {
		return fmt.Errorf("clear the database of what was removed: %w", err)
	}

	return o.removeFiles(ctx, queue)
}

func (o openCode) version(ctx context.Context) (int, error) {
	out, err := o.must(ctx, append(slices.Clone(o.program), "--version"))
	if err != nil {
		return 0, fmt.Errorf("ask opencode its version: %w", err)
	}
	found := majorVersion.FindSubmatch(out)
	if found == nil {
		return 0, fmt.Errorf("opencode names no version: %q", out)
	}

	return strconv.Atoi(string(found[1]))
}

var errNoSession = errors.New("opencode has no such session")

// must runs argv, which is to exit with zero.
func (o openCode) must(ctx context.Context, argv []string) ([]byte, error) {
	code, out, err := o.run(ctx, argv)
	switch {
	case err != nil:
		return nil, err
	case code != 0 && bytes.Contains(out, []byte("Session not found")):
		return nil, errNoSession
	case code != 0:
		return nil, fmt.Errorf("%s exited %d", argv[0], code)
	}

	return out, nil
}

// named is the output files that the sessions, and those they started, name.
func (o openCode) named(ctx context.Context, major int, alone, sessions []string) ([]string, error) {
	var files []string
	seen := map[string]bool{}
	for next := slices.Clone(sessions); len(next) > 0; {
		session := next[0]
		next = next[1:]
		if seen[session] {
			continue
		}
		if seen[session] = true; len(seen) > maxSessions {
			return nil, fmt.Errorf("the sessions name more than %d sessions", maxSessions)
		}
		command := []string{"export"}
		if major >= 2 {
			command = []string{"session", "export"}
		}
		out, err := o.must(ctx, slices.Concat(o.program, command, alone, []string{session}))
		if errors.Is(err, errNoSession) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read a session before removing it: %w", err)
		}
		for _, name := range outputName.FindAll(out, -1) {
			files = union(files, []string{string(name)})
		}
		for _, other := range sessionName.FindAll(out, -1) {
			next = append(next, string(other))
		}
	}

	return files, nil
}

// clear rewrites the database without its free space, where the words of a
// removed session stay, and empties its write-ahead log.
func (o openCode) clear(ctx context.Context, major int) error {
	const vacuum, checkpoint = "VACUUM", "PRAGMA wal_checkpoint(TRUNCATE)"
	var out []byte
	var err error
	if major >= 2 {
		// -init keeps any .sqliterc unread.
		out, err = o.must(ctx, []string{
			"sqlite3", "-batch", "-bail", "-init", "/dev/null", o.database,
			"PRAGMA busy_timeout=10000", vacuum, checkpoint,
		})
	} else {
		if _, err = o.must(ctx, slices.Concat(o.program, []string{"db", vacuum})); err == nil {
			out, err = o.must(ctx, slices.Concat(o.program, []string{"db", checkpoint}))
		}
	}
	if err != nil {
		return err
	}
	// The checkpoint's row begins with 1 where another held the database.
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	row := strings.FieldsFunc(lines[len(lines)-1], func(r rune) bool { return r == '|' || r == '\t' || r == ' ' })
	if len(row) == 0 || row[0] != "0" {
		return errors.New("the database is in use")
	}

	return nil
}

// kept reports whether a session that remains names the file.
func (o openCode) kept(ctx context.Context, name string) (bool, error) {
	argv := []string{"grep", "-a", "-q", "-F", "-e", name, "--", o.database}
	err := inRoot(o.store.root, func(root *os.Root) error {
		info, err := root.Lstat(path.Join(o.store.under, openCodeDatabase+"-wal"))
		if err == nil && info.Mode().IsRegular() {
			argv = append(argv, o.database+"-wal")
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}

		return err
	})
	if err != nil {
		return false, err
	}
	code, _, err := o.run(ctx, argv)
	switch {
	case err != nil:
		return false, err
	case code > 1:
		return false, fmt.Errorf("grep exited %d", code)
	}

	return code == 0, nil
}

// removeFiles removes what opencode keeps of the sessions outside its
// database: their output files, the snapshots of their folders, and its logs,
// which are one for all sessions. No worktree is under any of these.
func (o openCode) removeFiles(ctx context.Context, queue *SessionQueue) error {
	var gone []string
	for _, name := range queue.Files {
		kept, err := o.kept(ctx, name)
		if err != nil {
			return err
		}
		if !kept {
			gone = append(gone, name)
		}
	}

	return inRoot(o.store.root, func(root *os.Root) error {
		at := func(parts ...string) string { return path.Join(append([]string{o.store.under}, parts...)...) }
		for _, name := range gone {
			if err := removeOutput(root, at("tool-output"), name); err != nil {
				return err
			}
			shells, err := folders(root, at("shell"))
			if err != nil {
				return err
			}
			for _, project := range shells {
				if err := removeOutput(root, at("shell", project), name); err != nil {
					return err
				}
			}
		}
		projects, err := folders(root, at("snapshot"))
		if err != nil {
			return err
		}
		for _, project := range projects {
			for _, workdir := range queue.Workdirs {
				if err := root.RemoveAll(at("snapshot", project, snapshotName(workdir))); err != nil {
					return err
				}
			}
		}

		return removeLogs(root, at("log"))
	})
}

// folders are the folders of dir, none where there is no dir.
func folders(root *os.Root, dir string) ([]string, error) {
	err := realFolder(root, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, entry := range entries {
		if entry.IsDir() {
			found = append(found, entry.Name())
		}
	}

	return found, nil
}

// removeOutput removes the regular file name right under dir.
func removeOutput(root *os.Root, dir, name string) error {
	err := realFolder(root, dir)
	if err == nil {
		var info fs.FileInfo
		if info, err = root.Lstat(path.Join(dir, name)); err == nil && info.Mode().IsRegular() {
			err = root.Remove(path.Join(dir, name))
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

// removeLogs removes every file and link in dir.
func removeLogs(root *os.Root, dir string) error {
	err := realFolder(root, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return fmt.Errorf("%s holds a folder, which opencode's logs do not", dir)
		}
		if err := root.Remove(path.Join(dir, entry.Name())); err != nil {
			return err
		}
	}

	return nil
}

// limited keeps what is written to it up to a bound, and fails past it.
type limited struct {
	buf  bytes.Buffer
	over bool
}

func (w *limited) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > maxExport {
		w.over = true
		return 0, io.ErrShortBuffer
	}

	return w.buf.Write(p)
}
