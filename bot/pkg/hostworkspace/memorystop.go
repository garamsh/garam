package hostworkspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// memoryStopsFile is where a workspace's runner keeps what it saw ended for
// memory, in the workspace's folder and outside its sandbox.
const memoryStopsFile = "memory-stops.json"

// maxMemoryStops is how many of them are kept, the newest.
const maxMemoryStops = 64

// The kinds of a MemoryStop (garam ADR-0469 decision 17).
const (
	// MemoryStopCommand is a command ended for memory, its conversation
	// going on.
	MemoryStopCommand = "command"
	// MemoryStopTurn is a process of the conversation's ended for memory,
	// which a turn does not outlive where it is the engine.
	MemoryStopTurn = "turn"
)

// MemoryStop is something of a workspace that the kernel ended for memory.
type MemoryStop struct {
	At   time.Time `json:"at"`
	Kind string    `json:"kind"`
}

// emptyCommandTmp makes the folder of commands' temporary files in data
// anew: what a sandbox that ended left there goes as the next one starts.
// Nothing of the sandbox runs then, and a link it left in the folder's place
// is removed and not followed.
func emptyCommandTmp(data string) error {
	dir := filepath.Join(data, filepath.Base(guest.CommandTmp))
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("empty the commands' temporary files: %w", err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return fmt.Errorf("the commands' temporary files: %w", err)
	}

	return nil
}

// MemoryStops are what the runner of the workspace name saw ended for
// memory, oldest first, as far back as it keeps them.
func (p *Provider) MemoryStops(name v1alpha1.Name) ([]MemoryStop, error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return nil, err
	}

	return readMemoryStops(filepath.Join(p.cfg.dir(name), memoryStopsFile))
}

func readMemoryStops(path string) ([]MemoryStop, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var stops []MemoryStop
	if err := json.Unmarshal(raw, &stops); err != nil {
		return nil, fmt.Errorf("what was ended for memory: %w", err)
	}

	return stops, nil
}

// keepMemoryStop adds stop to those kept at path. A file that cannot be read
// is begun anew.
func keepMemoryStop(path string, stop MemoryStop) error {
	stops, _ := readMemoryStops(path)
	stops = append(stops, stop)
	raw, err := json.Marshal(stops[max(0, len(stops)-maxMemoryStops):])
	if err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}

	return os.Rename(tmp, path)
}
