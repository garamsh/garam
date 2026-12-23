// Package accounts keeps a place's AI accounts for each engine: the logins the owner registered, in
// the daemon's own folder, their order, and which of them rest or have expired (bot ADR 0070). A
// Claude account is a Claude Code configuration folder the person signs in to, and this package
// reads no file in it (bot ADR 0077). No answer of this package carries a secret.
package accounts

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// DefaultID names the engine's own login store as an account: the login the owner signed in or
// imported first, which every engine of the place has.
const DefaultID = "default"

// Kind is how an account pays for the model.
type Kind string

// The kinds of account.
const (
	// KindSubscription is a signed-in subscription.
	KindSubscription Kind = "subscription"
	// KindAPIKey is a paid API key, which a Bot uses only where its owner allowed it.
	KindAPIKey Kind = "apiKey"
)

// State is whether an account can be used now.
type State string

// The states of an account.
const (
	// StateReady is usable.
	StateReady State = "ready"
	// StateResting reached its usage limit and is usable again at RestUntil.
	StateResting State = "resting"
	// StateExpired was refused by its provider and needs a new sign-in.
	StateExpired State = "expired"
)

// Errors of the store.
var (
	// ErrNotFound is an account the harness does not have.
	ErrNotFound = errors.New("accounts: no such account")
	// ErrDefault is a change the default account does not take.
	ErrDefault = errors.New("accounts: the default account is the engine's own login and cannot be removed here")
	// ErrDuplicate is a login of an account the place already holds.
	ErrDuplicate = errors.New("accounts: the place already holds this account")
	// ErrInvalid is a value the store refuses.
	ErrInvalid = errors.New("accounts: invalid value")
)

// maxLabel is the longest label of an account.
const maxLabel = 64

// Account is one account as the API shows it. It carries no credential.
type Account struct {
	ID        string     `json:"id"`
	Label     string     `json:"label"`
	Kind      Kind       `json:"kind"`
	State     State      `json:"state"`
	RestUntil *time.Time `json:"restUntil,omitempty"`
	// Usage is what the account's engine last said of its usage limits that still holds.
	Usage []Usage `json:"usage,omitempty"`
}

type meta struct {
	Label     string     `json:"label"`
	State     State      `json:"state"`
	RestUntil *time.Time `json:"restUntil,omitempty"`
	// Made is set on a Claude folder the daemon created, which Remove deletes; a folder the person
	// made is theirs, and Remove sets it aside instead.
	Made bool `json:"made,omitempty"`
	// Pending is set on a made folder whose sign-in has not completed: the store does not list it, so
	// no Bot is moved to an account that holds no login yet.
	Pending bool `json:"pending,omitempty"`
	// Adopted is set on an account that had a whole Claude Code folder before the login folders
	// (Adopt), and Unmoved while that folder is not known to be set aside.
	Adopted bool `json:"adopted,omitempty"`
	Unmoved bool `json:"unmoved,omitempty"`
	// Folder is the name an adopted account's earlier folder had, where that is no name of a login
	// folder and the account was given an id of its own.
	Folder string `json:"folder,omitempty"`
	// Removed is set on an adopted account the person removed, whose earlier folder may still be there
	// and is not adopted again.
	Removed bool `json:"removed,omitempty"`
}

// Store is a place's Claude accounts. Its default account is the PC's own Claude Code configuration
// folder (--user-login-dir), where one is named, and its further accounts are the folders of the
// accounts folder (--claude-accounts-dir), each a configuration folder the person signs in to (bot
// ADR 0077). WithClaude sets both; the accounts folder alone keeps accounts. Another engine has one
// login, the PC's own folder its sandbox binds (bot ADR 0099), and no accounts here.
//
// WithLogins makes it keep the accounts of login folders instead (bot ADR 0109), of Claude Code and of
// Codex: what it knows of an account is then in a folder of its own, no workspace being shown it, and
// an account is there by that record whether or not it has a login folder yet.
type Store struct {
	// records and logins are WithLogins's folders, empty without it.
	records, logins string
	// claudeLogin is the PC's Claude Code folder, the default Claude account, empty where the place
	// names none, and claudeDir the folder of the further ones, empty where the place keeps none.
	claudeLogin, claudeDir string
	now                    func() time.Time
	mu                     sync.Mutex
	// usage is what the engines said of the accounts' usage limits, by harness.
	usage map[string]*usageBook
	// writing is held while usage is written, and never taken with mu held.
	writing sync.Mutex
}

// Open returns an empty store. now is the clock; nil, time.Now.
func Open(now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}

	return &Store{now: now, usage: map[string]*usageBook{}}
}

// WithClaude makes the store keep Claude accounts too: login is the PC's own Claude Code folder, the
// default account, and dir the folder that holds one folder for each further account. Either may be
// empty. It answers the store.
func (s *Store) WithClaude(login, dir string) *Store {
	s.claudeLogin, s.claudeDir = login, dir

	return s
}

// WithLogins makes the store keep the accounts of the login folders at logins, one at
// <harness>/<account>, and what it knows of each at records. It answers the store.
func (s *Store) WithLogins(records, logins string) *Store {
	s.records, s.logins = records, logins

	return s
}

// LoginFolders reports whether the accounts are of login folders (WithLogins).
func (s *Store) LoginFolders() bool { return s.logins != "" }

// Dir is the folder what the store knows of the harness's further accounts is in, empty for a harness
// with none. Without WithLogins it is the folder their own folders are in.
func (s *Store) Dir(harness string) string {
	if s.LoginFolders() {
		return filepath.Join(s.records, harness)
	}
	if harness == hostworkspace.ClaudeHarness {
		return s.claudeDir
	}

	return ""
}

// Keeps reports whether the store keeps accounts of the harness: Claude, where WithClaude was given,
// and each engine with a login folder of an account, where WithLogins was.
func (s *Store) Keeps(harness string) bool {
	if s.LoginFolders() {
		return hostworkspace.Profiles[harness].Account != nil
	}

	return harness == hostworkspace.ClaudeHarness && (s.claudeLogin != "" || s.claudeDir != "")
}

func (s *Store) known(harness string) error {
	if !s.Keeps(harness) {
		return fmt.Errorf("%w: %q has no accounts", ErrNotFound, harness)
	}

	return nil
}

// defaultAccount names the default account of the harness, whose login names no account, so it is a
// fixed name.
func (s *Store) defaultAccount(harness string) (string, error) {
	if s.LoginFolders() {
		return harness + "/default", nil
	}
	if harness != hostworkspace.ClaudeHarness || s.claudeLogin == "" {
		return "", ErrNotFound
	}

	return "claude/default", nil
}

// kindOf is the kind of the account a login proves: an opencode API key names itself `key`.
func kindOf(account string) Kind {
	if strings.Contains(account, "/key/") {
		return KindAPIKey
	}

	return KindSubscription
}

func (s *Store) metaPath(harness, id string) string { return filepath.Join(s.Dir(harness), id+".json") }

func (s *Store) readMeta(harness, id string) meta {
	var m meta
	if raw, err := os.ReadFile(s.metaPath(harness, id)); err == nil {
		_ = json.Unmarshal(raw, &m)
	}
	if m.State == "" {
		m.State = StateReady
	}

	return m
}

func (s *Store) writeMeta(harness, id string, m meta) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir(harness), 0o700); err != nil {
		return err
	}

	return writeWhole(s.metaPath(harness, id), raw)
}

// writeWhole writes the file so that a reader finds the old or the new one whole.
func writeWhole(path string, raw []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}

	return os.Rename(tmp, path)
}

func (s *Store) orderPath(harness string) string { return filepath.Join(s.Dir(harness), "order") }

func (s *Store) readOrder(harness string) []string {
	raw, err := os.ReadFile(s.orderPath(harness))
	if err != nil {
		return nil
	}
	var ids []string
	if json.Unmarshal(raw, &ids) != nil {
		return nil
	}

	return ids
}

// listLocked is every account of the harness in the place's order. A resting account whose time has
// passed is ready. s.mu is held.
func (s *Store) listLocked(harness string) ([]Account, error) {
	if err := s.known(harness); err != nil {
		return nil, err
	}
	var all []Account
	if account, err := s.defaultAccount(harness); err == nil {
		all = append(all, s.build(harness, DefaultID, "This PC's login", kindOf(account)))
	}
	ids, err := s.furtherIDs(harness)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		m := s.readMeta(harness, id)
		if m.Pending || m.Removed {
			continue
		}
		label := m.Label
		if label == "" {
			label = "Account " + id[:min(4, len(id))]
		}
		all = append(all, s.build(harness, id, label, KindSubscription))
	}
	order := s.readOrder(harness)
	rank := func(a Account) int {
		if i := slices.Index(order, a.ID); i >= 0 {
			return i
		}

		return len(order)
	}
	slices.SortStableFunc(all, func(a, b Account) int { return rank(a) - rank(b) })

	return all, nil
}

// furtherIDs are the ids of the harness's further accounts, those not to be listed among them.
func (s *Store) furtherIDs(harness string) ([]string, error) {
	entries, err := os.ReadDir(s.Dir(harness))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		id, account := e.Name(), e.IsDir()
		if s.LoginFolders() {
			id, account = strings.CutSuffix(id, ".json")
		}
		if account && id != DefaultID && !strings.Contains(id, ".") {
			ids = append(ids, id)
		}
	}

	return ids, nil
}

func (s *Store) build(harness, id, label string, kind Kind) Account {
	m := s.readMeta(harness, id)
	if id == DefaultID {
		m.Label = label
	}
	a := Account{ID: id, Label: label, Kind: kind, State: m.State, RestUntil: m.RestUntil, Usage: s.usageOfLocked(harness, id)}
	if a.State == StateResting && m.RestUntil != nil && !m.RestUntil.After(s.now()) {
		a.State, a.RestUntil = StateReady, nil
	}

	return a
}

// List answers the harness's accounts in the place's order.
func (s *Store) List(harness string) ([]Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.listLocked(harness)
}

// Create makes the folder of a further Claude account, mode 0700, named by a random id with no dot, and
// answers the account. The person signs in inside the folder with Claude Code's own login, so the
// store writes nothing in it (bot ADR 0077 decision 2). An account of a login folder has none until
// its sign-in makes it. The label is the person's and may be empty.
func (s *Store) Create(label string) (Account, error) {
	return s.create(label, false)
}

// CreatePending is Create for a folder whose sign-in is about to run: the account is not listed, and
// so is chosen by no Bot, until Complete.
func (s *Store) CreatePending(label string) (string, error) {
	a, err := s.create(label, true)

	return a.ID, err
}

// Complete lists an account made by CreatePending, once its sign-in has completed.
func (s *Store) Complete(harness, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.known(harness); err != nil {
		return err
	}
	m := s.readMeta(harness, id)
	if !m.Pending {
		return ErrNotFound
	}
	m.Pending = false

	return s.writeMeta(harness, id, m)
}

// Holds reports whether the place holds the account, listed or not yet.
func (s *Store) Holds(harness, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == DefaultID {
		return true
	}
	ids, err := s.furtherIDs(harness)

	return err == nil && slices.Contains(ids, id) && !s.readMeta(harness, id).Removed
}

// Known are the accounts the place holds, and apart from them those whose sign-in has not completed.
func (s *Store) Known(harness string) (held, pending []string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids, err := s.furtherIDs(harness)
	if err != nil {
		return nil, nil, err
	}
	held = []string{DefaultID}
	for _, id := range ids {
		switch m := s.readMeta(harness, id); {
		case m.Pending:
			pending = append(pending, id)
		case !m.Removed:
			held = append(held, id)
		}
	}

	return held, pending, nil
}

// newID is a random id of an account.
func newID() (string, error) {
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return hex.EncodeToString(raw), nil
}

func (s *Store) create(label string, pending bool) (Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.claudeDir == "" && !s.LoginFolders() {
		return Account{}, fmt.Errorf("%w: the place keeps no folder of further Claude accounts", ErrNotFound)
	}
	if len(label) > maxLabel || strings.ContainsAny(label, "\r\n\x00") {
		return Account{}, fmt.Errorf("%w: a label of at most %d characters on one line", ErrInvalid, maxLabel)
	}
	id, err := newID()
	if err != nil {
		return Account{}, err
	}
	if !s.LoginFolders() {
		if err := os.MkdirAll(s.claudeDir, 0o700); err != nil {
			return Account{}, err
		}
		if err := os.Mkdir(filepath.Join(s.claudeDir, id), 0o700); err != nil {
			return Account{}, err
		}
	}
	if err := s.writeMeta(hostworkspace.ClaudeHarness, id, meta{Label: label, State: StateReady, Made: true, Pending: pending}); err != nil {
		return Account{}, err
	}
	if pending {
		return Account{ID: id}, nil
	}
	list, err := s.listLocked(hostworkspace.ClaudeHarness)
	if err != nil {
		return Account{}, err
	}
	for _, a := range list {
		if a.ID == id {
			return a, nil
		}
	}

	return Account{}, ErrNotFound
}

// Folder is the Claude Code configuration folder of a Claude account: the PC's own for the default
// account, and the account's folder of the accounts folder for any other. It answers ErrNotFound for
// an account the place does not hold or whose folder holds a login alone (WithLogins), and for a folder that is a link or not a folder, which no
// sign-in is run in (bot ADR 0077).
func (s *Store) Folder(harness, id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if harness != hostworkspace.ClaudeHarness || s.LoginFolders() {
		return "", fmt.Errorf("%w: %q has no configuration folders", ErrNotFound, harness)
	}
	dir := s.claudeLogin
	if id != "" && id != DefaultID {
		if s.claudeDir == "" || id != filepath.Base(id) || strings.Contains(id, ".") {
			return "", ErrNotFound
		}
		dir = filepath.Join(s.claudeDir, id)
	}
	if dir == "" {
		return "", ErrNotFound
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return "", ErrNotFound
	}

	return dir, nil
}

// SetOrder puts the accounts in the order of ids, which must name every account of the harness once.
func (s *Store) SetOrder(harness string, ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return err
	}
	have := make([]string, 0, len(list))
	for _, a := range list {
		have = append(have, a.ID)
	}
	want := slices.Clone(ids)
	slices.Sort(want)
	slices.Sort(have)
	if !slices.Equal(want, have) {
		return fmt.Errorf("%w: the order names each of the harness's accounts once", ErrInvalid)
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir(harness), 0o700); err != nil {
		return err
	}

	return os.WriteFile(s.orderPath(harness), raw, 0o600)
}

// Remove deletes an account and its login. The default account stays: it is the engine's own login.
// A Claude folder the daemon did not create is the person's, with their sign-in in it, so Remove does
// not delete it: it renames the folder to `<id>.kept`, which the store does not list, and leaves it
// for the person (bot ADR 0077). A folder the daemon created is deleted. What was set aside of an
// account's earlier folder stays.
func (s *Store) Remove(harness, id string) error {
	if err := s.remove(harness, id); err != nil {
		return err
	}
	// What is left of it in the file is of no account, and goes with the next one that is written.
	_ = s.KeepUsage(harness)

	return nil
}

func (s *Store) remove(harness, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.known(harness); err != nil {
		return err
	}
	if id == DefaultID {
		return ErrDefault
	}
	if id == "" || id != filepath.Base(id) || strings.Contains(id, ".") {
		return ErrNotFound
	}
	ids, err := s.furtherIDs(harness)
	if err != nil {
		return err
	}
	m := s.readMeta(harness, id)
	if !slices.Contains(ids, id) || m.Removed {
		return ErrNotFound
	}
	if err := s.dropFolder(harness, id, m); err != nil {
		return err
	}
	s.forgetUsageLocked(harness, id)
	if m.Adopted {
		m.Removed = true
		if err := s.writeMeta(harness, id, m); err != nil {
			return err
		}
	} else {
		_ = os.Remove(s.metaPath(harness, id))
	}
	if order := s.readOrder(harness); slices.Contains(order, id) {
		raw, _ := json.Marshal(slices.DeleteFunc(order, func(o string) bool { return o == id }))
		return os.WriteFile(s.orderPath(harness), raw, 0o600)
	}

	return nil
}

// dropFolder deletes the account's folder where the daemon made it, and else renames it out of use.
func (s *Store) dropFolder(harness, id string, m meta) error {
	dir := filepath.Join(s.Dir(harness), id)
	if s.LoginFolders() {
		dir = filepath.Join(s.logins, harness, id)
	}
	if harness != hostworkspace.ClaudeHarness || m.Made {
		return os.RemoveAll(dir)
	}
	kept := dir + ".kept"
	if _, err := os.Lstat(kept); err == nil {
		kept += "-" + strconv.FormatInt(s.now().UnixNano(), 10)
	}
	if err := os.Rename(dir, kept); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// Rename changes an account's label.
func (s *Store) Rename(harness, id, label string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if label == "" || len(label) > maxLabel || strings.ContainsAny(label, "\r\n\x00") {
		return fmt.Errorf("%w: a label of 1 to %d characters on one line", ErrInvalid, maxLabel)
	}
	list, err := s.listLocked(harness)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list, func(a Account) bool { return a.ID == id }) {
		return ErrNotFound
	}
	if id == DefaultID {
		return ErrDefault
	}
	m := s.readMeta(harness, id)
	m.Label = label

	return s.writeMeta(harness, id, m)
}

// mark records the state of an account.
func (s *Store) mark(harness, id string, state State, until *time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list, func(a Account) bool { return a.ID == id }) {
		return ErrNotFound
	}
	m := s.readMeta(harness, id)
	m.State, m.RestUntil = state, until

	return s.writeMeta(harness, id, m)
}

// Rest records that the account reached its usage limit and is usable again at until.
func (s *Store) Rest(harness, id string, until time.Time) error {
	if !until.After(s.now()) {
		return fmt.Errorf("%w: a limit's reset is in the future", ErrInvalid)
	}

	return s.mark(harness, id, StateResting, &until)
}

// Expire records that the account's provider refused its login.
func (s *Store) Expire(harness, id string) error { return s.mark(harness, id, StateExpired, nil) }

// Renewed records that the account's login works again, since a task ran on it: an expired one is ready.
func (s *Store) Renewed(harness, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.readyLocked(harness, id, StateExpired)
}

// SignedIn records that the person signed the account in: one that is expired or rests is ready, and what
// was known of its usage is forgotten, since the login may be another provider account's.
func (s *Store) SignedIn(harness, id string) error {
	s.mu.Lock()
	s.forgetUsageLocked(harness, id)
	err := s.readyLocked(harness, id, StateExpired, StateResting)
	s.mu.Unlock()

	return errors.Join(err, s.KeepUsage(harness))
}

// readyLocked makes the account ready where it is in one of the states. s.mu is held.
func (s *Store) readyLocked(harness, id string, from ...State) error {
	if err := s.known(harness); err != nil {
		return err
	}
	m := s.readMeta(harness, id)
	if !slices.Contains(from, m.State) {
		return nil
	}
	m.State, m.RestUntil = StateReady, nil

	return s.writeMeta(harness, id, m)
}

// Choice is the account a Bot uses now, or why it has none.
type Choice struct {
	// ID is the account to use, "" where none is usable.
	ID string
	// ResumesAt is when the first resting account is usable again, where none is usable now and one
	// rests.
	ResumesAt *time.Time
}

// Ordered are the accounts of the Bot's own list in its order, or all in the place's order where the
// list is empty.
func (s *Store) Ordered(harness string, wanted []string) ([]Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return nil, err
	}

	return s.orderedLocked(harness, list, wanted), nil
}

func (s *Store) orderedLocked(harness string, list []Account, wanted []string) []Account {
	if len(wanted) == 0 {
		return list
	}
	byID := map[string]Account{}
	for _, a := range list {
		byID[a.ID] = a
	}
	var ordered []Account
	for _, id := range wanted {
		a, ok := byID[id]
		if !ok {
			// A Bot's list may name an account as it was named before Adopt.
			a, ok = byID[s.adoptedAs(harness, id)]
		}
		if ok {
			ordered = append(ordered, a)
		}
	}

	return ordered
}

// Choose answers the account a Bot uses: the first account that is ready in the order of the Bot's
// own list, or in the place's order where the list is empty. An account of a kind apiKey is used only
// where paidKeys is true. A listed account that does not exist is skipped.
func (s *Store) Choose(harness string, wanted []string, paidKeys bool) (Choice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return Choice{}, err
	}
	var out Choice
	for _, a := range s.orderedLocked(harness, list, wanted) {
		switch {
		case a.Kind == KindAPIKey && !paidKeys, a.State == StateExpired:
		case a.State == StateReady:
			return Choice{ID: a.ID}, nil
		case a.State == StateResting && (out.ResumesAt == nil || a.RestUntil.Before(*out.ResumesAt)):
			out.ResumesAt = a.RestUntil
		}
	}

	return out, nil
}
