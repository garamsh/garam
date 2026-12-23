package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// RecordKeeper is the workspace provider's part of the move to login folders (hostworkspace.Provider
// is one).
type RecordKeeper interface {
	SetAside(ctx context.Context, account, folder, aside string) error
	Records(ctx context.Context, harness, folder string) ([]hostworkspace.Record, int, error)
	Get(ctx context.Context, name workspace.Name) (workspace.Workspace, error)
	CopyRecords(ctx context.Context, name workspace.Name, harness, folder string, paths []string) (files, unread int, err error)
}

// LoginMovesOptions configure LoginMoves.
type LoginMovesOptions struct {
	// StateDir is the place's state folder, which what is set aside and what was moved are kept in.
	StateDir string
	// Accounts is the store of the login folders' accounts, which has adopted those of Whole.
	Accounts *accounts.Store
	// Whole is the folder of the whole Claude Code folders the further accounts had before.
	Whole string
	// Own is the person's own folder of each engine, which every Bot of the engine was shown before. For
	// an engine with no login folder of an account (opencode) it is the login a Bot still runs on. One
	// that is not there is looked for each time it is asked for, as the person may sign in at any time.
	Own map[string]string
	// Provider keeps the place's workspaces, and Isolated those with no network where there is one.
	Provider, Isolated RecordKeeper
	// Shown reports a workspace of before that still runs on a folder; hostworkspace.Shown where nil.
	Shown func(harness, folder string) error
	// Retry is how long it waits before it asks again whether what was in its way has ended; movesRetry
	// where 0.
	Retry time.Duration
	// Logger is where what was moved, and what was not, is said. Nil, slog.Default.
	Logger *slog.Logger
}

// movesRetry is LoginMovesOptions.Retry's default.
const movesRetry = 5 * time.Second

// LoginMoves brings a place whose Bots shared whole engine folders to login folders (bot ADR 0109).
// It sets each further Claude account's folder aside, and copies each Bot the records the engine kept
// of its runs before the Bot's workspace first runs. Whose a record is, only the messages the place
// holds say. It deletes nothing, and goes on at the next start where it was cut short.
type LoginMoves struct {
	opts   LoginMovesOptions
	ctx    context.Context
	cancel context.CancelFunc
	work   sync.WaitGroup
	// asideTried is closed once each account's folder was tried once.
	asideTried chan struct{}

	mu sync.Mutex
	// held is why an account's folder is not set aside, and left the folder an account left behind.
	held, left map[string]string
	// moves is where the copy of each workspace's records of a harness stands.
	moves map[string]*recordMove
	kept  keptMoves
	// names are the names of the accounts' earlier folders below Whole, by account.
	names map[string]string
	// told is called with an engine of whose folders something else is kept.
	told func(harness string)
}

// recordMove is the copy of one workspace's records of one harness.
type recordMove struct {
	running, done bool
	// why it waits, and until when it is not tried again.
	why   string
	after time.Time
	// without are the accounts whose folders were not set aside yet when it was done.
	without []string
}

// keptMoves is what the place keeps of the moves, for the next start and for the person to be told.
type keptMoves struct {
	// Folders are the folders something stayed in.
	Folders map[string]KeptFolder `json:"folders,omitempty"`
}

// KeptFolder is what stayed in a folder the Bots of the place shared before.
type KeptFolder struct {
	Harness string `json:"harness"`
	// Account is the account whose folder it was, empty for the person's own.
	Account string `json:"account,omitempty"`
	// LeftBehind is set on an account's folder that is there again after it was set aside.
	LeftBehind bool `json:"leftBehind,omitempty"`
	// Unknown counts the records of no one Bot of the place, and Unread what could not be read.
	Unknown int `json:"unknown,omitempty"`
	Unread  int `json:"unread,omitempty"`
	// Notes is set where the engine's own notes are there, which are no one Bot's.
	Notes bool `json:"notes,omitempty"`
	// NotCopied are the Bots whose records there could not be copied to them.
	NotCopied []string `json:"notCopied,omitempty"`
}

// movesFile is the file of keptMoves, beside the accounts' records.
const movesFile = "moves.json"

// AccountsDir is where the state directory keeps what the place knows of the login folders' accounts.
func AccountsDir(stateDir string) string { return filepath.Join(stateDir, "accounts") }

// NewLoginMoves starts the moves, which go on until Close. Its Provider and Isolated outlast it.
func NewLoginMoves(opts LoginMovesOptions) (*LoginMoves, error) {
	if opts.Shown == nil {
		opts.Shown = hostworkspace.Shown
	}
	if opts.Retry == 0 {
		opts.Retry = movesRetry
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	m := &LoginMoves{
		opts: opts, asideTried: make(chan struct{}),
		held: map[string]string{}, left: map[string]string{}, moves: map[string]*recordMove{},
	}
	if err := os.MkdirAll(AccountsDir(opts.StateDir), 0o700); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(AccountsDir(opts.StateDir), movesFile))
	if err == nil {
		err = json.Unmarshal(raw, &m.kept)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("what was moved to the login folders: %w", err)
	}
	if m.kept.Folders == nil {
		m.kept.Folders = map[string]KeptFolder{}
	}
	unmoved, err := opts.Accounts.Unmoved()
	if err != nil {
		return nil, fmt.Errorf("the accounts whose folders are not set aside: %w", err)
	}
	m.names = unmoved
	for id := range unmoved {
		m.held[id] = "its earlier folder is being set aside"
	}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	m.work.Go(func() { m.setAside(slices.Sorted(maps.Keys(unmoved))) })

	return m, nil
}

// Close ends the moves and waits for the one under way.
func (m *LoginMoves) Close() error {
	m.cancel()
	m.work.Wait()

	return nil
}

// setAside sets the earlier folder of each account aside, asking again for as long as one cannot be.
func (m *LoginMoves) setAside(ids []string) {
	for first := true; ; first = false {
		ids = slices.DeleteFunc(ids, m.setAsideOne)
		if first {
			close(m.asideTried)
		}
		if len(ids) == 0 {
			return
		}
		select {
		case <-m.ctx.Done():
			return
		case <-time.After(m.opts.Retry):
		}
	}
}

// setAsideOne reports whether nothing more is to be tried for the account. Its Bots wait until then.
func (m *LoginMoves) setAsideOne(id string) bool {
	folder := m.wholeOf(id)
	err := m.opts.Provider.SetAside(m.ctx, id, folder, m.asideOf(id))
	if err == nil || errors.Is(err, hostworkspace.ErrLeftBehind) {
		err = errors.Join(err, m.opts.Accounts.DropRemoved(id))
	}
	if err == nil {
		err = m.opts.Accounts.Moved(id)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case errors.Is(err, hostworkspace.ErrLeftBehind):
		// The account goes on with the login folder it has, or is signed in to anew.
		m.left[id] = folder
		m.noteLocked(folder, func(f *KeptFolder) { f.Harness, f.Account, f.LeftBehind = hostworkspace.ClaudeHarness, id, true })
	case m.ctx.Err() != nil:
		return true
	case err != nil:
		if why := err.Error(); m.held[id] != why {
			m.held[id] = why
			m.opts.Logger.Warn("an account's earlier folder is not set aside, and its Bots wait", "account", id, "folder", folder, "error", err)
		}
		return false
	}
	delete(m.held, id)

	return true
}

// wholeOf is the account's earlier folder.
func (m *LoginMoves) wholeOf(id string) string { return filepath.Join(m.opts.Whole, m.names[id]) }

func (m *LoginMoves) asideOf(id string) string {
	return filepath.Join(m.opts.StateDir, "set-aside", hostworkspace.ClaudeHarness, id)
}

// phase is the workspace's phase, empty where there is none or it cannot be told.
func (m *LoginMoves) phase(keeper RecordKeeper, name workspace.Name) workspace.Phase {
	ws, err := keeper.Get(m.ctx, name)
	if err != nil {
		return ""
	}

	return ws.Status.Phase
}

// Forget has a workspace that was deleted given its records anew, should one of its name be made.
func (m *LoginMoves) Forget(name workspace.Name) {
	m.mu.Lock()
	defer m.mu.Unlock()
	maps.DeleteFunc(m.moves, func(key string, _ *recordMove) bool { return strings.HasPrefix(key, string(name)+"/") })
}

// own is the person's own folder of the engine, empty where there is none now. One that cannot be looked
// at is there: its records are not taken for none.
func (m *LoginMoves) own(harness string) string {
	folder := m.opts.Own[harness]
	if info, err := os.Stat(folder); errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		return ""
	}

	return folder
}

// OwnLogin reports whether a Bot of the harness runs on the person's own login of an engine that keeps
// it among its conversations, and so in no login folder.
func (m *LoginMoves) OwnLogin(harness string) bool {
	return hostworkspace.Profiles[harness].Account == nil && m.own(harness) != ""
}

// LacksLogin reports whether the harness's engine is one of OwnLogin's, and the PC has no folder of it.
func (m *LoginMoves) LacksLogin(harness string) bool {
	p := hostworkspace.Profiles[harness]

	return p.Login != "" && p.Account == nil && m.own(harness) == ""
}

// Ready answers why the workspace name of the Bot does not run yet, and nothing where it may: the
// folder of its account is not set aside, or its engine's records of before are being copied. It
// starts the copy.
func (m *LoginMoves) Ready(name workspace.Name, botName, harness, account string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if why := m.heldLocked(harness, account); why != "" {
		return why
	}
	if hostworkspace.Profiles[harness].Records == "" {
		return ""
	}
	key := string(name) + "/" + harness
	move := m.moves[key]
	if move == nil {
		move = &recordMove{}
		m.moves[key] = move
	}
	keeper := m.opts.Provider
	if strings.HasPrefix(string(name), isolatedNamePrefix) {
		keeper = m.opts.Isolated
	}
	if move.done && slices.ContainsFunc(move.without, func(id string) bool { return m.held[id] == "" }) {
		// What was held back is copied between two runs of the workspace.
		switch m.phase(keeper, name) {
		case workspace.PhaseRunning, workspace.PhasePending:
		case workspace.PhaseStopping:
			return "the workspace ends before the records of its earlier runs are copied to it"
		default:
			move.done = false
		}
	}
	switch {
	case move.done:
		return ""
	case !move.running && m.ctx.Err() == nil && !time.Now().Before(move.after):
		move.running, move.why = true, "the records of its earlier runs are being copied to it"
		m.work.Go(func() {
			without, err := m.copyRecords(keeper, name, botName, harness)
			m.mu.Lock()
			defer m.mu.Unlock()
			move.running, move.done, move.without = false, true, without
			if waits(err) || m.ctx.Err() != nil {
				move.done, move.after, move.why = false, time.Now().Add(m.opts.Retry), fmt.Sprintf("the records of its earlier runs wait: %v", err)
			}
		})
	}

	return move.why
}

// Held answers why the account has no login folder yet, though it may hold a login: its earlier folder
// is not set aside. It answers nothing for any other account.
func (m *LoginMoves) Held(harness, account string) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.heldLocked(harness, account)
}

func (m *LoginMoves) heldLocked(harness, account string) string {
	if why, ok := m.held[account]; ok && harness == hostworkspace.ClaudeHarness {
		return "the account " + account + " waits: " + why
	}

	return ""
}

// recordFolder is a folder that holds records of before.
type recordFolder struct {
	path, account string
	// still is set where a workspace of before may run on it.
	still bool
}

// foldersOf are the folders the engine's records of before are in, once each account's was tried.
func (m *LoginMoves) foldersOf(harness string) ([]recordFolder, error) {
	var folders []recordFolder
	if own := m.own(harness); own != "" {
		folders = append(folders, recordFolder{path: own, still: true})
	}
	if harness != hostworkspace.ClaudeHarness {
		return folders, nil
	}
	select {
	case <-m.asideTried:
	case <-m.ctx.Done():
		return nil, m.ctx.Err()
	}
	aside, err := os.ReadDir(filepath.Dir(m.asideOf("x")))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range aside {
		folders = append(folders, recordFolder{path: m.asideOf(e.Name()), account: e.Name()})
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range slices.Sorted(maps.Keys(m.left)) {
		folders = append(folders, recordFolder{path: m.left[id], account: id, still: true})
	}

	return folders, nil
}

// waits reports whether err ends by itself, so that the copy is tried again: a workspace still writes in
// the folder, or the Bot's own has not ended.
func waits(err error) bool {
	return errors.Is(err, hostworkspace.ErrShown) || errors.Is(err, hostworkspace.ErrRuns)
}

// copyRecords copies the Bot's records of every folder to its workspace. ErrShown is a folder a
// workspace of before still writes in, and ErrRuns a workspace that has not ended. Whatever else keeps
// a record back is noted, keeps the Bot from nothing, and is tried again at the next start.
func (m *LoginMoves) copyRecords(keeper RecordKeeper, name workspace.Name, botName, harness string) ([]string, error) {
	folders, err := m.foldersOf(harness)
	if err != nil {
		m.opts.Logger.Warn("the records of a Bot's earlier runs are not looked for", "bot", botName, "error", err)
		return nil, err
	}
	without, err := m.heldFrom(keeper, name, botName, harness)
	if err != nil {
		return nil, err
	}
	for _, folder := range folders {
		err := m.copyFrom(keeper, name, botName, harness, folder)
		if waits(err) || m.ctx.Err() != nil {
			return nil, err
		}
		m.mu.Lock()
		m.noteLocked(folder.path, func(f *KeptFolder) {
			f.Harness, f.Account = harness, folder.account
			f.NotCopied = slices.DeleteFunc(slices.Clone(f.NotCopied), func(b string) bool { return b == botName })
			if err != nil {
				f.NotCopied = append(f.NotCopied, botName)
			}
		})
		m.mu.Unlock()
		if err != nil {
			m.opts.Logger.Warn("a Bot starts without the records of its earlier runs, which stay where they are", "bot", botName, "folder", folder.path, "error", err)
		}
		if folder.account == "" {
			continue
		}
		// It was said of the folder the account had before.
		m.mu.Lock()
		if whole := m.wholeOf(folder.account); err == nil && slices.Contains(m.kept.Folders[whole].NotCopied, botName) {
			m.noteLocked(whole, func(f *KeptFolder) {
				f.NotCopied = slices.DeleteFunc(slices.Clone(f.NotCopied), func(b string) bool { return b == botName })
			})
		}
		m.mu.Unlock()
	}

	return without, nil
}

// heldFrom are the accounts whose folders are not set aside, so that what the Bot left there is not
// copied yet, which is noted. ErrShown is one the Bot's own workspace of before ran on.
func (m *LoginMoves) heldFrom(keeper RecordKeeper, name workspace.Name, botName, harness string) ([]string, error) {
	if harness != hostworkspace.ClaudeHarness {
		return nil, nil
	}
	ws, err := keeper.Get(m.ctx, name)
	if err != nil && !errors.Is(err, workspace.ErrNotFound) {
		return nil, fmt.Errorf("%w: the account the workspace ran on cannot be told: %v", hostworkspace.ErrShown, err)
	}
	ran := ws.Spec.Labels[hostworkspace.LabelAccount]
	m.mu.Lock()
	defer m.mu.Unlock()
	held := slices.Sorted(maps.Keys(m.held))
	for _, id := range held {
		if ran == id || ran == m.names[id] {
			return nil, fmt.Errorf("%w: its earlier account %s: %s", hostworkspace.ErrShown, id, m.held[id])
		}
	}
	for _, id := range held {
		m.noteLocked(m.wholeOf(id), func(f *KeptFolder) {
			f.Harness, f.Account = harness, id
			if !slices.Contains(f.NotCopied, botName) {
				f.NotCopied = append(slices.Clone(f.NotCopied), botName)
			}
		})
	}

	return held, nil
}

func (m *LoginMoves) copyFrom(keeper RecordKeeper, name workspace.Name, botName, harness string, folder recordFolder) error {
	paths, err := m.recordsOf(harness, folder, botName)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return nil
	}
	files, unread, err := keeper.CopyRecords(m.ctx, name, harness, folder.path, paths)
	if err != nil {
		return err
	}
	if unread > 0 {
		return fmt.Errorf("%d of its files and folders cannot be read", unread)
	}
	m.opts.Logger.Info("the records of a Bot's earlier runs are with it", "bot", botName, "folder", folder.path, "copied", files)

	return nil
}

// recordsOf reads the folder's records and answers those of the runs of the Bot alone. A record of no
// Bot's run, or of the runs of more than one, is no Bot's: it stays and is counted. Nothing is kept for
// the next question: a Bot may be deleted, and another given its name.
func (m *LoginMoves) recordsOf(harness string, folder recordFolder, botName string) ([]string, error) {
	if folder.still {
		if err := m.opts.Shown(harness, folder.path); err != nil {
			return nil, err
		}
	}
	records, unread, err := m.opts.Provider.Records(m.ctx, harness, folder.path)
	if err != nil {
		return nil, err
	}
	owners, err := m.owners(harness)
	if err != nil {
		return nil, err
	}
	var paths []string
	unknown, notes := 0, false
	for _, r := range records {
		notes = notes || r.Notes
		of := owners[r.Workdir]
		switch {
		case len(of) != 1:
			unknown++
		case of[botName]:
			paths = append(paths, r.Path)
		}
	}
	slices.Sort(paths)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.noteLocked(folder.path, func(f *KeptFolder) {
		f.Harness, f.Account, f.Unknown, f.Unread, f.Notes = harness, folder.account, unknown, unread, notes
	})

	return paths, nil
}

// owners are the Bots each working folder is of, as the engine's records name it: a task's is
// /workspace/tasks/<its run's identifier> (package agenthome).
func (m *LoginMoves) owners(harness string) (map[string]map[string]bool, error) {
	bots, err := os.ReadDir(MessagesDir(m.opts.StateDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	owners := map[string]map[string]bool{}
	for _, dir := range bots {
		runs, err := bot.NewMessageRecords(filepath.Join(MessagesDir(m.opts.StateDir), dir.Name())).Runs()
		if err != nil {
			return nil, fmt.Errorf("the runs of %s: %w", dir.Name(), err)
		}
		for _, run := range runs {
			workdir := hostworkspace.RecordWorkdir(harness, path.Join(workspace.DataPath, "tasks", run))
			if owners[workdir] == nil {
				owners[workdir] = map[string]bool{}
			}
			owners[workdir][dir.Name()] = true
		}
	}

	return owners, nil
}

// noteLocked changes what is kept of a folder, and says it once where something stayed there. m.mu is
// held.
func (m *LoginMoves) noteLocked(folder string, change func(*KeptFolder)) {
	before := m.kept.Folders[folder]
	now := before
	change(&now)
	same := now.LeftBehind == before.LeftBehind && now.Unknown == before.Unknown && now.Unread == before.Unread &&
		now.Notes == before.Notes && slices.Equal(now.NotCopied, before.NotCopied)
	if same {
		return
	}
	m.kept.Folders[folder] = now
	if err := m.saveLocked(); err != nil {
		m.opts.Logger.Error("what stayed in an engine's earlier folder is not kept", "folder", folder, "error", err)
	}
	if told := m.told; told != nil {
		// told takes the place's lock, which is not taken with m.mu held.
		m.work.Go(func() { told(now.Harness) })
	}
	if now.LeftBehind != before.LeftBehind || now.Unknown != before.Unknown || now.Unread != before.Unread || now.Notes != before.Notes {
		m.opts.Logger.Warn("an engine's earlier folder holds what was given to no Bot, and stays as it is", "folder", folder, "harness", now.Harness,
			"account", now.Account, "leftBehind", now.LeftBehind, "unknownRecords", now.Unknown, "unread", now.Unread, "engineNotes", now.Notes)
	}
}

// tell has told called for each later change of what is kept.
func (m *LoginMoves) tell(told func(harness string)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.told = told
}

// Kept are the folders of the harness that something stayed in, by their paths.
func (m *LoginMoves) Kept(harness string) map[string]KeptFolder {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := map[string]KeptFolder{}
	for folder, k := range m.kept.Folders {
		if k.Harness == harness && (k.LeftBehind || k.Unknown > 0 || k.Unread > 0 || k.Notes || len(k.NotCopied) > 0) {
			k.NotCopied = slices.Clone(k.NotCopied)
			kept[folder] = k
		}
	}

	return kept
}

// saveLocked writes what is kept. m.mu is held.
func (m *LoginMoves) saveLocked() error {
	raw, err := json.Marshal(m.kept)
	if err != nil {
		return err
	}

	return writeAtomic(AccountsDir(m.opts.StateDir), movesFile, raw)
}
