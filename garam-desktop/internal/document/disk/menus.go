package disk

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// Menus keeps, on this PC, how the menu of the person's own Cowork
// stands (ADR-0439 decision 10). An organization's is in the person's
// preferences on its server.
type Menus struct {
	path string
	mu   sync.Mutex
}

// MenusPath is the file the menu is kept in: cowork-menu.json beside
// the hub's database, whose path is hubPath.
func MenusPath(hubPath string) string {
	return filepath.Join(filepath.Dir(hubPath), "cowork-menu.json")
}

// OpenMenus returns the menu kept at path, a file made at the first
// change.
func OpenMenus(path string) *Menus { return &Menus{path: path} }

func (m *Menus) read() (document.CoworkMenu, error) {
	out := document.CoworkMenu{}
	data, err := os.ReadFile(m.path)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, errorx.Wrap(err, "read the menu")
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, errorx.Wrap(err, "read the menu")
	}
	return out, nil
}

// Menu answers the menu as it stands.
func (m *Menus) Menu(_ context.Context) (document.CoworkMenu, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.read()
}

// ChangeMenu applies p and answers the menu as it then stands.
func (m *Menus) ChangeMenu(_ context.Context, p document.CoworkMenuPatch) (document.CoworkMenu, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now, err := m.read()
	if err != nil {
		return now, err
	}
	next := now.Apply(p)
	data, err := json.Marshal(next)
	if err != nil {
		return now, errorx.Wrap(err, "keep the menu")
	}
	return next, atomic(m.path, data)
}
