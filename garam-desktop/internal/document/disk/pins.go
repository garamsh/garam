package disk

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/garamsh/garam/lib/errorx"
)

// Pins keeps, on this PC, the nodes each space's Cowork pins on top of
// its tree (ADR-0291): one JSON file of node IDs by space, the person's
// own space under the empty name. An organization's pins are this PC's
// until the platform keeps them.
type Pins struct {
	path string
	mu   sync.Mutex
}

// PinsPath is the file the pins are kept in: cowork-pins.json beside the
// hub's database, whose path is hubPath.
func PinsPath(hubPath string) string {
	return filepath.Join(filepath.Dir(hubPath), "cowork-pins.json")
}

// OpenPins returns the pins kept at path, a file made at the first pin.
func OpenPins(path string) *Pins { return &Pins{path: path} }

func (p *Pins) read() (map[string][]string, error) {
	data, err := os.ReadFile(p.path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string][]string{}, nil
	}
	if err != nil {
		return nil, errorx.Wrap(err, "read the pins")
	}
	all := map[string][]string{}
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, errorx.Wrap(err, "read the pins")
	}
	return all, nil
}

func (p *Pins) write(all map[string][]string) error {
	data, err := json.Marshal(all)
	if err != nil {
		return errorx.Wrap(err, "keep the pins")
	}
	return atomic(p.path, data)
}

// Pinned answers the nodes space pins, the first pinned first.
func (p *Pins) Pinned(_ context.Context, space string) ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	all, err := p.read()
	if err != nil {
		return nil, err
	}
	return append([]string{}, all[space]...), nil
}

// Pin pins node in space, last; a pinned node stays where it is.
func (p *Pins) Pin(_ context.Context, space, node string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	all, err := p.read()
	if err != nil {
		return err
	}
	if slices.Contains(all[space], node) {
		return nil
	}
	all[space] = append(all[space], node)
	return p.write(all)
}

// Unpin takes node off space's pins.
func (p *Pins) Unpin(_ context.Context, space, node string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	all, err := p.read()
	if err != nil {
		return err
	}
	kept := slices.DeleteFunc(slices.Clone(all[space]), func(id string) bool { return id == node })
	if len(kept) == len(all[space]) {
		return nil
	}
	if len(kept) == 0 {
		delete(all, space)
	} else {
		all[space] = kept
	}
	return p.write(all)
}

// atomic writes data to path through a file beside it, so a reader
// finds the old file or the new one and never a part.
func atomic(path string, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return errorx.Wrap(err, "write a Cowork file")
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return errors.Join(errorx.Wrap(err, "write a Cowork file"), tmp.Close())
	}
	if err := tmp.Chmod(0o600); err != nil {
		return errors.Join(errorx.Wrap(err, "write a Cowork file"), tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return errorx.Wrap(err, "write a Cowork file")
	}
	return errorx.Wrap(os.Rename(tmp.Name(), path), "write a Cowork file")
}
