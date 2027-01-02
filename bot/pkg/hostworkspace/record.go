package hostworkspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// recordFile is a workspace's record in its folder.
const recordFile = "workspace.json"

// record is what the provider keeps of a workspace: its spec as created and whether it is to run.
// The spec's Env is kept as given, since the workspace starts with it again; the file is the
// account's alone, and a read answers each value redacted (LIFE-2).
type record struct {
	Spec    v1alpha1.Spec `json:"spec"`
	Running bool          `json:"running"`
	// Generation is another after each start and each copy that reached
	// the folder (Provider.DeleteChecked).
	Generation Generation `json:"generation,omitempty"`
	// Unmade is a worker a clone was made for before it was created.
	Unmade bool `json:"unmade,omitempty"`
}

// load reads a workspace's record, ErrNotFound when it has none.
func (c Config) load(name v1alpha1.Name) (record, error) {
	var rec record
	raw, err := os.ReadFile(filepath.Join(c.dir(name), recordFile))
	if errors.Is(err, fs.ErrNotExist) {
		return rec, fmt.Errorf("%w: workspace %s", v1alpha1.ErrNotFound, name)
	}
	if err != nil {
		return rec, err
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		return rec, fmt.Errorf("workspace %s: its record: %w", name, err)
	}

	return rec, nil
}

// save replaces a workspace's record whole: written beside it, then renamed over it.
func (c Config) save(name v1alpha1.Name, rec record) error {
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	path := filepath.Join(c.dir(name), recordFile)
	tmp := path + ".new"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}

	return os.Rename(tmp, path)
}

// names lists the workspaces recorded in the place, in order.
func (c Config) names() ([]v1alpha1.Name, error) {
	entries, err := os.ReadDir(c.placeDir())
	if err != nil {
		return nil, err
	}
	names := make([]v1alpha1.Name, 0, len(entries))
	for _, e := range entries {
		name, err := v1alpha1.ParseName(e.Name())
		if err != nil || !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(c.dir(name), recordFile)); err == nil {
			names = append(names, name)
		}
	}

	return names, nil
}

// redacted is spec as a read answers it: every Env value Redacted (LIFE-2).
func redacted(spec v1alpha1.Spec) v1alpha1.Spec {
	if spec.Env != nil {
		env := make(map[string]string, len(spec.Env))
		for k := range spec.Env {
			env[k] = v1alpha1.Redacted
		}
		spec.Env = env
	}

	return spec
}
