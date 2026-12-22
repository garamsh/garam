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
}

// Store is a place's Claude accounts. Its default account is the PC's own Claude Code configuration
// folder (--user-login-dir), where one is named, and its further accounts are the folders of the
// accounts folder (--claude-accounts-dir), each a configuration folder the person signs in to (bot
// ADR 0077). WithClaude sets both; the accounts folder alone keeps accounts. Another engine has one
// login, the PC's own folder its sandbox binds (bot ADR 0099), and no accounts here.
type Store struct {
	// claudeLogin is the PC's Claude Code folder, the default Claude account, empty where the place
	// names none, and claudeDir the folder of the further ones, empty where the place keeps none.
	claudeLogin, claudeDir string
	now                    func() time.Time
	mu                     sync.Mutex
}

// Open returns an empty store. now is the clock; nil, time.Now.
func Open(now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}

	return &Store{now: now}
}

// WithClaude makes the store keep Claude accounts too: login is the PC's own Claude Code folder, the
// default account, and dir the folder that holds one folder for each further account. Either may be
// empty. It answers the store.
func (s *Store) WithClaude(login, dir string) *Store {
	s.claudeLogin, s.claudeDir = login, dir

	return s
}

// Dir is the folder the further accounts of the harness are in, empty for a harness with none.
func (s *Store) Dir(harness string) string {
	if harness == hostworkspace.ClaudeHarness {
		return s.claudeDir
	}

	return ""
}

// Keeps reports whether the store keeps accounts of the harness: Claude, where WithClaude was given.
func (s *Store) Keeps(harness string) bool {
	return harness == hostworkspace.ClaudeHarness && (s.claudeLogin != "" || s.claudeDir != "")
}

func (s *Store) known(harness string) error {
	if !s.Keeps(harness) {
		return fmt.Errorf("%w: %q has no accounts", ErrNotFound, harness)
	}

	return nil
}

// defaultAccount names the default Claude account, the PC's folder, which names no account, so it is
// a fixed name.
func (s *Store) defaultAccount(harness string) (string, error) {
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
	tmp := s.metaPath(harness, id) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}

	return os.Rename(tmp, s.metaPath(harness, id))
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
	entries, err := os.ReadDir(s.Dir(harness))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() || strings.Contains(e.Name(), ".") {
			continue
		}
		account := "claude/" + e.Name()
		m := s.readMeta(harness, e.Name())
		if m.Pending {
			continue
		}
		label := m.Label
		if label == "" {
			label = "Account " + e.Name()[:4]
		}
		all = append(all, s.build(harness, e.Name(), label, kindOf(account)))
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

func (s *Store) build(harness, id, label string, kind Kind) Account {
	m := s.readMeta(harness, id)
	if id == DefaultID {
		m.Label = label
	}
	a := Account{ID: id, Label: label, Kind: kind, State: m.State, RestUntil: m.RestUntil}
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
// store writes nothing in it (bot ADR 0077 decision 2). The label is the person's and may be empty.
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

func (s *Store) create(label string, pending bool) (Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.claudeDir == "" {
		return Account{}, fmt.Errorf("%w: the place keeps no folder of further Claude accounts", ErrNotFound)
	}
	if len(label) > maxLabel || strings.ContainsAny(label, "\r\n\x00") {
		return Account{}, fmt.Errorf("%w: a label of at most %d characters on one line", ErrInvalid, maxLabel)
	}
	if err := os.MkdirAll(s.claudeDir, 0o700); err != nil {
		return Account{}, err
	}
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return Account{}, err
	}
	id := hex.EncodeToString(raw)
	if err := os.Mkdir(filepath.Join(s.claudeDir, id), 0o700); err != nil {
		return Account{}, err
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
// an account the place does not hold, and for a folder that is a link or not a folder, which no
// sign-in is run in (bot ADR 0077).
func (s *Store) Folder(harness, id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if harness != hostworkspace.ClaudeHarness {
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
// for the person (bot ADR 0077). A folder the daemon created is deleted.
func (s *Store) Remove(harness, id string) error {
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
	if _, err := os.Lstat(filepath.Join(s.Dir(harness), id)); err != nil {
		return ErrNotFound
	}
	dir := filepath.Join(s.Dir(harness), id)
	if harness == hostworkspace.ClaudeHarness && !s.readMeta(harness, id).Made {
		if err := os.Rename(dir, dir+".kept"); err != nil {
			return err
		}
	} else if err := os.RemoveAll(dir); err != nil {
		return err
	}
	_ = os.Remove(s.metaPath(harness, id))
	if order := s.readOrder(harness); slices.Contains(order, id) {
		raw, _ := json.Marshal(slices.DeleteFunc(order, func(o string) bool { return o == id }))
		return os.WriteFile(s.orderPath(harness), raw, 0o600)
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

// Renewed records that the account's login works again, since the person signed it in or a task ran
// on it: an expired one is ready.
func (s *Store) Renewed(harness, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.known(harness); err != nil {
		return err
	}
	m := s.readMeta(harness, id)
	if m.State != StateExpired {
		return nil
	}
	m.State = StateReady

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
	byID := map[string]Account{}
	for _, a := range list {
		byID[a.ID] = a
	}
	ordered := list
	if len(wanted) > 0 {
		ordered = nil
		for _, id := range wanted {
			if a, ok := byID[id]; ok {
				ordered = append(ordered, a)
			}
		}
	}
	var out Choice
	for _, a := range ordered {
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
