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
// or below it. It opens no link, and of a file reads its first line alone.
func records(req RecordsRequest) (RecordsAnswer, error) {
	answer := RecordsAnswer{Records: []Record{}}
	err := readFolder(req.Path, func(root folder) error {
		var err error
		switch req.Kind {
		case RecordsByFolder:
			answer.Records, err = folderRecords(root, req.Root)
		case RecordsByFile:
			answer.Records, err = fileRecords(root, req.Root)
		default:
			err = fmt.Errorf("no kind of records %q", req.Kind)
		}
		return err
	})

	return answer, err
}

func folderRecords(root folder, workRoot string) ([]Record, error) {
	const projects = "projects"
	found := []Record{}
	if info, err := root.Lstat(projects); err != nil || !info.IsDir() {
		return found, ignoreMissing(err)
	}
	names, err := root.entries(projects)
	if err != nil {
		return nil, err
	}
	of := FolderName(workRoot)
	for _, name := range names {
		path := filepath.Join(projects, name)
		info, err := root.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() || name != of && !strings.HasPrefix(name, of+"-") {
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

// holdsFiles reports whether the folder at path is one and holds a file at any depth.
func holdsFiles(root folder, path string) (bool, error) {
	found := false
	err := walk(root, path, func(string, fs.DirEntry) error {
		found = true
		return fs.SkipAll
	})

	return found, err
}

func fileRecords(root folder, workRoot string) ([]Record, error) {
	found := []Record{}
	err := walk(root, "sessions", func(path string, entry fs.DirEntry) error {
		if ok, err := filepath.Match("rollout-*.jsonl", entry.Name()); err != nil || !ok {
			return err
		}
		workdir, err := workdirOf(root, path)
		if err != nil {
			return err
		}
		if workdir == workRoot || strings.HasPrefix(workdir, workRoot+"/") {
			found = append(found, Record{Path: path, Workdir: workdir})
		}
		return nil
	})

	return found, err
}

// maxFirstLine bounds the first line of a record that is read: it holds the run's instructions too.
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
// missing. It follows no link: neither at path nor on the way to it or below it.
func walk(root folder, path string, each func(path string, entry fs.DirEntry) error) error {
	for part := path; part != "."; part = filepath.Dir(part) {
		info, err := root.Lstat(part)
		if err != nil {
			return ignoreMissing(err)
		}
		if !info.IsDir() && (part != path || !info.Mode().IsRegular()) {
			return nil
		}
	}

	return fs.WalkDir(root.FS(), path, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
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
		return inFolder(req.To, func(to folder) error {
			for _, path := range req.Paths {
				notes := filepath.Join(path, notesFolder) + "/"
				err := copyFiles(from, to, path, func(file string) bool { return !strings.HasPrefix(file, notes) }, &answer.Files)
				if err != nil {
					return errors.Join(fmt.Errorf("%s: %w", path, err), ignoreMissing(to.Remove(copying)))
				}
			}
			return nil
		})
	})

	return answer, err
}

func copyFiles(from, to folder, path string, wanted func(string) bool, copied *int) error {
	return walk(from, path, func(file string, _ fs.DirEntry) error {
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
		if err := copyFile(from, to, file); err != nil {
			return err
		}
		*copied++
		return nil
	})
}

func copyFile(from, to folder, path string) error {
	source, err := from.Open(path)
	if err != nil {
		return err
	}
	defer source.Close()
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
