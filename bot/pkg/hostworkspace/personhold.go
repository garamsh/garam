package hostworkspace

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// A person who holds the Bot's browser opens GitHub in it whatever the turn is (interface 12's MSG-20): what
// they open is theirs, and no task's. The turn folder says while they do, to the browser's proxy alone.

// personFile is the file of a turn folder that says a person holds the Bot's browser.
const personFile = "person.json"

// personHold is one hold of the browser: a name of its own, and when it ends unless renewed.
type personHold struct {
	Hold  string    `json:"hold"`
	Until time.Time `json:"until"`
}

// HoldForPerson keeps in the turn folder dir that a person holds the Bot's browser until until, and with a zero
// until that they hold it no more. A hold that is renewed before it ends keeps the connections opened in it.
func HoldForPerson(dir string, until time.Time) error {
	if dir == "" {
		return nil
	}
	path := filepath.Join(dir, personFile)
	if until.IsZero() {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}

		return nil
	}
	name := heldByPerson(dir)
	if name == "" {
		name = rand.Text()
	}
	raw, err := json.Marshal(personHold{Hold: name, Until: until})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	return writeSynced(path, raw)
}

// heldByPerson is the name of the hold a person has now by the turn folder dir, empty where they have none or
// it cannot be read.
func heldByPerson(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, personFile))
	if err != nil {
		return ""
	}
	var hold personHold
	if json.Unmarshal(raw, &hold) != nil || !time.Now().Before(hold.Until) {
		return ""
	}

	return hold.Hold
}

// ShowBrowser lets the Bot be shown what a page of host shows in its browser, whose turn folder dir is. A page
// of GitHub's is shown as a connection to GitHub is let through: once it is kept that the task reached GitHub,
// and not to a task that is kept from it, however the page came to be there.
func ShowBrowser(dir, host string) error {
	if dir == "" || !toGitHub(host) {
		return nil
	}
	_, err := enterTurn(dir)

	return err
}
