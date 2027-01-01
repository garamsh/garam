package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// stateFile is the file of the state directory the place is kept in.
const stateFile = "state.json"

// StateForm is the number of the form the daemon keeps its state in, stateFile and the message records, and
// OldestStateReader the oldest form whose daemon still reads it (garam ADR-0395). A member that is added is no
// new form, since a reader passes over what it does not know. A form changes over two releases: the first
// reads both and writes the old one.
const (
	StateForm         = 1
	OldestStateReader = 1
)

// kept is what DMN-4 keeps across a restart: the place's id (PLACE-1), the objects and bindings of
// origin api, and the stop flags. It holds no registration and no key (REG-6, CRED-3), and interface
// 1 names a secret only by reference (SEC-1), so it holds no secret value.
type kept struct {
	PlaceID string       `json:"placeId"`
	Objects []keptObject `json:"objects"`
	Stopped []string     `json:"stopped"`
	// Stopping holds, for each of Stopped whose stop is pending, the message of the task it waits for. A
	// daemon that does not know it completes the stop.
	Stopping map[string]string  `json:"stopping,omitempty"`
	Bindings []v1alpha1.Binding `json:"bindings"`
	// BotUIDs is the identity of each Bot by its name, which names its workspaces.
	BotUIDs map[string]string `json:"botUids,omitempty"`
	// ConfinedBots names those of BotUIDs that are confined, in name order. A place kept before it was
	// written had none.
	ConfinedBots []string `json:"confinedBots,omitempty"`
	// WorksFor is, by the name of each Bot that works for another, that other's identity.
	WorksFor map[string]string `json:"worksFor,omitempty"`
	// Isolation is what was last said of the isolation of those of BotUIDs that ran without it.
	Isolation map[string]saidIsolation `json:"isolation,omitempty"`
	// DeveloperMode was written by an earlier release's daemon in developer mode, which is how this one
	// knows that it ended. None is written.
	DeveloperMode bool `json:"developerMode,omitempty"`
	// Tools are the tool lists of each Bot's controller-mode entries (TOOLS-4).
	Tools map[string]map[string]v1alpha1.ToolList `json:"tools,omitempty"`
	// Homes are, by kind and name, what the old form of an object has no place for (garam ADR-0442).
	Homes map[string]keptHome `json:"homes,omitempty"`
}

// keptObject is one object of origin api: its file form as it was written, which is admitted again
// at the next start, and its generation (DMN-1).
type keptObject struct {
	Source     []byte `json:"source"`
	Generation int64  `json:"generation"`
}

// load reads what the state directory keeps, creating the directory where it is missing. It refuses
// a directory another account may read or that is not the daemon's own (DMN-4).
func (s *service) load() (kept, error) {
	dir := s.opts.StateDir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return kept{}, fmt.Errorf("make the state directory: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return kept{}, fmt.Errorf("read the state directory: %w", err)
	}
	if !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return kept{}, fmt.Errorf("the state directory %s has mode %v: only the daemon's account may read it", dir, info.Mode().Perm())
	}
	if !ownedByDaemon(info) {
		return kept{}, fmt.Errorf("the state directory %s is not the daemon's account's", dir)
	}
	data, err := os.ReadFile(filepath.Join(dir, stateFile))
	if errors.Is(err, fs.ErrNotExist) {
		return kept{}, nil
	}
	if err != nil {
		return kept{}, fmt.Errorf("read the kept place: %w", err)
	}
	var k kept
	if err := json.Unmarshal(data, &k); err != nil {
		return kept{}, fmt.Errorf("read the kept place %s: %w", filepath.Join(dir, stateFile), err)
	}
	return k, nil
}

// saveLocked writes what DMN-4 keeps to the state directory, whole or not at all. s.mu is held.
func (s *service) saveLocked() error {
	k := kept{PlaceID: s.placeID, Objects: []keptObject{}, Stopped: slices.Sorted(maps.Keys(s.stops)), Bindings: []v1alpha1.Binding{}}
	for name, to := range s.stops {
		if message := s.awaited[name]; to == stopPending && message != "" {
			if k.Stopping == nil {
				k.Stopping = map[string]string{}
			}
			k.Stopping[name] = message
		}
	}
	written := map[string][]byte{}
	for _, key := range slices.Sorted(maps.Keys(s.objects)) {
		if o := s.objects[key]; o.origin == v1alpha1.OriginAPI {
			source, err := oldForm(o)
			if err != nil {
				return fmt.Errorf("%w: %v", ErrNotKept, err)
			}
			if !bytes.Equal(source, o.source) {
				written[key] = o.source
			}
			k.Objects = append(k.Objects, keptObject{Source: source, Generation: o.value.GetGeneration()})
		}
	}
	k.Homes = s.keptHomesLocked(written)
	for _, name := range slices.Sorted(maps.Keys(s.bindings)) {
		if b := s.bindings[name]; b.Origin == v1alpha1.OriginAPI {
			b.Origin, b.Revision = "", ""
			k.Bindings = append(k.Bindings, b)
		}
	}
	for name, uid := range s.botUIDs {
		if _, ok := s.objects[v1alpha1.KindBot+"/"+name]; ok || s.withheld[name] || s.unread {
			if k.BotUIDs == nil {
				k.BotUIDs = map[string]string{}
			}
			k.BotUIDs[name] = uid
			if said, ok := s.said[name]; ok {
				if k.Isolation == nil {
					k.Isolation = map[string]saidIsolation{}
				}
				k.Isolation[name] = said
			}
			if s.botConfined[name] {
				k.ConfinedBots = append(k.ConfinedBots, name)
			}
		}
	}
	slices.Sort(k.ConfinedBots)
	for name, uid := range s.worksFor {
		if _, ok := s.objects[v1alpha1.KindBot+"/"+name]; ok || s.withheld[name] || s.unread {
			if k.WorksFor == nil {
				k.WorksFor = map[string]string{}
			}
			k.WorksFor[name] = uid
		}
	}
	k.Tools = s.keptToolsLocked()
	data, err := json.Marshal(k)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	if err := writeAtomic(s.opts.StateDir, stateFile, data); err != nil {
		return fmt.Errorf("%w: %v", ErrNotKept, err)
	}
	s.saidUnkept = false
	return nil
}

// keptHomesLocked is the homes of the Bots the place still holds, with written beside the objects whose
// old form is not what was written. s.mu is held.
func (s *service) keptHomesLocked(written map[string][]byte) map[string]keptHome {
	homes := map[string]keptHome{}
	for key, home := range s.homes {
		name := strings.TrimPrefix(key, v1alpha1.KindBot+"/")
		if _, ok := s.objects[key]; ok || s.withheld[name] || s.unread {
			homes[key] = keptHome{Attachments: home.Attachments}
		}
	}
	for key, source := range written {
		home := homes[key]
		home.Written = source
		homes[key] = home
	}

	return homes
}

// writeAtomic replaces dir's file name with data, mode 0600, so that a crash leaves the old file or
// the new one whole.
func writeAtomic(dir, name string, data []byte) error {
	temp, err := os.CreateTemp(dir, "."+name+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), filepath.Join(dir, name)); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	return d.Sync()
}

// restoreBindingsLocked places the kept bindings of origin api. A binding a file of the bindings
// directory names keeps the file's (BIND-3). It reports whether it dropped one. s.mu is held.
func (s *service) restoreBindingsLocked(bindings []v1alpha1.Binding) bool {
	dropped := false
	for _, b := range bindings {
		if err := checkBinding(b); err != nil {
			s.log.Warn("a kept binding fails BIND-1 and is dropped", "binding", b.Name, "error", err)
			dropped = true
			continue
		}
		if _, present := s.bindings[b.Name]; present {
			s.log.Warn("a binding file takes the place of a kept binding", "binding", b.Name)
			dropped = true
			continue
		}
		b.Origin = v1alpha1.OriginAPI
		s.recordBinding(b)
	}
	return dropped
}

// restoreObjectsLocked admits the kept objects of origin api again, with their generations. An object
// a declaration file names keeps the file's (OBJ-6). It reports whether it dropped one. s.mu is held.
func (s *service) restoreObjectsLocked(objects []keptObject) bool {
	dropped := false
	for _, k := range objects {
		o, err := s.admit(k.Source)
		if err == nil {
			// The object as it was written, which its old form holds less of.
			if written := s.homes[o.key()].Written; written != nil {
				if whole, wholeErr := s.admitWrittenLocked(o, written); wholeErr == nil && whole.key() == o.key() {
					o = whole
				} else {
					s.log.Warn("an object is read in its old form, since what was written fails admission", "object", o.key(), "error", wholeErr)
				}
			}
		}
		if err != nil {
			s.log.Warn("a kept object fails admission and is dropped", "error", err)
			dropped = true
			continue
		}
		if _, present := s.objects[o.key()]; present {
			s.log.Warn("a declaration file's object takes the place of a kept object", "object", o.key())
			dropped = true
			continue
		}
		o.origin = v1alpha1.OriginAPI
		o.value.SetGeneration(k.Generation)
		s.objects[o.key()] = o
		if o.kind == v1alpha1.KindBot {
			delete(s.withheld, o.name)
		}
		s.writeStatus(o)
	}
	return dropped
}

// restoreStoppedLocked sets the kept stop flags of the Bots the place holds, and has each stop that was pending
// on the task of a message of stopping wait for it still (STOP-10). It reports whether what is kept changes
// with it. s.mu is held.
func (s *service) restoreStoppedLocked(names []string, stopping map[string]string) bool {
	dropped := false
	for _, name := range names {
		o, ok := s.objects[v1alpha1.KindBot+"/"+name]
		if !ok && !s.unread && !s.withheld[name] {
			dropped = true
			continue
		}
		s.stops[name], s.awaited[name] = stopPending, stopping[name]
		if !s.stopWaitsLocked(name) {
			dropped = dropped || stopping[name] != ""
			s.stops[name] = stopDone
			delete(s.awaited, name)
		}
		if ok {
			s.writeStatus(o)
		}
	}
	return dropped
}
