package guest

import (
	"bufio"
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

// guarded are the settings that keep git from running a program that a
// repository names, which is a Bot's to write: a folder of hooks, a file
// system monitor, hooks declared in its settings by the events these
// commands raise, and what follows a fetch.
var guarded = []string{
	"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "fetch.fsckObjects=true",
	"-c", "maintenance.auto=false", "-c", "gc.auto=0", "-c", "core.alternateRefsCommand=true",
	"-c", "hook.reference-transaction.enabled=false", "-c", "hook.post-checkout.enabled=false",
	"-c", "hook.post-index-change.enabled=false", "-c", "hook.pre-auto-gc.enabled=false",
}

// gitCommand is git in dir with nothing of a user's or a machine's
// settings. It reaches a file alone, and fetches nothing that a partial
// clone lacks, which would go wherever its settings say.
func gitCommand(dir string, args ...string) *exec.Cmd {
	all := append(append([]string{"-C", dir}, guarded...), args...)
	cmd := exec.Command("git", all...) //nolint:gosec // git, on the folders the sandbox shows
	cmd.Env = gitEnv()
	if len(args) > 0 && (args[0] == "clone" || args[0] == "fetch") {
		cmd.Env = append(cmd.Env, "GIT_ALLOW_PROTOCOL=file")
	}

	return cmd
}

// gitEnv is the environment of git over a Bot's repository: no settings of
// a user's or a machine's, and nothing fetched. A git that does not know
// GIT_NO_LAZY_FETCH still runs no transport.
func gitEnv() []string {
	return append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0",
		"GIT_ALLOW_PROTOCOL=none", "GIT_NO_LAZY_FETCH=1")
}

// gitIn runs git in dir and writes what it answers to out.
func gitIn(dir string, out io.Writer, args ...string) error {
	cmd := gitCommand(dir, args...)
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
	files, err := treeBytes(repo, base, req.MaxBytes)
	if errors.Is(err, errTooMuch) {
		return BundleAnswer{Refused: RefusedTooLarge}, nil
	}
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
	missing := errors.New("an object is missing")
	found := entries(repo, '\n', func(line string) error {
		if strings.HasPrefix(line, "?") {
			return missing
		}
		return nil
	}, "rev-list", "--objects", "--missing=print", ref)
	if errors.Is(found, missing) {
		return BundleAnswer{Refused: RefusedIncomplete}, nil
	}

	return BundleAnswer{}, err
}

// entries runs git and hands do each part of its answer that end ends, as
// it comes: an answer may have no end of its own, as the files of a tree
// that names one folder over and over. It stops git where do fails.
func entries(dir string, end byte, do func(string) error, args ...string) error {
	cmd := gitCommand(dir, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	for r := bufio.NewReader(out); ; {
		entry, err := r.ReadString(end)
		if err == nil {
			err = do(strings.TrimSuffix(entry, string(end)))
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return cmd.Wait()
			}

			return errors.Join(err, cmd.Process.Kill(), ignoreExit(cmd.Wait()))
		}
	}
}

func ignoreExit(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nil
	}

	return err
}

// maxEntries is the most files one copy holds.
const maxEntries = 1 << 20

var errTooMuch = errors.New("the tree is past its limit")

// treeBytes is the size of the files of commit, and errTooMuch where that
// passes most or the files are too many.
func treeBytes(repo, commit string, most int64) (int64, error) {
	var total int64
	count := 0
	err := entries(repo, 0, func(entry string) error {
		head, _, _ := strings.Cut(entry, "\t")
		// Mode, type, object and size, a dash for what has none.
		if fields := strings.Fields(head); len(fields) == 4 {
			n, _ := strconv.ParseInt(fields[3], 10, 64)
			total += n
		}
		if count++; count > maxEntries || total > most {
			return errTooMuch
		}

		return nil
	}, "ls-tree", "-r", "-l", "-z", "--full-tree", commit)

	return total, err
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
		return answer, errors.Join(os.RemoveAll(temp), os.RemoveAll(temp+checkSuffix))
	}
	if _, err := os.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		return CloneAnswer{Refused: RefusedExists}, nil
	}
	size, refused, err := arrived(req.Bundle, req.MaxBytes)
	if err != nil || refused != "" {
		return CloneAnswer{Refused: refused}, err
	}
	free, err := freeBytes(req.Home)
	if err != nil {
		return answer, err
	}
	// The objects are checked in a copy of their own before the clone.
	if free-req.Bytes-size < req.MinFree {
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
	sound, err := soundObjects(req.Bundle, temp+checkSuffix)
	if err != nil || !sound {
		if err == nil {
			answer.Refused = RefusedBadObject
		}

		return answer, err
	}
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

// arrived is the size of the file a step before this one made, which is
// opened only where it is a plain file within most.
func arrived(file string, most int64) (int64, Refusal, error) {
	info, err := os.Lstat(file)
	if err != nil {
		return 0, "", err
	}
	if !info.Mode().IsRegular() {
		return 0, "", fmt.Errorf("%s is no plain file", file)
	}
	if info.Size() > most {
		return 0, RefusedTooLarge, nil
	}

	return info.Size(), "", nil
}

// checkSuffix ends the name of the folder a bundle's objects are checked
// in, beside the clone's.
const checkSuffix = "-check"

// soundObjects reports whether every object of the bundle passes git's
// check, in a repository made at scratch and removed again. A git before
// 2.46 does not check what it takes from a bundle, whatever it is set to.
func soundObjects(bundle, scratch string) (sound bool, err error) {
	in, err := os.Open(bundle)
	if err != nil {
		return false, err
	}
	defer in.Close()
	pack := bufio.NewReader(in)
	format := "sha1"
	// The pack follows the header's empty line.
	for {
		line, err := pack.ReadString('\n')
		if err != nil {
			return false, fmt.Errorf("the bundle's header: %w", err)
		}
		if name, ok := strings.CutPrefix(line, "@object-format="); ok {
			format = strings.TrimSpace(name)
		}
		if line == "\n" {
			break
		}
	}
	if err := os.Mkdir(scratch, 0o700); err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(scratch)) }()
	if err := gitIn(scratch, io.Discard, "init", "--quiet", "--bare", "--object-format="+format, "."); err != nil {
		return false, err
	}
	cmd := gitCommand(scratch, "index-pack", "--stdin", "--strict")
	cmd.Stdin = pack
	err = cmd.Run()

	return err == nil, ignoreExit(err)
}
