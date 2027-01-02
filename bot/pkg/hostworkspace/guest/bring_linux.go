package guest

import (
	"archive/tar"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func fetchBranch(req FetchRequest) (FetchAnswer, error) {
	repo, ok := repository(req.Home, req.Folder)
	if !ok {
		return FetchAnswer{Refused: RefusedNoRepository}, nil
	}
	ref := "refs/heads/" + req.As
	if gitIn(repo, io.Discard, "check-ref-format", ref) != nil {
		return FetchAnswer{Refused: RefusedBadName}, nil
	}
	size, refused, err := arrived(req.Bundle, req.MaxBytes)
	if err != nil || refused != "" {
		return FetchAnswer{Refused: refused}, err
	}
	free, err := freeBytes(repo)
	if err != nil {
		return FetchAnswer{}, err
	}
	if free-size < req.MinFree {
		return FetchAnswer{Refused: RefusedNoRoom}, nil
	}
	sound, err := soundObjects(req.Bundle, req.Check)
	if err != nil {
		return FetchAnswer{}, err
	}
	if !sound {
		return FetchAnswer{Refused: RefusedBadObject}, nil
	}
	// The objects alone: which ref moves is decided below.
	if err := gitIn(repo, io.Discard, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head",
		"--recurse-submodules=no",
		req.Bundle, "refs/heads/"+req.Branch); err != nil {
		return FetchAnswer{}, err
	}
	// A symbolic ref would move the branch it names.
	if _, err := gitLine(repo, "symbolic-ref", "--quiet", ref); err == nil {
		return FetchAnswer{Refused: RefusedExists}, nil
	}
	old, err := gitLine(repo, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	there := err == nil
	if there && old == req.Commit {
		return FetchAnswer{}, nil
	}
	trees, err := gitLine(repo, "worktree", "list", "--porcelain")
	if err != nil {
		return FetchAnswer{}, err
	}
	holds, err := held(repo, req.As)
	if err != nil {
		return FetchAnswer{}, err
	}
	if holds || slices.Contains(strings.Split(trees, "\n"), "branch "+ref) {
		return FetchAnswer{Refused: RefusedCheckedOut}, nil
	}
	if there && gitIn(repo, io.Discard, "merge-base", "--is-ancestor", old, req.Commit) != nil {
		return FetchAnswer{Refused: RefusedRewritten}, nil
	}
	if !there {
		old = "" // the ref is to be none still
	}

	// It moves only from what was read above.
	return FetchAnswer{}, gitIn(repo, io.Discard, "update-ref", "--no-deref", ref, req.Commit, old)
}

// held reports whether a rebase or a bisect of a worktree of repo holds
// the branch, whose HEAD does not name it meanwhile.
func held(repo, branch string) (bool, error) {
	common, err := gitLine(repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return false, err
	}
	trees := []string{common}
	entries, err := os.ReadDir(path.Join(common, "worktrees"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	for _, e := range entries {
		trees = append(trees, path.Join(common, "worktrees", e.Name()))
	}
	names := map[string]string{
		"rebase-merge/head-name": "refs/heads/" + branch,
		"rebase-apply/head-name": "refs/heads/" + branch,
		"BISECT_START":           branch,
	}
	for _, tree := range trees {
		for file, name := range names {
			raw, err := os.ReadFile(path.Join(tree, file))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return false, err
			}
			if strings.TrimSpace(string(raw)) == name {
				return true, nil
			}
		}
	}

	return false, nil
}

// openBeneath opens name below the folder at, and follows no link.
func openBeneath(at int, name string, flags int) (*os.File, error) {
	fd, err := unix.Openat2(at, name, &unix.OpenHow{
		Flags:   uint64(flags | unix.O_CLOEXEC), //nolint:gosec // flags are not negative
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}

	return os.NewFile(uintptr(fd), name), nil
}

// pack writes the files as a tar to req.Out, and no file where it is
// refused.
func pack(req PackRequest) (answer PackAnswer, err error) {
	home, err := os.Open(req.Home)
	if err != nil {
		return answer, err
	}
	defer home.Close()
	free, err := freeBytes(path.Dir(req.Out))
	if err != nil {
		return answer, err
	}
	most, why := req.MaxBytes, RefusedTooLarge
	if room := free - req.MinFree; room < most {
		most, why = max(room, 0), RefusedNoRoom
	}
	file, err := os.OpenFile(req.Out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return answer, err
	}
	out := &capped{w: file, left: most}
	defer func() {
		err = errors.Join(err, file.Close())
		if out.full {
			answer, err = PackAnswer{Refused: why}, nil
		}
		if err != nil || answer.Refused != "" {
			err = errors.Join(err, os.Remove(req.Out))
		}
	}()
	w := tar.NewWriter(out)
	for _, name := range req.Files {
		// O_NONBLOCK, so that a pipe the Bot left does not hold the open.
		in, err := openBeneath(int(home.Fd()), path.Join(req.Folder, name), unix.O_RDONLY|unix.O_NONBLOCK)
		if err != nil {
			return PackAnswer{Refused: RefusedNoFile}, nil
		}
		err = addFile(w, name, in)
		in.Close()
		if errors.Is(err, errNotRegular) {
			return PackAnswer{Refused: RefusedNoFile}, nil
		}
		if err != nil {
			return answer, err
		}
	}

	return answer, w.Close()
}

var errNotRegular = errors.New("not a regular file")

func addFile(w *tar.Writer, name string, in *os.File) error {
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errNotRegular
	}
	header := &tar.Header{Name: name, Mode: int64(info.Mode().Perm()), Size: info.Size(), Typeflag: tar.TypeReg}
	if err := w.WriteHeader(header); err != nil {
		return err
	}
	_, err = io.CopyN(w, in, info.Size())

	return err
}

// place writes the files of the pack into a folder of their own first, and
// then gives each its name. Where one is refused, none stays.
func place(req PlaceRequest) (answer PlaceAnswer, err error) {
	temp := path.Join(req.Home, req.Temp)
	if req.Drop {
		return answer, os.RemoveAll(temp)
	}
	home, err := os.Open(req.Home)
	if err != nil {
		return answer, err
	}
	defer home.Close()
	size, refused, err := arrived(req.Pack, req.MaxBytes)
	if err != nil || refused != "" {
		return PlaceAnswer{Refused: refused}, err
	}
	free, err := freeBytes(req.Home)
	if err != nil {
		return answer, err
	}
	if free-size < req.MinFree {
		return PlaceAnswer{Refused: RefusedNoRoom}, nil
	}
	if err := os.Mkdir(temp, 0o700); err != nil {
		return answer, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(temp)) }()
	names, err := unpack(req.Pack, temp)
	if err != nil {
		return answer, err
	}
	at := &placed{home: int(home.Fd())}
	defer func() {
		if answer.Refused != "" || err != nil {
			at.undo()
		}
	}()
	for i, name := range names {
		err := at.take(path.Join(req.Temp, strconv.Itoa(i)), path.Join(req.Into, name))
		if errors.Is(err, unix.EEXIST) || errors.Is(err, unix.ELOOP) || errors.Is(err, unix.ENOTDIR) {
			return PlaceAnswer{Refused: RefusedExists}, nil
		}
		if err != nil {
			return answer, err
		}
	}

	return answer, nil
}

// unpack writes the files of the pack to temp by their number, and answers
// their names.
func unpack(pack, temp string) ([]string, error) {
	in, err := os.Open(pack)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	var names []string
	for r := tar.NewReader(in); ; {
		header, err := r.Next()
		if errors.Is(err, io.EOF) {
			return names, nil
		}
		if err != nil {
			return nil, err
		}
		mode := fs.FileMode(0o600 | header.Mode&0o100) //nolint:gosec // one bit
		out, err := os.OpenFile(path.Join(temp, strconv.Itoa(len(names))), os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return nil, err
		}
		_, err = io.Copy(out, r) //nolint:gosec // the pack is capped
		if err := errors.Join(err, out.Close()); err != nil {
			return nil, err
		}
		names = append(names, header.Name)
	}
}

// placed is what a placing made below home, which undo takes back.
type placed struct {
	home  int
	made  []string // folders, outermost first
	files []string
}

// take moves from to name, making the folders above it, and replaces
// nothing.
func (p *placed) take(from, name string) error {
	parts := strings.Split(name, "/")
	for i := 1; i < len(parts); i++ {
		folder := strings.Join(parts[:i], "/")
		err := p.in(folder, func(at int, base string) error { return unix.Mkdirat(at, base, 0o700) })
		if err == nil {
			p.made = append(p.made, folder)
		} else if !errors.Is(err, unix.EEXIST) {
			return err
		}
	}
	err := p.in(name, func(at int, base string) error {
		return unix.Renameat2(p.home, from, at, base, unix.RENAME_NOREPLACE)
	})
	if err == nil {
		p.files = append(p.files, name)
	}

	return err
}

// in hands do the folder that holds name, reached by no link, and name's
// last part.
func (p *placed) in(name string, do func(at int, base string) error) error {
	dir, err := openBeneath(p.home, path.Dir(name), unix.O_RDONLY|unix.O_DIRECTORY)
	if err != nil {
		return err
	}
	defer dir.Close()

	return do(int(dir.Fd()), path.Base(name))
}

func (p *placed) undo() {
	for _, name := range p.files {
		_ = p.in(name, func(at int, base string) error { return unix.Unlinkat(at, base, 0) })
	}
	for _, name := range slices.Backward(p.made) {
		_ = p.in(name, func(at int, base string) error { return unix.Unlinkat(at, base, unix.AT_REMOVEDIR) })
	}
}
