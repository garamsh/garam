// Package accounts keeps a place's AI accounts for each engine: the logins the owner registered, in
// the daemon's own folder, their order, and which of them rest or have expired (bot ADR 0070). A
// Claude account is a Claude Code configuration folder the person signs in to, and this package
// reads no file in it (bot ADR 0077). No answer of this package carries a secret.
package accounts

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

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

// maxLabel is the longest label of an account, in characters.
const maxLabel = 128

// Account is one account as the API shows it. It carries no credential.
type Account struct {
	ID        string     `json:"id"`
	Label     string     `json:"label"`
	Kind      Kind       `json:"kind"`
	State     State      `json:"state"`
	RestUntil *time.Time `json:"restUntil,omitempty"`
	// RestGuessed is set where no engine named RestUntil: it is only when the account is tried again.
	RestGuessed bool `json:"restGuessed,omitempty"`
	// Usage is what the account's engine last said of its usage limits that still holds.
	Usage []Usage `json:"usage,omitempty"`
	// Console is set where the account's login is of a Claude Console account, whose use is billed as the
	// API's (bot ADR 0137).
	Console bool `json:"console,omitempty"`
	// Bot is the identity of the one Bot whose own login this is (garam ADR-0451 decision 9), empty for an
	// account of the place. No other Bot runs on it, and it is never the one in use.
	Bot string `json:"-"`
	// rests is meta's ModelRests, those that are not over, and guesses is meta's Guessed.
	rests   map[string]time.Time
	guesses map[string]bool
}

// For is the account as it is to a Bot whose tasks run on model, empty for the engine's own default: it
// rests too while its limit of that model is reached.
func (a Account) For(model string) Account {
	for of, until := range a.rests {
		if !isOf(model, of) || a.State != StateReady && (a.State != StateResting || !a.RestUntil.Before(until)) {
			continue
		}
		a.State, a.RestUntil, a.RestGuessed = StateResting, &until, a.guesses[of]
	}

	return a
}

// isOf reports whether model is of, or of the models named by a part of their names, as "opus" is.
func isOf(model, of string) bool {
	return model == of || of != "" && strings.Contains(strings.ToLower(model), of)
}

// Login is what kind of login the person signed an account in with.
type Login string

// The kinds of login.
const (
	LoginSubscription Login = "subscription"
	// LoginConsole is a Claude Console account's.
	LoginConsole Login = "console"
)

type meta struct {
	// Label is what the person named the account, and Email what its engine says its owner is known by,
	// which names it where the person did not.
	Label string `json:"label"`
	Email string `json:"email,omitempty"`
	// EmailOf is whose login gave the email, as the guard's digest.
	EmailOf string `json:"emailOf,omitempty"`
	// Login is empty for an account not signed in to yet, and in a record from before it was kept.
	Login     Login      `json:"login,omitempty"`
	State     State      `json:"state"`
	RestUntil *time.Time `json:"restUntil,omitempty"`
	// ModelRests is until when the account rests for the Bots on one model alone, by isOf's names.
	ModelRests map[string]time.Time `json:"modelRests,omitempty"`
	// Guessed are the rests whose end no engine named, and Backoff the last such rest of each: by the
	// names of ModelRests, and by wholeRest for RestUntil.
	Guessed map[string]bool    `json:"guessed,omitempty"`
	Backoff map[string]backoff `json:"backoff,omitempty"`
	// Made is set on a Claude folder the daemon created, which Remove deletes; a folder the person
	// made is theirs, and Remove sets it aside instead.
	Made bool `json:"made,omitempty"`
	// Bot is Account's.
	Bot string `json:"bot,omitempty"`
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
	// Gone is set on the own login of a Bot that was deleted, until it is removed.
	Gone bool `json:"gone,omitempty"`
	// own is set where the record's name says it is a Bot's own login, and broken where the record could
	// not be read. Neither is in the record.
	own, broken bool
}

// ownRecord ends the name of the record of a Bot's own login, before ".json". The record's name says whose
// kind it is, so an earlier daemon, which lists no record with a dot in its id, and a record that cannot be
// read both leave the login to no other Bot.
const ownRecord = ".own"

// recordIn is the path of the record of the account id in the folder dir, and whether it is a Bot's own.
func recordIn(dir, id string) (string, bool) {
	own := filepath.Join(dir, id+ownRecord+".json")
	if _, err := os.Lstat(own); !errors.Is(err, fs.ErrNotExist) {
		return own, true
	}

	return filepath.Join(dir, id+".json"), false
}

// Store is a place's accounts of the engines with login folders (bot ADR 0109), Claude Code and Codex.
// What it knows of an account is in a folder of its own, no workspace being shown it, and an account
// is there by that record whether or not it has a login folder yet. Another engine has one login and
// no accounts here.
type Store struct {
	// records and logins are WithLogins's folders, empty without it.
	records, logins string
	now             func() time.Time
	mu              sync.Mutex
	// unnamed are the accounts, by harness/id, whose kept email is of a login before and could not be
	// dropped.
	unnamed map[string]bool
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

	return &Store{now: now, unnamed: map[string]bool{}, usage: map[string]*usageBook{}}
}

// WithLogins makes the store keep the accounts of the login folders at logins, one at
// <harness>/<account>, and what it knows of each at records. It answers the store.
func (s *Store) WithLogins(records, logins string) *Store {
	s.records, s.logins = records, logins

	return s
}

// Dir is the folder what the store knows of the harness's accounts is in.
func (s *Store) Dir(harness string) string { return filepath.Join(s.records, harness) }

// Keeps reports whether the store keeps accounts of the harness: each engine with a login folder of an
// account, where WithLogins was given.
func (s *Store) Keeps(harness string) bool {
	return s.logins != "" && hostworkspace.Profiles[harness].Account != nil
}

func (s *Store) known(harness string) error {
	if !s.Keeps(harness) {
		return fmt.Errorf("%w: %q has no accounts", ErrNotFound, harness)
	}

	return nil
}

func (s *Store) metaPath(harness, id string) string {
	path, _ := recordIn(s.Dir(harness), id)

	return path
}

func (s *Store) readMeta(harness, id string) meta { return metaIn(s.Dir(harness), id) }

// metaIn is what is known of the account id in the folder dir of records. A record that is there and cannot
// be read is broken, but for the default account's, which is the engine's own login whatever its record says.
func metaIn(dir, id string) meta {
	var m meta
	path, own := recordIn(dir, id)
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &m)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		m = meta{broken: id != DefaultID}
	}
	m.own = own
	// The daemon made every folder of a Bot's own login.
	m.Made = m.Made || own
	if m.State == "" {
		m.State = StateReady
	}

	return m
}

func (s *Store) writeMeta(harness, id string, m meta) error {
	if m.broken {
		return fmt.Errorf("accounts: the record of %s of %s cannot be read", id, harness)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir(harness), 0o700); err != nil {
		return err
	}
	path := filepath.Join(s.Dir(harness), id+".json")
	if m.own || m.Bot != "" {
		path = filepath.Join(s.Dir(harness), id+ownRecord+".json")
	}

	return writeWhole(path, raw)
}

// writeWhole writes the file so that a reader finds the old or the new one whole.
func writeWhole(path string, raw []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}

	return os.Rename(tmp, path)
}

// orderFile is the file of the accounts' order beside their records.
const orderFile = "order"

func (s *Store) orderPath(harness string) string { return filepath.Join(s.Dir(harness), orderFile) }

func (s *Store) readOrder(harness string) []string { return orderIn(s.Dir(harness)) }

// orderIn is the order of the accounts in the folder dir of records.
func orderIn(dir string) []string {
	raw, err := os.ReadFile(filepath.Join(dir, orderFile))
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
	all := []Account{s.build(harness, DefaultID, "This PC's login", KindSubscription)}
	ids, err := s.furtherIDs(harness)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		m := s.readMeta(harness, id)
		if m.Pending || !m.usable() {
			continue
		}
		all = append(all, s.build(harness, id, "Account "+id[:min(4, len(id))], KindSubscription))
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
		id, account := strings.CutSuffix(e.Name(), ".json")
		id = strings.TrimSuffix(id, ownRecord)
		if account && id != DefaultID && !strings.Contains(id, ".") && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}

	return ids, nil
}

// build is the account as it is listed: by the name the person gave it, else by its owner's email, else
// by the label.
func (s *Store) build(harness, id, label string, kind Kind) Account {
	m := s.readMeta(harness, id)
	if s.unnamed[harness+"/"+id] {
		m.Email = ""
	}
	label = cmp.Or(m.Label, m.Email, label)
	a := Account{ID: id, Label: label, Kind: kind, State: m.State, RestUntil: m.RestUntil, Usage: s.usageOfLocked(harness, id), Console: m.Login == LoginConsole, Bot: m.Bot}
	if a.State == StateResting && m.RestUntil != nil && !m.RestUntil.After(s.now()) {
		a.State, a.RestUntil = StateReady, nil
	}
	a.RestGuessed = a.State == StateResting && m.Guessed[wholeRest]
	a.rests, a.guesses = s.running(m.ModelRests), m.Guessed

	return a
}

// List answers the harness's accounts in the place's order.
func (s *Store) List(harness string) ([]Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.listLocked(harness)
}

// Create makes a further Claude account, named by a random id with no dot, and answers it. It has no
// login folder until its sign-in makes it. The label is the person's and may be empty.
func (s *Store) Create(label string) (Account, error) {
	return s.create(label, "", false)
}

// CreatePending is Create for an account whose sign-in is about to run: the account is not listed, and
// so is chosen by no Bot, until Complete.
func (s *Store) CreatePending(label string) (string, error) {
	a, err := s.create(label, "", true)

	return a.ID, err
}

// CreatePendingOwn is CreatePending for the account that is the own login of the Bot of the identity bot.
func (s *Store) CreatePendingOwn(bot string) (string, error) {
	a, err := s.create("", bot, true)

	return a.ID, err
}

// ownMark begins the one entry of a list that asks for a Bot's own account. It holds a byte no account is
// named with, so no declaration's list asks for one: an account's id there is a name.
const ownMark = "\x00own:"

// OwnLogin is the list of a Bot that runs on its own login alone, as Ordered and the others take it.
func OwnLogin(bot string) []string { return []string{ownMark + bot} }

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

	return err == nil && slices.Contains(ids, id) && s.readMeta(harness, id).usable()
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
		case m.Gone:
			// Its folder stays until it is removed.
			held = append(held, id)
		case m.Pending:
			pending = append(pending, id)
		case !m.Removed:
			held = append(held, id)
		}
	}

	return held, pending, nil
}

// usable reports whether the record is of an account the place still holds and can read.
func (m meta) usable() bool { return !m.Removed && !m.Gone && !m.broken && (!m.own || m.Bot != "") }

// Forsake marks the own logins of the Bot of the identity bot gone: no Bot runs on one from here on, and
// Gone answers each until it is removed.
func (s *Store) Forsake(harness, bot string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.known(harness); err != nil {
		return err
	}
	ids, err := s.furtherIDs(harness)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if m := s.readMeta(harness, id); m.own && !m.broken && m.Bot == bot && !m.Gone {
			m.Gone = true
			err = errors.Join(err, s.writeMeta(harness, id, m))
		}
	}

	return err
}

// Gone are the own logins of deleted Bots that are not removed yet.
func (s *Store) Gone(harness string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids, err := s.furtherIDs(harness)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(ids, func(id string) bool { return !s.readMeta(harness, id).Gone }), nil
}

// newID is a random id of an account.
func newID() (string, error) {
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return hex.EncodeToString(raw), nil
}

func (s *Store) create(label, bot string, pending bool) (Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.known(hostworkspace.ClaudeHarness); err != nil {
		return Account{}, err
	}
	if utf8.RuneCountInString(label) > maxLabel || strings.ContainsAny(label, "\r\n\x00") {
		return Account{}, fmt.Errorf("%w: a label of at most %d characters on one line", ErrInvalid, maxLabel)
	}
	id, err := newID()
	if err != nil {
		return Account{}, err
	}
	if err := s.writeMeta(hostworkspace.ClaudeHarness, id, meta{Label: label, State: StateReady, Made: true, Pending: pending, Bot: bot}); err != nil {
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

// SetOrder puts the accounts in the order of ids, which must name every account of the harness once. One
// that is a Bot's own need not be named.
func (s *Store) SetOrder(harness string, ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return err
	}
	have := make([]string, 0, len(list))
	own := map[string]bool{}
	for _, a := range list {
		if a.Bot != "" {
			own[a.ID] = true
			continue
		}
		have = append(have, a.ID)
	}
	want := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return own[id] })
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
	dir := filepath.Join(s.logins, harness, id)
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
	if label == "" || utf8.RuneCountInString(label) > maxLabel || strings.ContainsAny(label, "\r\n\x00") {
		return fmt.Errorf("%w: a label of 1 to %d characters on one line", ErrInvalid, maxLabel)
	}
	list, err := s.listLocked(harness)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list, func(a Account) bool { return a.ID == id }) {
		return ErrNotFound
	}
	m := s.readMeta(harness, id)
	m.Label = label

	return s.writeMeta(harness, id, m)
}

// EmailOf drops the account's email where another login than owner's gave it, or none where owner is
// empty. A daemon that ended may have left one it could not drop.
func (s *Store) EmailOf(harness, id, owner string) error {
	s.mu.Lock()
	m := s.readMeta(harness, id)
	s.mu.Unlock()
	if m.Email == "" || owner != "" && m.EmailOf == owner {
		return nil
	}
	_, err := s.Email(harness, id, "", "")

	return err
}

// Email keeps the email that owner, whose login the account is, is known by, none where it is empty, and
// answers whether it is another than before. The one before is shown no more, also where the new one could not be
// written. One that is no line of a label's length is taken for none, and no error carries it.
func (s *Store) Email(harness, id, owner, email string) (news bool, err error) {
	if utf8.RuneCountInString(email) > maxLabel || strings.ContainsFunc(email, func(r rune) bool { return !unicode.IsPrint(r) }) {
		email = ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.known(harness); err != nil {
		return false, err
	}
	m := s.readMeta(harness, id)
	key := harness + "/" + id
	if email == "" {
		owner = ""
	}
	if m.Email == email && m.EmailOf == owner || m.Removed {
		news = s.unnamed[key]
		delete(s.unnamed, key)
		return news, nil
	}
	if _, err := os.Stat(s.metaPath(harness, id)); id != DefaultID && err != nil {
		// The person removed the account meanwhile.
		return false, nil //nolint:nilerr // there is no account to name
	}
	news = m.Email != email || s.unnamed[key]
	m.Email, m.EmailOf = email, owner
	if err := s.writeMeta(harness, id, m); err != nil {
		s.unnamed[key] = true
		return true, err
	}
	delete(s.unnamed, key)

	return news, nil
}

// mark records the state of an account.
func (s *Store) mark(harness, id string, state State) error {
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
	m.State, m.RestUntil = state, nil
	delete(m.Guessed, wholeRest)

	return s.writeMeta(harness, id, m)
}

// backoff is a rest of no named end: how long it was, and when it ends.
type backoff struct {
	Length time.Duration `json:"length"`
	Until  time.Time     `json:"until"`
}

// wholeRest names the rest of an account as a whole among its rests of models. No model has this name.
const wholeRest = "*"

// Rest records that the account reached its usage limit and is usable again at until. Where until is zero
// it is tried again after DefaultRest, twice as long as the time before where no task was done on it since
// (Answered), up to MaxRest, and no sooner than a rest it has already. A rest that ended longer than
// restForgotten ago counts no more.
func (s *Store) Rest(harness, id string, until time.Time) error {
	return s.rest(harness, id, until, func(m *meta, end endOfRest) {
		var before time.Time
		if m.State == StateResting && m.RestUntil != nil {
			before = *m.RestUntil
		}
		at := end(wholeRest, before)
		m.State, m.RestUntil = StateResting, &at
	})
}

// RestModel records that the account reached its limit of the models named by family, and is usable for
// them again at until, as Rest reads it. ran is the model of the task that met it, which may name none of the
// family.
func (s *Store) RestModel(harness, id, family, ran string, until time.Time) error {
	return s.rest(harness, id, until, func(m *meta, end endOfRest) {
		m.ModelRests = s.running(m.ModelRests)
		m.ModelRests[family] = end(family, m.ModelRests[family])
		if ran = strings.ToLower(ran); !isOf(ran, family) {
			m.ModelRests[ran] = end(ran, m.ModelRests[ran])
		}
	})
}

// endOfRest is when the rest of the name ends, where before is the end written there, zero for none.
type endOfRest func(of string, before time.Time) time.Time

// rest has keep write a rest down in the account's record.
func (s *Store) rest(harness, id string, until time.Time, keep func(m *meta, end endOfRest)) error {
	if !until.IsZero() && !until.After(s.now()) {
		return fmt.Errorf("%w: a limit's reset is in the future", ErrInvalid)
	}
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
	if m.Guessed == nil {
		m.Guessed, m.Backoff = map[string]bool{}, map[string]backoff{}
	}
	if m.Backoff == nil {
		m.Backoff = map[string]backoff{}
	}
	keep(&m, func(of string, before time.Time) time.Time {
		if !until.IsZero() {
			delete(m.Guessed, of)
			delete(m.Backoff, of)
			return until
		}
		last := m.Backoff[of]
		length := last.Length
		switch {
		case length == 0 || s.now().Sub(last.Until) > restForgotten:
			length = DefaultRest
		case !before.After(s.now()):
			// It was tried again and met the limit still.
			length = min(2*length, MaxRest)
		}
		usual := s.now().Add(length)
		if !usual.After(before) {
			return before
		}
		m.Guessed[of], m.Backoff[of] = true, backoff{Length: length, Until: usual}

		return usual
	})

	return s.writeMeta(harness, id, m)
}

// Answered records that a task on model was done on the account, so that the next limit that names no
// reset rests it for DefaultRest again.
func (s *Store) Answered(harness, id, model string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.known(harness); err != nil {
		return err
	}
	m := s.readMeta(harness, id)
	was := len(m.Backoff)
	model = strings.ToLower(model)
	maps.DeleteFunc(m.Backoff, func(of string, _ backoff) bool { return of == wholeRest || isOf(model, of) })
	if len(m.Backoff) == was {
		return nil
	}

	return s.writeMeta(harness, id, m)
}

// running are the rests that are not over.
func (s *Store) running(rests map[string]time.Time) map[string]time.Time {
	out := map[string]time.Time{}
	for of, until := range rests {
		if until.After(s.now()) {
			out[of] = until
		}
	}

	return out
}

// Expire records that the account's provider refused its login.
func (s *Store) Expire(harness, id string) error { return s.mark(harness, id, StateExpired) }

// Renewed records that the account's login works again, since a task ran on it: an expired one is ready.
func (s *Store) Renewed(harness, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.readyLocked(harness, id, StateExpired)
}

// nobody is the owner of an account no Bot runs on, since its record does not say whose it is. No Bot's
// identity holds its first byte.
const nobody = "\x00nobody"

// Owner is the identity of the Bot whose own login the account is, empty for one of the place.
func (s *Store) Owner(harness, id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.Keeps(harness) || id != filepath.Base(id) {
		return ""
	}

	m := s.readMeta(harness, id)
	if m.broken || m.own && m.Bot == "" {
		return nobody
	}

	return m.Bot
}

// LoginOf is the kind of the account's login, empty where none is kept.
func (s *Store) LoginOf(harness, id string) Login {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.readMeta(harness, id).Login
}

// SetLogin keeps the kind of login the account is signed in with.
func (s *Store) SetLogin(harness, id string, login Login) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.known(harness); err != nil {
		return err
	}
	m := s.readMeta(harness, id)
	if m.Login == login {
		return nil
	}
	m.Login = login

	return s.writeMeta(harness, id, m)
}

// SignedIn records that the person signed the account in: one that is expired or rests is ready, and what
// was known of its usage is forgotten, since the login may be another provider account's.
func (s *Store) SignedIn(harness, id string) error {
	s.mu.Lock()
	s.forgetUsageLocked(harness, id)
	err := s.readyLocked(harness, id, StateExpired, StateResting)
	if m := s.readMeta(harness, id); err == nil && (len(m.ModelRests) > 0 || len(m.Backoff) > 0) {
		m.ModelRests, m.Guessed, m.Backoff = nil, nil, nil
		err = s.writeMeta(harness, id, m)
	}
	err = errors.Join(err, s.unleaveLocked(harness, id))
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
	delete(m.Guessed, wholeRest)

	return s.writeMeta(harness, id, m)
}

// Choice is the account a Bot uses now, or why it has none.
type Choice struct {
	// ID is the account to use, "" where none is usable.
	ID string
	// ResumesAt is when the first resting account is usable again, where none is usable now and one
	// rests.
	ResumesAt *time.Time
	// ResumesGuessed is set where no engine named ResumesAt.
	ResumesGuessed bool
}

// Ordered are the accounts a Bot runs on, the first that is usable: the one in use, or the first of the
// Bot's own list where that list has it not (bot ADR 0114), and after it, where Auto is on, the others of
// the list, or of the place's where it is empty. Each is as it is to a Bot on the model (For).
func (s *Store) Ordered(harness string, wanted []string, model string) ([]Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return nil, err
	}

	return s.orderedLocked(harness, list, wanted, model), nil
}

// Home is the account a Bot runs on where no usage limit is reached, none where it has none.
func (s *Store) Home(harness string, wanted []string) (string, error) {
	ordered, err := s.Ordered(harness, wanted, "")
	if err != nil || len(ordered) == 0 {
		return "", err
	}

	return ordered[0].ID, nil
}

// goesOnTo reports whether a Bot that reached a limit on from may go on
// with to, where its engine's switch is on: the one condition on whom a
// switch moves to. keys is that the switch moves between paid keys.
func goesOnTo(from, to Account, keys bool) bool {
	if from.Kind != to.Kind || from.Console || to.Console {
		return false
	}

	return from.Kind == KindSubscription || from.Kind == KindAPIKey && keys
}

func (s *Store) orderedLocked(harness string, list []Account, wanted []string, model string) []Account {
	own := s.ownLocked(harness, list, wanted)
	if len(own) == 0 {
		return nil
	}
	use := s.inUseLocked(harness, list)
	i := slices.IndexFunc(own, func(a Account) bool { return a.ID == use.Account })
	if i < 0 {
		i = firstOf(own, wanted)
	}
	if i < 0 {
		return nil
	}
	ordered, left := []Account{own[i].For(model)}, use.leftBy(own)
	chosen := s.switchingLocked()
	if !chosen.on(harness) {
		return ordered
	}
	// Claude Code's switch is on until turned off, and that alone moves
	// no Bot from one paid key to another (ADR 0136).
	keys := harness != claudeHarness || chosen.ClaudeKeys
	for j, a := range own {
		// One whose login was refused was left.
		if j == i || !goesOnTo(own[i], a, keys) || a.State == StateExpired && slices.Contains(left, a.ID) {
			continue
		}
		ordered = append(ordered, a.For(model))
	}

	return ordered
}

// firstOf is which of own, the accounts of the Bot's list wanted, it runs on where that list has not the one
// in use: the first that is no Console account, whose use costs money. A Console account is it only where the
// person put nothing else in the list, and it is -1 where there is none or the list is empty.
func firstOf(own []Account, wanted []string) int {
	i := slices.IndexFunc(own, func(a Account) bool { return !a.Console })
	if len(wanted) == 0 || i < 0 && len(own) < len(wanted) {
		return -1
	}

	return max(0, i)
}

// Own are the harness's accounts a Bot's own list names, in its order, or all where it is empty.
func (s *Store) Own(harness string, wanted []string) ([]Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return nil, err
	}

	return s.ownLocked(harness, list, wanted), nil
}

// ownLocked are the accounts of list a Bot's own list names, in its order, or all where it is empty. An
// account that is a Bot's own is among them only where the list is OwnLogin of that Bot. s.mu is held.
func (s *Store) ownLocked(harness string, list []Account, wanted []string) []Account {
	if len(wanted) == 1 {
		if bot, asks := strings.CutPrefix(wanted[0], ownMark); asks {
			return slices.DeleteFunc(slices.Clone(list), func(a Account) bool { return bot == "" || a.Bot != bot })
		}
	}
	list = shared(list)
	if len(wanted) == 0 {
		return list
	}
	byID := map[string]Account{}
	for _, a := range list {
		byID[a.ID] = a
	}
	var own []Account
	for _, id := range wanted {
		a, ok := byID[id]
		if !ok {
			// A Bot's list may name an account as it was named before Adopt.
			a, ok = byID[s.adoptedAs(harness, id)]
		}
		if ok {
			own = append(own, a)
		}
	}

	return own
}

// shared are the accounts of list that are of no one Bot.
func shared(list []Account) []Account {
	return slices.DeleteFunc(slices.Clone(list), func(a Account) bool { return a.Bot != "" })
}

// Choose answers the account a Bot uses: the first of Ordered that is ready, and none
// where the first needs a sign-in. An account of a kind apiKey is used only
// where paidKeys is true. A listed account that does not exist is skipped. model is the one the Bot's tasks
// run on, for which an account may rest that is ready for others.
func (s *Store) Choose(harness string, wanted []string, paidKeys bool, model string) (Choice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return Choice{}, err
	}

	return pick(s.orderedLocked(harness, list, wanted, model), paidKeys), nil
}

// pick is the Choice among the accounts of Ordered.
func pick(ordered []Account, paidKeys bool) Choice {
	var out Choice
	for i, a := range ordered {
		if i == 0 && a.State == StateExpired {
			// A limit alone has a Bot go on with another account.
			break
		}
		switch {
		case a.Kind == KindAPIKey && !paidKeys, a.State == StateExpired:
		case a.State == StateReady:
			return Choice{ID: a.ID}
		case a.State == StateResting && (out.ResumesAt == nil || a.RestUntil.Before(*out.ResumesAt)):
			out.ResumesAt, out.ResumesGuessed = a.RestUntil, a.RestGuessed
		}
	}

	return out
}
