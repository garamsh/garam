package guest

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// setAside moves everything of the account's folder but its login file into the folder beside it. A
// run that was cut short left the rest where it was, so the next one goes on with it.
func setAside(req SetAsideRequest) (struct{}, error) {
	return struct{}{}, inFolder(req.Path, func(root folder) error {
		if err := root.realFolders([]string{req.Folder, req.Aside}); err != nil {
			return err
		}
		names, err := root.entries(req.Folder)
		if err != nil {
			return err
		}
		for _, name := range names {
			from, to := filepath.Join(req.Folder, name), filepath.Join(req.Aside, name)
			info, err := root.Lstat(from)
			switch {
			case err != nil:
				return err
			case name == req.File && info.Mode().IsRegular():
				continue
			case info.IsDir():
				// A folder its owner cannot write in is not moved to another.
				if err := root.open(from, info); err != nil {
					return err
				}
			}
			if _, err := root.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
				return errors.Join(fmt.Errorf("%s is set aside already", name), err)
			}
			if err := root.Rename(from, to); err != nil {
				return err
			}
		}

		return nil
	})
}

// records answers the runs' records of an engine's folder whose working folder is the request's Root
// or below it. It opens no link, and reads a file no further than where it says its working folder.
func records(req RecordsRequest) (RecordsAnswer, error) {
	answer := RecordsAnswer{Records: []Record{}}
	err := readFolder(req.Path, func(root folder) error {
		var err error
		answer.Records, err = recordsIn(root, req.Kind, req.Root, &answer.Unread)
		return err
	})

	return answer, err
}

// recordsIn are the records of the kind in the engine's folder root, and counts in unread what its
// owner may not read there: one such record keeps no other from being found.
func recordsIn(root folder, kind, workRoot string, unread *int) ([]Record, error) {
	switch kind {
	case RecordsByFolder:
		return folderRecords(root, workRoot, unread)
	case RecordsByFile:
		return fileRecords(root, workRoot, unread)
	default:
		return nil, fmt.Errorf("no kind of records %q", kind)
	}
}

// skipped counts an error of access in unread and answers nil for it, and any other error as it is.
func skipped(err error, unread *int) error {
	if errors.Is(err, fs.ErrPermission) {
		*unread++
		return nil
	}

	return err
}

func folderRecords(root folder, workRoot string, unread *int) ([]Record, error) {
	const projects = "projects"
	found := []Record{}
	if info, err := root.Lstat(projects); err != nil || !info.IsDir() {
		return found, ignoreMissing(err)
	}
	names, err := root.entries(projects)
	if err != nil {
		return found, skipped(err, unread)
	}
	of := FolderName(workRoot)
	for _, name := range names {
		path := filepath.Join(projects, name)
		info, err := root.Lstat(path)
		if err != nil {
			if err := skipped(err, unread); err != nil {
				return nil, err
			}
			continue
		}
		if !info.IsDir() || name != of && !strings.HasPrefix(name, of+"-") {
			continue
		}
		files, err := root.entries(path)
		if err != nil {
			if err := skipped(err, unread); err != nil {
				return nil, err
			}
			continue
		}
		if elsewhere, err := ranElsewhere(root, path, files, workRoot); err != nil {
			return nil, err
		} else if elsewhere {
			continue
		}
		notes, err := holdsFiles(root, filepath.Join(path, notesFolder))
		if err != nil {
			return nil, err
		}
		found = append(found, Record{Path: path, Workdir: name, Notes: notes})
	}

	return found, nil
}

// ranElsewhere reports whether one of the runs recorded in the folder path, whose entries are names,
// says a working folder that is not workRoot nor below it: /workspace-notes has the name of
// /workspace/notes. A folder where no run says one is told by its name alone.
func ranElsewhere(root folder, path string, names []string, workRoot string) (bool, error) {
	for _, name := range names {
		file := filepath.Join(path, name)
		info, err := root.Lstat(file)
		if err != nil || !info.Mode().IsRegular() || filepath.Ext(name) != ".jsonl" {
			continue
		}
		workdir, err := runWorkdir(root, file)
		// One that cannot be read is counted where it is copied.
		if err != nil && !errors.Is(err, fs.ErrPermission) {
			return false, err
		}
		if workdir != "" && !within(workdir, workRoot) {
			return true, nil
		}
	}

	return false, nil
}

// runWorkdir is the working folder a run recorded by folder began in: the first its lines say, empty
// where none does.
func runWorkdir(root folder, path string) (string, error) {
	file, err := root.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	lines := bufio.NewReader(io.LimitReader(file, maxFirstLine))
	for {
		line, err := lines.ReadBytes('\n')
		var said struct {
			Cwd string `json:"cwd"`
		}
		if json.Unmarshal(line, &said) == nil && said.Cwd != "" {
			return filepath.Clean(said.Cwd), nil
		}
		if errors.Is(err, io.EOF) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
	}
}

// within reports whether the clean path dir is root or below it.
func within(dir, root string) bool {
	return dir == root || strings.HasPrefix(dir, root+"/")
}

// holdsFiles reports whether the folder at path is one and holds a file at any depth, or something
// that cannot be read.
func holdsFiles(root folder, path string) (bool, error) {
	found, unread := false, 0
	err := walk(root, path, &unread, func(string, fs.DirEntry) error {
		found = true
		return fs.SkipAll
	})

	return found || unread > 0, err
}

func fileRecords(root folder, workRoot string, unread *int) ([]Record, error) {
	found := []Record{}
	err := walk(root, "sessions", unread, func(path string, entry fs.DirEntry) error {
		if ok, err := filepath.Match("rollout-*.jsonl", entry.Name()); err != nil || !ok {
			return err
		}
		workdir, err := workdirOf(root, path)
		if err != nil {
			return skipped(err, unread)
		}
		if within(workdir, workRoot) {
			found = append(found, Record{Path: path, Workdir: workdir})
		}
		return nil
	})

	return found, err
}

// maxFirstLine bounds what is read of a record for its working folder: its first line, which holds
// the run's instructions too, or the lines up to the first that says one.
const maxFirstLine = 16 << 20

// workdirOf is the working folder the first line of a run's record says, empty where it says none.
func workdirOf(root folder, path string) (string, error) {
	file, err := root.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	line, err := bufio.NewReader(io.LimitReader(file, maxFirstLine)).ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	var first struct {
		Payload struct {
			Cwd string `json:"cwd"`
		} `json:"payload"`
	}
	// A line that is no such object says no working folder.
	if json.Unmarshal(line, &first) != nil {
		return "", nil
	}

	return filepath.Clean(first.Payload.Cwd), nil
}

// walk calls each for the file at path, or for every regular file below the folder there, which may be
// missing. It follows no link: neither at path nor on the way to it or below it. A folder that cannot
// be read is counted in unread and passed over.
func walk(root folder, path string, unread *int, each func(path string, entry fs.DirEntry) error) error {
	for part := path; part != "."; part = filepath.Dir(part) {
		info, err := root.Lstat(part)
		if err != nil {
			return skipped(ignoreMissing(err), unread)
		}
		if !info.IsDir() && (part != path || !info.Mode().IsRegular()) {
			return nil
		}
	}

	return fs.WalkDir(root.FS(), path, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return skipped(err, unread)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		return each(path, entry)
	})
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

// copying is the name a file has in the folder until it is whole.
const copying = ".garam-copy"

// copyRecords puts the records' files that To does not hold there, each whole or not at all, with
// the time it was last written. Links and an engine's own notes stay behind.
func copyRecords(req CopyRequest) (CopyAnswer, error) {
	var answer CopyAnswer
	err := readFolder(req.From, func(from folder) error {
		// What cannot be read is counted once, as it is met on the way to a file that is asked for.
		found, err := recordsIn(from, req.Kind, req.Root, new(int))
		if err != nil {
			return err
		}
		for _, path := range req.Paths {
			if !slices.ContainsFunc(found, func(r Record) bool { return r.Path == path }) {
				return fmt.Errorf("%s is no record of a workspace's run", path)
			}
		}
		return inFolder(req.To, func(to folder) error {
			for _, path := range req.Paths {
				notes := filepath.Join(path, notesFolder) + "/"
				err := copyFiles(from, to, path, func(file string) bool { return !strings.HasPrefix(file, notes) }, &answer)
				if err != nil {
					return errors.Join(fmt.Errorf("%s: %w", path, err), ignoreMissing(to.Remove(copying)))
				}
			}
			return nil
		})
	})

	return answer, err
}

func copyFiles(from, to folder, path string, wanted func(string) bool, answer *CopyAnswer) error {
	return walk(from, path, &answer.Unread, func(file string, _ fs.DirEntry) error {
		if !wanted(file) {
			return nil
		}
		var folders []string
		for dir := filepath.Dir(file); dir != "."; dir = filepath.Dir(dir) {
			folders = append([]string{dir}, folders...)
		}
		if err := to.realFolders(folders); err != nil {
			return err
		}
		if _, err := to.Lstat(file); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		source, err := from.Open(file)
		if err != nil {
			return skipped(err, &answer.Unread)
		}
		defer source.Close()
		if err := copyFile(source, to, file); err != nil {
			return err
		}
		answer.Files++
		return nil
	})
}

func copyFile(source *os.File, to folder, path string) error {
	info, err := source.Stat()
	if err != nil {
		return err
	}
	// Anything of that name is what a copy that was cut short, or the workspace, left.
	if err := to.takeOut(copying); err != nil {
		return err
	}
	copied, err := to.OpenFile(copying, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(copied, source)
	if err == nil {
		err = copied.Sync()
	}
	if err := errors.Join(err, copied.Close()); err != nil {
		return err
	}
	if err := to.Chtimes(copying, info.ModTime(), info.ModTime()); err != nil {
		return err
	}

	return to.Rename(copying, path)
}
