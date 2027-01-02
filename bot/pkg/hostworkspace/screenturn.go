package hostworkspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// A Bot and its chats have one browser, whose turn folder is the Bot's. While a chat's turn holds it, its
// connections to GitHub and what it shows of GitHub go by that chat's turn (interface 12's SCREEN-13).

// screenFile is the file of a turn folder that says which chat's turn drives the Bot's browser.
const screenFile = "screen.json"

// screenTurn is a chat's turn at the browser: its turn folder and its task.
type screenTurn struct {
	Turns string `json:"turns"`
	Task  string `json:"task"`
}

// DriveBrowser has the browser of the turn folder dir go by the turn of task in the turn folder of the Bot that
// drives it, which is dir itself for the Bot the browser is of.
func DriveBrowser(dir, driver, task string) error {
	if dir == "" {
		return nil
	}
	path := filepath.Join(dir, screenFile)
	if driver == dir {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}

		return nil
	}
	if driver == "" {
		return errors.New("hostworkspace: a browser is driven by a Bot with an identity")
	}
	raw, err := json.Marshal(screenTurn{Turns: driver, Task: task})
	if err != nil {
		return err
	}
	if held, err := readScreen(dir); err == nil && bytes.Equal(held, raw) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	return writeRenamed(path, raw)
}

// readScreen is the screen file of dir as it reads now, nil where there is none.
func readScreen(dir string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, screenFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	return raw, err
}

// drivenBy is the turn folder that the browser of dir goes by now, and the screen file that says so: a chat's
// while the task it drove the browser for runs, dir where no chat drove it, and empty where the chat's turn that
// drove it is over.
func drivenBy(dir string) (string, []byte, error) {
	screen, err := readScreen(dir)
	if err != nil {
		return "", nil, fmt.Errorf("%w: whose turn drives the browser cannot be read: %w", errRefused, err)
	}
	if screen == nil {
		return dir, nil, nil
	}
	var driver screenTurn
	if err := json.Unmarshal(screen, &driver); err != nil {
		return "", nil, fmt.Errorf("%w: whose turn drives the browser cannot be read: %w", errRefused, err)
	}
	raw, err := readTurn(driver.Turns)
	if err != nil {
		return "", nil, fmt.Errorf("%w: the task's turn cannot be read: %w", errRefused, err)
	}
	var turn botTurn
	if raw != nil {
		if err := json.Unmarshal(raw, &turn); err != nil {
			return "", nil, fmt.Errorf("%w: the task's turn cannot be read: %w", errRefused, err)
		}
		if turn.Ended || turn.Task != driver.Task {
			return "", screen, nil
		}
	}

	// With no turn at all, entering it lets nothing through.
	return driver.Turns, screen, nil
}
