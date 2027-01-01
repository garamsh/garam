package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
)

// scanned is what the last scan of each directory read, by file name. A nil map has the next scan
// admit every file again, read the same or not.
type scanned struct {
	declarations map[string][]byte
	bindings     map[string][]byte
}

func (s *service) Rescan() {
	s.mu.Lock()
	defer s.mu.Unlock()
	dropped := s.scanBindingsLocked()
	dropped = s.scanDeclarationsLocked() || dropped
	dropped = s.settleSidesLocked() || dropped
	dropped = s.holdHomesLocked() || dropped
	if dropped {
		if err := s.saveLocked(); err != nil {
			s.log.Error("keep the place after a scan of its directories", "error", err)
		}
	}
}

// readDir reads the regular files of dir that match, by name, following links. A missing or unnamed
// directory holds none.
func readDir(dir string, match func(name string) bool) (map[string][]byte, error) {
	files := map[string][]byte{}
	if dir == "" {
		return files, nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return files, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || !match(name) {
			continue
		}
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		files[name] = data
	}
	return files, nil
}

func isDeclarationFile(name string) bool {
	return slices.Contains([]string{".yaml", ".yml", ".json"}, filepath.Ext(name))
}

func isBindingFile(name string) bool { return filepath.Ext(name) == ".json" }

// scanDeclarationsLocked makes the objects of origin file those of the declarations directory: each
// file one object, admitted as OBJ-3 admits a write (DMN-5). A file that fails is left out and logged
// by name, and of two files naming one object the first by name is kept. A file's object takes the
// place of an API's (OBJ-6). It reports whether it dropped what DMN-4 keeps. s.mu is held.
func (s *service) scanDeclarationsLocked() bool {
	files, err := readDir(s.opts.DeclarationsDir, isDeclarationFile)
	s.unread = err != nil
	if err != nil {
		s.log.Error("read the declarations directory", "dir", s.opts.DeclarationsDir, "error", err)
		return false
	}
	if s.scanned.declarations != nil && maps.EqualFunc(files, s.scanned.declarations, bytes.Equal) {
		return false
	}
	s.scanned.declarations = files
	desired, from, failed := map[string]*object{}, map[string]string{}, map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		o, err := s.admit(files[name])
		if err == nil && worksForAnother(o) {
			err = errWorksForInFile
		}
		if err != nil {
			s.log.Warn("a declaration file fails admission and is left out", "file", name, "error", err)
			failed[name] = true
			continue
		}
		if earlier, ok := from[o.key()]; ok {
			s.log.Warn("a declaration file names an object an earlier file names, and is left out",
				"file", name, "object", o.key(), "earlier", earlier)
			continue
		}
		o.origin, o.file = v1alpha1.OriginFile, name
		desired[o.key()], from[o.key()] = o, name
	}
	dropped := false
	withheld := s.withheld
	s.withheld = map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(desired)) {
		o, old := desired[key], s.objects[key]
		if old != nil {
			old.file = o.file
		}
		if old != nil && old.origin == v1alpha1.OriginFile && bytes.Equal(old.source, o.source) {
			continue
		}
		if old != nil {
			if err := manifest.CheckChange(old.value, o.value); err != nil {
				s.log.Warn("a declaration file asks for a change that is not made, and its object stays as it was", "file", from[key], "object", key, "error", err)
				continue
			}
		}
		if old == nil {
			if err := s.madeOtherwiseLocked(o); err != nil {
				s.log.Warn("a declaration file's object is left out", "file", from[key], "object", key, "error", err)
				s.withheld[o.name] = true
				continue
			}
		}
		if old != nil && old.origin == v1alpha1.OriginAPI {
			s.log.Warn("a declaration file's object takes the place of the API's", "file", from[key], "object", key)
			dropped = true
		}
		s.put(o, old)
		s.writeStatus(o)
		s.followPauseLocked(old, o)
	}
	for _, key := range slices.Sorted(maps.Keys(s.objects)) {
		if o := s.objects[key]; o.origin == v1alpha1.OriginFile && desired[key] == nil {
			unread := o.kind == v1alpha1.KindBot && failed[o.file]
			if unread {
				// Its file is there and cannot be read as it, so the Bot only stops.
				s.endWorkLocked(o.name)
				s.withheld[o.name], dropped = true, true
			}
			delete(s.objects, key)
			if o.kind == v1alpha1.KindBot && !unread {
				_, stopped := s.stops[o.name]
				dropped = dropped || stopped
				s.forgetLocked(o.name)
			}
			s.changed(v1alpha1.ChangeObject, key)
		}
	}
	for name := range s.botUIDs {
		switch {
		case s.withheld[name] || s.objects[v1alpha1.KindBot+"/"+name] != nil:
		case len(failed) > 0:
			// No object tells which file declared it, as after a start, so one that failed may.
			s.withheld[name] = true
		case withheld[name]:
			s.forgetLocked(name)
			dropped = true
		}
	}
	return dropped
}

// scanBindingsLocked makes the bindings of origin file those of the bindings directory, one JSON
// binding per file, as scanDeclarationsLocked does the objects. A file's binding takes the place of an
// API's (BIND-3). It reports whether it dropped what DMN-4 keeps. s.mu is held.
func (s *service) scanBindingsLocked() bool {
	files, err := readDir(s.opts.BindingsDir, isBindingFile)
	if err != nil {
		s.log.Error("read the bindings directory", "dir", s.opts.BindingsDir, "error", err)
		return false
	}
	if s.scanned.bindings != nil && maps.EqualFunc(files, s.scanned.bindings, bytes.Equal) {
		return false
	}
	s.scanned.bindings = files
	desired, from := map[string]v1alpha1.Binding{}, map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		var b v1alpha1.Binding
		if err := json.Unmarshal(files[name], &b); err != nil {
			s.log.Warn("a binding file is not JSON and is left out", "file", name, "error", err)
			continue
		}
		if err := checkBinding(b); err != nil {
			s.log.Warn("a binding file fails BIND-1 and is left out", "file", name, "error", err)
			continue
		}
		if earlier, ok := from[b.Name]; ok {
			s.log.Warn("a binding file names a binding an earlier file names, and is left out",
				"file", name, "binding", b.Name, "earlier", earlier)
			continue
		}
		b.Origin, b.Revision = v1alpha1.OriginFile, ""
		desired[b.Name], from[b.Name] = b, name
	}
	dropped := false
	for _, name := range slices.Sorted(maps.Keys(desired)) {
		b := desired[name]
		old, present := s.bindings[name]
		if present && old.Origin == v1alpha1.OriginFile {
			old.Revision = ""
			if reflect.DeepEqual(old, b) {
				continue
			}
		}
		if present && old.Origin == v1alpha1.OriginAPI {
			s.log.Warn("a binding file's binding takes the place of the API's", "file", from[name], "binding", name)
			dropped = true
		}
		s.recordBinding(b)
	}
	for _, name := range slices.Sorted(maps.Keys(s.bindings)) {
		if _, ok := desired[name]; !ok && s.bindings[name].Origin == v1alpha1.OriginFile {
			delete(s.bindings, name)
			s.changed(v1alpha1.ChangeBinding, name)
			s.scanned.declarations = nil
		}
	}
	return dropped
}
