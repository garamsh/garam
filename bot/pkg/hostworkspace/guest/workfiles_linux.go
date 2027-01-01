package guest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// gitIn runs git in dir and answers what it wrote. A repository is a
// Bot's to write, so none of its hooks run, nor a file system monitor it
// names.
func gitIn(dir string, out io.Writer, args ...string) error {
	cmd := exec.Command("git", append([]string{ //nolint:gosec // git, on the folders the sandbox shows
		"-C", dir, "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "fetch.fsckObjects=true",
	}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0")
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = out, &said
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(said.String()))
	}

	return nil
}

func gitLine(dir string, args ...string) (string, error) {
	var out bytes.Buffer
	err := gitIn(dir, &out, args...)

	return strings.TrimSpace(out.String()), err
}

// freeBytes is what is left to this account on the disk of dir.
func freeBytes(dir string) (int64, error) {
	var disk unix.Statfs_t
	if err := unix.Statfs(dir, &disk); err != nil {
		return 0, err
	}

	return int64(disk.Bavail) * disk.Bsize, nil //nolint:gosec // a disk's size fits
}

// repository is the folder name below home, where it holds a repository
// and no link leads to it.
func repository(home, name string) (string, bool) {
	if !filepath.IsLocal(name) {
		return "", false
	}
	dir := home
	for _, part := range strings.Split(filepath.Clean(name), string(filepath.Separator)) {
		dir = filepath.Join(dir, part)
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return "", false
		}
	}
	// Without it git would look in the folders above for one.
	_, err := os.Lstat(filepath.Join(dir, ".git"))

	return dir, err == nil
}

func bundle(req BundleRequest) (BundleAnswer, error) {
	repo, ok := repository(req.Home, req.Folder)
	if !ok {
		return BundleAnswer{Refused: RefusedNoRepository}, nil
	}
	ref := "refs/heads/" + req.Branch
	if gitIn(repo, io.Discard, "check-ref-format", ref) != nil {
		return BundleAnswer{Refused: RefusedNoBranch}, nil
	}
	base, err := gitLine(repo, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return BundleAnswer{Refused: RefusedNoBranch}, nil
	}
	// A clone of a shallow repository's bundle lacks the parents.
	if shallow, err := gitLine(repo, "rev-parse", "--is-shallow-repository"); err != nil || shallow != "false" {
		return BundleAnswer{Refused: RefusedIncomplete}, err
	}
	// None is an exit of 1.
	origin, _ := gitLine(repo, "config", "--get", "remote.origin.url")
	files, err := treeBytes(repo, base)
	if err != nil {
		return incomplete(repo, ref, err)
	}
	size, refused, err := writeBundle(repo, ref, req)
	if err != nil {
		return incomplete(repo, ref, err)
	}
	if refused != "" {
		return BundleAnswer{Refused: refused}, err
	}

	return BundleAnswer{Base: base, Origin: origin, Bytes: size + files}, nil
}

// incomplete answers a refusal where the bundling failed for objects the
// repository lacks, as a partial clone does, and err otherwise.
func incomplete(repo, ref string, err error) (BundleAnswer, error) {
	var out bytes.Buffer
	if gitIn(repo, &out, "rev-list", "--objects", "--missing=print", ref) == nil &&
		(bytes.HasPrefix(out.Bytes(), []byte("?")) || bytes.Contains(out.Bytes(), []byte("\n?"))) {
		return BundleAnswer{Refused: RefusedIncomplete}, nil
	}

	return BundleAnswer{}, err
}

// treeBytes is the size of the files of commit.
func treeBytes(repo, commit string) (int64, error) {
	var out bytes.Buffer
	if err := gitIn(repo, &out, "ls-tree", "-r", "-l", "-z", "--full-tree", commit); err != nil {
		return 0, err
	}
	var total int64
	for entry := range strings.SplitSeq(out.String(), "\x00") {
		head, _, _ := strings.Cut(entry, "\t")
		// Mode, type, object and size, a dash for what has none.
		if fields := strings.Fields(head); len(fields) == 4 {
			n, _ := strconv.ParseInt(fields[3], 10, 64)
			total += n
		}
	}

	return total, nil
}

// errFull ends a bundle at the most it may be.
var errFull = errors.New("the bundle is at its limit")

// capped writes to w until left is spent.
type capped struct {
	w    io.Writer
	left int64
	full bool
}

func (c *capped) Write(p []byte) (int, error) {
	if int64(len(p)) > c.left {
		c.full = true
		return 0, errFull
	}
	c.left -= int64(len(p))

	return c.w.Write(p)
}

// writeBundle writes the bundle of ref to req.Out, and no file where it is
// refused.
func writeBundle(repo, ref string, req BundleRequest) (int64, Refusal, error) {
	free, err := freeBytes(filepath.Dir(req.Out))
	if err != nil {
		return 0, "", err
	}
	most, why := req.MaxBytes, RefusedTooLarge
	if room := free - req.MinFree; room < most {
		most, why = max(room, 0), RefusedNoRoom
	}
	file, err := os.OpenFile(req.Out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, "", err
	}
	out := &capped{w: file, left: most}
	err = errors.Join(gitIn(repo, out, "bundle", "create", "--quiet", "-", ref), file.Close())
	if out.full {
		return 0, why, os.Remove(req.Out)
	}
	if err != nil {
		return 0, "", errors.Join(err, os.Remove(req.Out))
	}

	return most - out.left, "", nil
}

func clone(req CloneRequest) (answer CloneAnswer, err error) {
	temp, name := filepath.Join(req.Home, req.Temp), filepath.Join(req.Home, req.Name)
	if req.Drop {
		return answer, os.RemoveAll(temp)
	}
	if _, err := os.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		return CloneAnswer{Refused: RefusedExists}, nil
	}
	free, err := freeBytes(req.Home)
	if err != nil {
		return answer, err
	}
	if free-req.Bytes < req.MinFree {
		return CloneAnswer{Refused: RefusedNoRoom}, nil
	}
	if err := os.Mkdir(temp, 0o700); err != nil {
		return answer, err
	}
	// Nothing of a clone stays unless it took its name.
	defer func() {
		if answer.Refused != "" || err != nil {
			err = errors.Join(err, os.RemoveAll(temp))
		}
	}()
	steps := [][]string{
		{"clone", "--quiet", "--no-checkout", "--branch", req.Branch, req.Bundle, "."},
		{"checkout", "--quiet", "-b", req.Work},
		// The bundle's file is gone after this, and so are the refs that
		// would say what origin holds.
		{"remote", "remove", "origin"},
	}
	if req.Origin != "" {
		steps = append(steps, []string{"remote", "add", "origin", req.Origin})
	}
	for _, step := range steps {
		if err := gitIn(temp, io.Discard, step...); err != nil {
			return answer, err
		}
	}
	err = unix.Renameat2(unix.AT_FDCWD, temp, unix.AT_FDCWD, name, unix.RENAME_NOREPLACE)
	if errors.Is(err, fs.ErrExist) {
		return CloneAnswer{Refused: RefusedExists}, nil
	}

	return answer, err
}
