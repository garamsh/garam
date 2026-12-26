package accounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// switching is what the person chose of which accounts the Bots run on, the place's one file of it.
type switching struct {
	// Auto has a Bot go on with the next account at a usage limit.
	Auto bool `json:"auto,omitempty"`
	// InUse is the account each harness's Bots run on.
	InUse map[string]inUse `json:"inUse,omitempty"`
	// Lost is set once the file could not be read: which account the person chose is then not known where
	// InUse has none, rather than that they chose none.
	Lost bool `json:"lost,omitempty"`
}

// follows reports whether the harness's Bots go on with a by themselves where the account the person chose,
// if they chose one, is there no more: with a Console account, whose use costs money, only where they never
// chose any.
func (c switching) follows(harness string, a Account) bool {
	return !a.Console || c.InUse[harness].Account == "" && !c.Lost
}

type inUse struct {
	Account string `json:"account"`
	// Left are the accounts the person had the Bots leave as they chose Account: none waits for a sign-in
	// there, whether its login was refused by then or is refused only as a Bot ends its task on it. One
	// that is signed in to, or that a Bot came back to at a usage limit, is none of them any more.
	Left []string `json:"left,omitempty"`
}

// switchingFile is beside the folders of what is known of each harness's accounts.
const switchingFile = "switching.json"

// switchingLocked is what the person chose. A file that cannot be read is none, and Lost. s.mu is held.
func (s *Store) switchingLocked() switching {
	out := switching{InUse: map[string]inUse{}}
	raw, err := os.ReadFile(filepath.Join(s.records, switchingFile))
	if errors.Is(err, fs.ErrNotExist) {
		return out
	}
	if err != nil || json.Unmarshal(raw, &out) != nil {
		return switching{InUse: map[string]inUse{}, Lost: true}
	}
	if out.InUse == nil {
		out.InUse = map[string]inUse{}
	}

	return out
}

func (s *Store) keepSwitching(c switching) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.records, 0o700); err != nil {
		return err
	}

	return writeWhole(filepath.Join(s.records, switchingFile), raw)
}

// inUseLocked is the account of list the harness's Bots run on: the one the person chose, and the first
// where they chose none or removed it. The Bots of a removed account go on with no Console account, whose use
// costs money, until the person chooses it: the account is none where each is one. s.mu is held.
func (s *Store) inUseLocked(harness string, list []Account) inUse {
	chosen := s.switchingLocked()
	c := chosen.InUse[harness]
	if slices.ContainsFunc(list, func(a Account) bool { return a.ID == c.Account }) {
		return c
	}
	i := slices.IndexFunc(list, func(a Account) bool { return chosen.follows(harness, a) })
	c.Account = ""
	if i >= 0 {
		c.Account = list[i].ID
	}

	return c
}

// Settle has the first of the harness's accounts that was signed in to be the one in use, where the person
// chose none the place holds. An account whose login ended since stays in use: only the person has the Bots
// leave it. signedIn are the accounts that were signed in to. now is the one the person signed in to just now,
// empty for none, and is in use where no other is: signing in to a Console account chooses it then.
func (s *Store) Settle(harness string, signedIn []string, now string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return err
	}
	c := s.switchingLocked()
	if slices.ContainsFunc(list, func(a Account) bool { return a.ID == c.InUse[harness].Account }) {
		return nil
	}
	i := slices.IndexFunc(list, func(a Account) bool { return slices.Contains(signedIn, a.ID) && c.follows(harness, a) })
	if i < 0 {
		i = slices.IndexFunc(list, func(a Account) bool { return now != "" && a.ID == now })
	}
	if i < 0 {
		return nil
	}
	c.InUse[harness] = inUse{Account: list[i].ID, Left: c.InUse[harness].Left}

	return s.keepSwitching(c)
}

// InUse is the account the harness's Bots run on, but for one whose own list has it not. It is empty where
// they wait for the person to choose one.
func (s *Store) InUse(harness string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return "", err
	}

	return s.inUseLocked(harness, list).Account, nil
}

// Use has the harness's Bots run on the account and leave each other one, those that wait for a sign-in there
// too.
func (s *Store) Use(harness, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(a Account) bool { return a.ID == id })
	if i < 0 {
		return ErrNotFound
	}
	if list[i].State == StateExpired {
		return fmt.Errorf("%w: the account needs a sign-in first", ErrInvalid)
	}
	if list[i].Kind != KindSubscription {
		return fmt.Errorf("%w: a bot runs on a paid key where its own list allows it alone", ErrInvalid)
	}
	var left []string
	for _, a := range list {
		if a.ID != id {
			left = append(left, a.ID)
		}
	}
	c := s.switchingLocked()
	c.InUse[harness] = inUse{Account: id, Left: left}

	return s.keepSwitching(c)
}

// Auto reports whether a Bot goes on with the next account at a usage limit. It does not until the person
// says so.
func (s *Store) Auto() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.switchingLocked().Auto
}

// SetAuto sets Auto.
func (s *Store) SetAuto(on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.switchingLocked()
	c.Auto = on

	return s.keepSwitching(c)
}

// unleaveLocked has the account be none the Bots left. s.mu is held.
func (s *Store) unleaveLocked(harness, id string) error {
	c := s.switchingLocked()
	use := c.InUse[harness]
	i := slices.Index(use.Left, id)
	if i < 0 {
		return nil
	}
	use.Left = slices.Delete(use.Left, i, i+1)
	c.InUse[harness] = use

	return s.keepSwitching(c)
}

// Back notes that a Bot with the list wanted runs on the account though the person had the Bots leave it, as
// at a usage limit of the one in use: a refusal of its login after it holds the Bots there anew. A Bot whose
// own list keeps it from the account in use left none.
func (s *Store) Back(harness, id string, wanted []string) error {
	follows, err := s.Follows(harness, wanted)
	if err != nil || !follows {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.unleaveLocked(harness, id)
}

// Reach are the accounts a Bot may have come to: those of its own list, or all where that is empty, but for
// the ones the person had it leave.
func (s *Store) Reach(harness string, wanted []string) ([]Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return nil, err
	}
	own := s.ownLocked(harness, list, wanted)
	left := s.inUseLocked(harness, list).leftBy(own)

	return slices.DeleteFunc(own, func(a Account) bool { return slices.Contains(left, a.ID) }), nil
}

// leftBy are the accounts the person had a Bot leave that has the accounts own: Left where one of those is
// in use, and none where the Bot's own list keeps it from the account in use, so that no switch moved it.
func (u inUse) leftBy(own []Account) []string {
	if !slices.ContainsFunc(own, func(a Account) bool { return a.ID == u.Account }) {
		return nil
	}

	return u.Left
}

// Follows reports whether a Bot runs on the account in use: its own list is empty or has it.
func (s *Store) Follows(harness string, wanted []string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLocked(harness)
	if err != nil {
		return false, err
	}
	use := s.inUseLocked(harness, list).Account
	own := s.ownLocked(harness, list, wanted)

	return len(own) == 0 || slices.ContainsFunc(own, func(a Account) bool { return a.ID == use }), nil
}
