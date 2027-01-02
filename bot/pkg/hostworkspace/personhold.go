package hostworkspace

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// A person who holds the Bot's browser and puts an input to it opens GitHub in it whatever the turn is
// (interface 12's MSG-20): what they open is theirs, and no task's. The turn folder says while they do, to the
// browser's proxy alone.

// personFile is the file of a turn folder that says a person holds the Bot's browser.
const personFile = "person.json"

// personHold is one hold of the browser: a name of its own, and when it ends unless renewed.
type personHold struct {
	Hold  string    `json:"hold"`
	Until time.Time `json:"until"`
}

// A hold with more than keptLeft still to run is not written again, and one that says it runs longer than
// longestHold from now is no hold: the clock was turned back since it was written.
const (
	keptLeft    = 45 * time.Second
	longestHold = 2 * time.Minute
)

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
	hold, held := readHold(dir)
	if held && min(time.Until(hold.Until), time.Until(until)) > keptLeft {
		return nil
	}
	if !held {
		hold.Hold = rand.Text()
	}
	raw, err := json.Marshal(personHold{Hold: hold.Hold, Until: until})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	return writeRenamed(path, raw)
}

// writeRenamed puts data at path, whole, and does not wait for the disk: a hold does not outlive the machine.
func writeRenamed(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, err = file.Write(data)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}

	return os.Rename(file.Name(), path)
}

// readHold is the hold a person has now by the turn folder dir, and whether they have one that can be read.
func readHold(dir string) (personHold, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, personFile))
	if err != nil {
		return personHold{}, false
	}
	var hold personHold
	if json.Unmarshal(raw, &hold) != nil {
		return personHold{}, false
	}
	left := time.Until(hold.Until)
	if left <= 0 || left > longestHold {
		return personHold{}, false
	}

	return hold, true
}

// heldByPerson is the name of the hold a person has now, empty where they have none.
func heldByPerson(dir string) string {
	hold, _ := readHold(dir)

	return hold.Hold
}

// ShowBrowser lets the Bot be shown what a page of host shows in its browser, whose turn folder dir is. A page
// of GitHub's is shown as a connection to GitHub is let through: once it is kept that the task reached GitHub,
// and not to a task that is kept from it, however the page came to be there.
func ShowBrowser(dir, host string) error {
	if dir == "" || !toGitHub(host) {
		return nil
	}
	driven, _, err := drivenBy(dir)
	if err != nil {
		return err
	}
	// What a chat's turn left drawn is judged by no other turn until that one drives the browser.
	if driven == "" {
		return fmt.Errorf("%w: the turn that drove the browser is over", errRefused)
	}
	_, err = enterTurn(driven)

	return err
}
