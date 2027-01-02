package hostworkspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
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
	// queueFile and temporaryFolder are beside the workspace's folders, where no
	// sandbox reaches unless it is bound.
	queueFile       = "forget.json"
	temporaryFolder = "forget-tmp"
	// maxPrinted bounds what is kept of what one command printed.
	maxPrinted = 1 << 20
	// maxCompound is below the selects SQLite joins in one statement.
	maxCompound = 400
	// forgetTimeout bounds one command of opencode's or SQLite's, and
	// forgetLimit the removal of one workspace.
	forgetTimeout = 2 * time.Minute
	forgetLimit   = 10 * time.Minute
	// A failed removal is tried again after retryFirst, then twice as long each
	// time, to retryLongest.
	retryFirst   = 5 * time.Minute
	retryLongest = 24 * time.Hour
	// exitNoProgram is what a sandbox exits with where the program is not there.
	exitNoProgram = 127
)

// ErrNoSQLite is a removal that needs the sqlite3 program where there is none.
// It stays queued, and is done once the program is there.
var ErrNoSQLite = errors.New("this computer has no sqlite3, which clearing opencode's database needs")

var (
	// A row is a text the Bot can write, so no path is taken from it: only names
	// of the two shapes opencode gives its output files.
	outputName    = regexp.MustCompile(`tool_[A-Za-z0-9]+|sh_[A-Za-z0-9]+\.out`)
	sessionName   = regexp.MustCompile(`ses_[A-Za-z0-9]+`)
	outputFile    = regexp.MustCompile(`^(?:tool_[A-Za-z0-9]+|sh_[A-Za-z0-9]+\.out)$`)
	sessionID     = regexp.MustCompile(`^ses_[A-Za-z0-9]+$`)
	otherDatabase = regexp.MustCompile(`^opencode-.+\.db$`)
	columnPair    = regexp.MustCompile(`^([A-Za-z0-9_]+) ([A-Za-z0-9_]+)$`)
	forkTitle     = regexp.MustCompile(`\(fork #\d+\)`)
	majorVersion  = regexp.MustCompile(`(\d+)\.\d+\.\d+`)
)

// SessionQueue is what is kept on the host of a workspace's opencode
// sessions: what is still to remove, and which tasks' sessions were queued.
type SessionQueue struct {
	// Bot is whose workspace it is, so that a removal waits for its task.
	Bot string `json:"bot"`
	// Sessions are those the home recorded for what was forgotten.
	Sessions []string `json:"sessions,omitempty"`
	// Workdirs are the folders those ran in, whose snapshots go too.
	Workdirs []string `json:"workdirs,omitempty"`
	// Recorded are the tasks whose sessions were ever queued. Their records are
	// removed with them, so a forgetting asked for again learns it here.
	Recorded []string `json:"recorded,omitempty"`
	// Seen are the sessions found in a database before anything removed them,
	// which tells one removed by an attempt cut short from one never found.
	Seen []string `json:"seen,omitempty"`
	// Settled is set where all that can be done was done and Sessions are in no
	// database, so nothing is tried until more is queued.
	Settled bool `json:"settled,omitempty"`
	// Lost is set where some of what was asked for may be left and nothing more
	// can be done: what was queued could not be read, or a fork may hold a copy.
	Lost bool `json:"lost,omitempty"`
	// Failures counts the attempts that failed, and NotBefore is when the next
	// one is due.
	Failures  int       `json:"failures,omitempty"`
	NotBefore time.Time `json:"notBefore,omitzero"`
}

// ErrBeyond marks a removal that no further attempt completes.
var ErrBeyond = errors.New("no further attempt removes it")

var (
	errNoDatabase = errors.New("opencode's database is not where it is looked for")
	errUnfound    = fmt.Errorf("a session of what was deleted is in no database of opencode's: %w", ErrBeyond)
	errLost       = fmt.Errorf("some of what was to be removed may be left: %w", ErrBeyond)
	// These two stay however often a removal is tried.
	errForked    = fmt.Errorf("a forked session may hold a copy: %w", errLost)
	errStillHeld = fmt.Errorf("opencode's database still holds a session its delete did not reach: %w", errLost)
)

// QueueSessions records, before the tasks' records are removed, which of
// opencode's sessions are to be removed for them, and answers the tasks of
// runs whose session was ever recorded. conversations are the names the
// conversations were given.
func (p *Provider) QueueSessions(ctx context.Context, name v1alpha1.Name, bot string, runs, conversations []string) ([]string, error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return nil, err
	}
	data := p.layout(name, false).data
	var recorded, sessions, workdirs []string
	// A record is a file the Bot can write, and what it names is given to a
	// command, so only a name of opencode's shape is taken.
	named := func(ids ...string) []string {
		return slices.DeleteFunc(ids, func(id string) bool { return !sessionID.MatchString(id) })
	}
	for _, run := range runs {
		if !runID.MatchString(run) {
			return nil, fmt.Errorf("%q is no task's identifier", run)
		}
		if ids := named(agenthome.RunSessions(data, run)...); len(ids) > 0 {
			recorded, sessions = append(recorded, run), append(sessions, ids...)
		}
		workdirs = append(workdirs, path.Join(v1alpha1.DataPath, "tasks", run))
	}
	for _, conversation := range conversations {
		kept := agenthome.NewConversation(data, conversation)
		sessions = append(sessions, named(kept.Session())...)
		workdirs = append(workdirs, path.Join(v1alpha1.DataPath, conversationsFolder, kept.Folder()))
	}
	defer p.lockForgetting(name)()
	queue, err := p.readQueue(name)
	if err != nil {
		return nil, err
	}
	all := union(queue.Recorded, recorded)
	if len(sessions) == 0 {
		return all, nil
	}
	queue.Bot = bot
	queue.Sessions = union(queue.Sessions, sessions)
	queue.Workdirs = union(queue.Workdirs, workdirs)
	queue.Recorded = all
	queue.Settled, queue.Failures, queue.NotBefore = false, 0, time.Time{}

	return all, p.writeQueue(name, queue)
}

// QueuedSessions are the workspaces whose removal is due to be tried again, each
// with its Bot.
func (p *Provider) QueuedSessions() (map[v1alpha1.Name]string, error) {
	found, err := filepath.Glob(p.cfg.dir("*") + string(filepath.Separator) + queueFile)
	if err != nil {
		return nil, err
	}
	queued := map[v1alpha1.Name]string{}
	var failed []error
	for _, at := range found {
		name := v1alpha1.Name(filepath.Base(filepath.Dir(at)))
		unlock := p.lockForgetting(name)
		queue, err := p.readQueue(name)
		unlock()
		switch {
		case err != nil:
			// One that cannot be read holds up no other.
			failed = append(failed, err)
		case len(queue.Sessions) > 0 && !queue.Settled && !time.Now().Before(queue.NotBefore):
			queued[name] = queue.Bot
		}
	}

	return queued, errors.Join(failed...)
}

// PrepareForget reports whether there is something queued of the workspace that
// a removal can try, and an error where something is queued and it cannot. It
// touches nothing of opencode's, so it comes before the workspace is stopped:
// what cannot be done stops no workspace.
func (p *Provider) PrepareForget(ctx context.Context, name v1alpha1.Name) (bool, error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return false, err
	}
	defer p.lockForgetting(name)()
	queue, err := p.readQueue(name)
	switch {
	case err != nil:
		return false, err
	case len(queue.Sessions) == 0 && queue.Lost:
		return false, errLost
	case len(queue.Sessions) == 0:
		return false, nil
	case queue.Settled:
		return false, errUnfound
	}
	ctx, cancel := context.WithTimeout(ctx, forgetTimeout)
	defer cancel()
	err = p.eachStore(ctx, name, func(engine openCode) error {
		_, err := engine.ready(ctx)
		return err
	})
	if err != nil {
		return false, p.putOff(ctx, name, &queue, err)
	}

	return true, nil
}

// ForgetQueued removes the sessions queued for the workspace, with every word
// opencode keeps of them. It answers nil only where all of it is gone; what
// failed stays queued, to be done again. No run of the Bot may be in hand, and
// nothing a run started may go on.
func (p *Provider) ForgetQueued(ctx context.Context, name v1alpha1.Name) error {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return err
	}
	defer p.lockForgetting(name)()
	queue, err := p.readQueue(name)
	if err != nil {
		return err
	}
	var beyond error
	if len(queue.Sessions) > 0 {
		limited, cancel := context.WithTimeout(ctx, forgetLimit)
		defer cancel()
		save := func() error { return p.writeQueue(name, queue) }
		err := p.eachStore(limited, name, func(engine openCode) error { return engine.forget(limited, &queue, save) })
		// What no attempt can reach ends the attempts.
		beyond = err
		if err != nil && !errors.Is(err, errLost) {
			return p.putOff(ctx, name, &queue, err)
		}
		queue.Lost = queue.Lost || beyond != nil
		// Where a session was in no database it is not known to be gone.
		if unfound := slices.DeleteFunc(slices.Clone(queue.Sessions), func(id string) bool {
			return slices.Contains(queue.Seen, id)
		}); len(unfound) > 0 {
			queue.Sessions, queue.Settled = unfound, true
			return errors.Join(errUnfound, p.writeQueue(name, queue))
		}
		queue = SessionQueue{Bot: queue.Bot, Recorded: queue.Recorded, Lost: queue.Lost}
		if err := p.writeQueue(name, queue); err != nil {
			return err
		}
	}
	if queue.Lost {
		return errors.Join(errLost, beyond)
	}

	return nil
}

// eachStore runs do on opencode over each folder of the workspace that holds a
// database, and fails where none does.
func (p *Provider) eachStore(ctx context.Context, name v1alpha1.Name, do func(openCode) error) error {
	l := p.layout(name, false)
	stores, err := openCodeStores(l)
	if err != nil {
		return err
	}
	if len(stores) == 0 {
		return errNoDatabase
	}
	// SQLite rewrites the database through a temporary copy, which goes to the
	// disk the workspace is on and not to memory.
	temporary := filepath.Join(p.cfg.dir(name), temporaryFolder)
	if err := os.MkdirAll(temporary, 0o700); err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(temporary) }()
	var beyond error
	for _, store := range stores {
		engine, err := p.openCode(ctx, l, store, temporary)
		if err != nil {
			return err
		}
		switch err := do(engine); {
		case errors.Is(err, errLost):
			beyond = err
		case err != nil:
			return err
		}
	}

	return beyond
}

// putOff puts the next attempt further off with each one that failed, and
// returns cause. An attempt its caller gave up on is not counted.
func (p *Provider) putOff(ctx context.Context, name v1alpha1.Name, queue *SessionQueue, cause error) error {
	if ctx.Err() != nil {
		return cause
	}
	queue.Failures++
	wait := retryLongest
	if queue.Failures < 10 {
		wait = min(retryFirst<<(queue.Failures-1), retryLongest)
	}
	queue.NotBefore = time.Now().Add(wait)

	return errors.Join(cause, p.writeQueue(name, *queue))
}

// lockForgetting holds what is queued of the workspace, one workspace's removal
// holding up no other's, and answers its release.
func (p *Provider) lockForgetting(name v1alpha1.Name) func() {
	held, _ := p.forgetting.LoadOrStore(name, &sync.Mutex{})
	lock := held.(*sync.Mutex) //nolint:forcetypeassert // only this stores in it
	lock.Lock()

	return lock.Unlock
}

// readQueue answers what is queued. A file that cannot be understood is put
// aside, and the queue that takes its place says that some of it may be left.
func (p *Provider) readQueue(name v1alpha1.Name) (SessionQueue, error) {
	at := filepath.Join(p.cfg.dir(name), queueFile)
	raw, err := os.ReadFile(at)
	if errors.Is(err, fs.ErrNotExist) {
		return SessionQueue{}, nil
	}
	if err != nil {
		return SessionQueue{}, err
	}
	var queue SessionQueue
	if err := json.Unmarshal(raw, &queue); err != nil {
		slog.Warn("what was to be removed of opencode's could not be read and is put aside", "workspace", name, "error", err)
		if err := os.Rename(at, at+".broken"); err != nil {
			return SessionQueue{}, err
		}
		queue = SessionQueue{Lost: true}

		return queue, p.writeQueue(name, queue)
	}

	return queue, nil
}

// writeQueue replaces the queue's file with one that is on the disk whole.
func (p *Provider) writeQueue(name v1alpha1.Name, queue SessionQueue) error {
	raw, err := json.Marshal(queue)
	if err != nil {
		return err
	}
	dir := p.cfg.dir(name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	at := filepath.Join(dir, queueFile)
	next, err := os.OpenFile(at+".next", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = next.Write(raw)
	if err := errors.Join(err, next.Sync(), next.Close()); err != nil {
		return err
	}
	if err := os.Rename(at+".next", at); err != nil {
		return err
	}
	folder, err := os.Open(dir)
	if err != nil {
		return err
	}

	return errors.Join(folder.Sync(), folder.Close())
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
	all := []openCodeStore{{root: l.engine, under: ".", login: true}}
	// A sharer shows its engine folder over the one in its home's HOME.
	if l.shares == "" {
		all = append(all, openCodeStore{root: l.data, under: ".home/.local/share/opencode"})
	}
	var found []openCodeStore
	for _, store := range all {
		err := inRoot(store.root, func(root *os.Root) error {
			if err := realFolder(root, store.under); err != nil {
				return err
			}
			// A database of another name would be passed over in silence.
			entries, err := fs.ReadDir(root.FS(), store.under)
			if err != nil {
				return err
			}
			for _, entry := range entries {
				if otherDatabase.MatchString(entry.Name()) {
					return fmt.Errorf("opencode keeps a database named %s, which is not read", entry.Name())
				}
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
	// run runs argv in the sandbox, writing what it prints to out, and answers
	// its exit code and what it reported.
	run func(ctx context.Context, argv []string, out io.Writer) (int, []byte, error)
	// program is the command opencode starts by.
	program []string
	// database is the database's path as the sandbox shows it.
	database string
}

// forget removes the queue's sessions from the store. save keeps the queue as
// it grows, so that a removal cut short goes on where it stopped.
func (o openCode) forget(ctx context.Context, queue *SessionQueue, save func() error) error {
	major, err := o.ready(ctx)
	if err != nil {
		return err
	}
	columns, err := o.columns(ctx, major)
	if err != nil {
		return err
	}
	present, err := o.sessions(ctx, major, columns, queue.Sessions)
	if err != nil {
		return err
	}
	queue.Seen = union(queue.Seen, present)
	if err := save(); err != nil {
		return err
	}
	// Since 2.0 a command would otherwise start a background server.
	var alone []string
	if major >= 2 {
		alone = []string{"--standalone"}
	}
	for _, session := range present {
		argv := slices.Concat(o.program, []string{"session", "delete"}, alone, []string{session})
		if _, err := o.must(ctx, argv); err != nil && !errors.Is(err, errNoSession) {
			return fmt.Errorf("remove a session: %w", err)
		}
	}
	if err := o.clear(ctx, major); err != nil {
		return fmt.Errorf("clear the database of what was removed: %w", err)
	}
	// The first command of a newer version rewrites the tables of an older one.
	if columns, err = o.columns(ctx, major); err != nil {
		return err
	}
	// What a version keeps in tables its delete does not reach, as those of an
	// earlier version, is still there.
	left, err := o.sessions(ctx, major, columns, queue.Sessions)
	if err != nil {
		return err
	}
	if err := o.removeFiles(ctx, major, columns, queue); err != nil {
		return err
	}
	if len(left) > 0 {
		return errStillHeld
	}

	return o.forks(ctx, major, columns)
}

// forks reports errForked where a session is a fork that nothing links to the
// one it copied, which only its title says, as opencode 1 writes it.
func (o openCode) forks(ctx context.Context, major int, columns []column) error {
	titles := slices.DeleteFunc(slices.Clone(columns), func(c column) bool {
		return c.name != "title" || !strings.HasPrefix(c.table, "session")
	})
	if len(titles) == 0 {
		return nil
	}
	found, err := o.read(ctx, major, titles, forkTitle)
	if err != nil {
		return err
	}
	if len(found) > 0 {
		return errForked
	}

	return nil
}

// ready answers opencode's major version, or why nothing can be removed here.
func (o openCode) ready(ctx context.Context) (int, error) {
	out, err := o.must(ctx, append(slices.Clone(o.program), "--version"))
	if err != nil {
		return 0, fmt.Errorf("ask opencode its version: %w", err)
	}
	found := majorVersion.FindSubmatch(out)
	if found == nil {
		return 0, fmt.Errorf("opencode names no version: %q", out)
	}
	major, err := strconv.Atoi(string(found[1]))
	if err != nil || major < 2 {
		return major, err
	}
	code, _, err := o.run(ctx, look("sqlite3"), io.Discard)
	switch {
	case err != nil:
		return 0, fmt.Errorf("look for sqlite3: %w", err)
	case code == exitNoProgram:
		return 0, ErrNoSQLite
	case code != 0:
		return 0, fmt.Errorf("sqlite3 exited %d", code)
	}

	return major, nil
}

// look asks program for its version, and exits exitNoProgram where it is not
// there: the sandbox alone does not tell that from a failure.
func look(program string) []string {
	const script = `command -v "$1" >/dev/null || exit 127; exec "$1" -version`

	return []string{"/bin/sh", "-c", script, "sh", program}
}

var errNoSession = errors.New("opencode has no such session")

// must runs argv, which is to exit with zero, and answers what it printed.
func (o openCode) must(ctx context.Context, argv []string) ([]byte, error) {
	var out limited
	err := o.mustTo(ctx, argv, &out)
	if out.over {
		return nil, errors.New("a command printed more than is read")
	}

	return out.buf.Bytes(), err
}

// mustTo is must with what argv printed written to out.
func (o openCode) mustTo(ctx context.Context, argv []string, out io.Writer) error {
	code, reported, err := o.run(ctx, argv, out)
	switch {
	case err != nil:
		return err
	case code != 0 && bytes.Contains(reported, []byte("Session not found")):
		return errNoSession
	case code != 0:
		return fmt.Errorf("%s exited %d", argv[0], code)
	}

	return nil
}

// query runs one statement on the database and writes its rows to out.
func (o openCode) query(ctx context.Context, major int, statement string, out io.Writer) error {
	if major >= 2 {
		// -init keeps any .sqliterc unread.
		return o.mustTo(ctx, []string{"sqlite3", "-batch", "-bail", "-init", "/dev/null", o.database, statement}, out)
	}

	// opencode prints the column's name before the rows.
	return o.mustTo(ctx, slices.Concat(o.program, []string{"db", statement, "--format", "tsv"}), &headless{out: out})
}

// column is one column of a table of the database.
type column struct{ table, name string }

// columns are every column of every table, so that what a version of opencode
// adds is read too.
func (o openCode) columns(ctx context.Context, major int) ([]column, error) {
	var out limited
	err := o.query(ctx, major,
		"SELECT m.name || ' ' || p.name AS pair FROM sqlite_master m, pragma_table_info(m.name) p WHERE m.type = 'table'", &out)
	if err != nil {
		return nil, fmt.Errorf("list the database's tables: %w", err)
	}
	var columns []column
	for _, line := range strings.Split(strings.TrimSpace(out.buf.String()), "\n") {
		found := columnPair.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if found == nil {
			return nil, fmt.Errorf("the database names a column %q", line)
		}
		columns = append(columns, column{table: found[1], name: found[2]})
	}

	return columns, nil
}

// read scans the values of the columns for what pattern matches.
func (o openCode) read(ctx context.Context, major int, columns []column, pattern *regexp.Regexp) (map[string]bool, error) {
	if len(columns) == 0 {
		return nil, errors.New("the database holds nothing that names a session")
	}
	found := &scanner{pattern: pattern, found: map[string]bool{}}
	for part := range slices.Chunk(columns, maxCompound) {
		selects := make([]string, len(part))
		for i, c := range part {
			selects[i] = fmt.Sprintf(`SELECT CAST("%s" AS TEXT) AS value FROM "%s"`, c.name, c.table)
		}
		if err := o.query(ctx, major, strings.Join(selects, " UNION ALL "), found); err != nil {
			return nil, fmt.Errorf("read the database: %w", err)
		}
		_, _ = found.Write([]byte("\n"))
	}

	return found.found, nil
}

// sessionColumns are those that say which session a row is of or comes from, as
// a fork of opencode 2 says.
var sessionColumns = []string{"id", "session_id", "aggregate_id", "fork_session_id"}

// sessions are those of want that the database holds: named by a column that
// says which session a row is of.
func (o openCode) sessions(ctx context.Context, major int, columns []column, want []string) ([]string, error) {
	of := slices.DeleteFunc(slices.Clone(columns), func(c column) bool {
		return !slices.Contains(sessionColumns, c.name)
	})
	found, err := o.read(ctx, major, of, sessionName)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(slices.Clone(want), func(id string) bool { return !found[id] }), nil
}

// clear rewrites the database without its free space, where the words of a
// removed session stay, and empties its write-ahead log.
func (o openCode) clear(ctx context.Context, major int) error {
	const vacuum, checkpoint = "VACUUM", "PRAGMA wal_checkpoint(TRUNCATE)"
	var out []byte
	var err error
	if major >= 2 {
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

// outputs are the output files of the store by name: what has such a name right
// under tool-output and under each folder of shell, each with its folders.
func (o openCode) outputs() (map[string][]string, error) {
	found := map[string][]string{}
	err := inRoot(o.store.root, func(root *os.Root) error {
		dirs := []string{path.Join(o.store.under, "tool-output")}
		shells, err := folders(root, path.Join(o.store.under, "shell"))
		if err != nil {
			return err
		}
		for _, project := range shells {
			dirs = append(dirs, path.Join(o.store.under, "shell", project))
		}
		for _, dir := range dirs {
			err := realFolder(root, dir)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			entries, err := fs.ReadDir(root.FS(), dir)
			if err != nil {
				return err
			}
			for _, entry := range entries {
				if outputFile.MatchString(entry.Name()) {
					found[entry.Name()] = append(found[entry.Name()], dir)
				}
			}
		}

		return nil
	})

	return found, err
}

// removeFiles removes what opencode keeps of the sessions outside its
// database: their output files, the snapshots of their folders, and its logs,
// which are one for all sessions. No worktree is under any of these.
//
// An output file goes where no row that remains names it: that is so of the
// removed sessions' files and of those a session cut short left unnamed. Where
// the rows cannot be read, no output file goes.
func (o openCode) removeFiles(ctx context.Context, major int, columns []column, queue *SessionQueue) error {
	files, err := o.outputs()
	if err != nil {
		return err
	}
	var gone []string
	var unread error
	if len(files) > 0 {
		named, err := o.read(ctx, major, columns, outputName)
		if err != nil {
			unread = fmt.Errorf("output files are left: %w", err)
		} else {
			for name := range files {
				if !named[name] {
					gone = append(gone, name)
				}
			}
		}
	}

	err = inRoot(o.store.root, func(root *os.Root) error {
		at := func(parts ...string) string { return path.Join(append([]string{o.store.under}, parts...)...) }
		for _, name := range gone {
			for _, dir := range files[name] {
				if err := removeOutput(root, dir, name); err != nil {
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

	return errors.Join(unread, err)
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
	if w.buf.Len()+len(p) > maxPrinted {
		w.over = true
		return 0, io.ErrShortBuffer
	}

	return w.buf.Write(p)
}

// scanner keeps what pattern matches in what is written to it, however long
// that is. A match cut by the end of a write is whole in the next, which begins
// with the end of the one before.
type scanner struct {
	pattern *regexp.Regexp
	tail    []byte
	found   map[string]bool
}

// longestName is longer than any name scanned for.
const longestName = 256

func (s *scanner) Write(p []byte) (int, error) {
	all := append(s.tail, p...)
	for _, match := range s.pattern.FindAll(all, -1) {
		s.found[string(match)] = true
	}
	s.tail = bytes.Clone(all[max(0, len(all)-longestName):])

	return len(p), nil
}

// headless drops the first line written to it.
type headless struct {
	out  io.Writer
	past bool
}

func (h *headless) Write(p []byte) (int, error) {
	rest := p
	if !h.past {
		end := bytes.IndexByte(p, '\n')
		if end < 0 {
			return len(p), nil
		}
		h.past, rest = true, p[end+1:]
	}
	if _, err := h.out.Write(rest); err != nil {
		return 0, err
	}

	return len(p), nil
}
