package guest

import (
	"bytes"
	"cmp"
	"errors"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// maxFiles bounds the files outside repositories that are named.
const maxFiles = 100

// engineNames are what engines and their tools keep directly in a HOME,
// and adapterNames what adapters keep directly in a data folder. Their
// files are no work, though a repository among them is looked at.
var (
	engineNames  = []string{".cache", ".claude", ".claude.json", ".codex", ".config", ".local", ".npm", ".pki"}
	adapterNames = []string{".claude", ".claude-adapter", "SOUL.md", "INSTRUCTIONS.md"}
	// The records of conversations and of tasks' sessions.
	adapterRecords = regexp.MustCompile(`^(conversations/[0-9a-f]{32}|sessions/[^/]+)\.json$`)
)

// notWork reports whether the file rel of the data folder is one an engine
// or an adapter keeps.
func notWork(rel string) bool {
	first, rest, _ := strings.Cut(rel, "/")
	if first == ".home" {
		name, _, _ := strings.Cut(rest, "/")

		return slices.Contains(engineNames, name)
	}

	return slices.Contains(adapterNames, first) || adapterRecords.MatchString(rel)
}

func unsaved(req UnsavedRequest) (UnsavedAnswer, error) {
	home, err := filepath.EvalSymlinks(req.Home)
	if err != nil {
		return UnsavedAnswer{}, err
	}
	scan := &scan{home: home, kept: req.Kept, seen: map[string]bool{}}
	scan.walk()
	// A repository names its worktrees, which add to the queue.
	for i := 0; i < len(scan.queue); i++ {
		scan.check(scan.queue[i])
	}
	a := &scan.answer
	a.Proved = !a.Unreadable &&
		!slices.ContainsFunc(a.Repositories, func(r UnsavedRepository) bool { return r.Unreadable || len(r.Reasons) > 0 })

	return *a, nil
}

// target is a repository to check: a worktree, or the git folder of a
// submodule that has none.
type target struct {
	dir  string
	bare bool
}

type scan struct {
	home   string
	kept   []string
	queue  []target
	seen   map[string]bool
	answer UnsavedAnswer
}

func (s *scan) add(p target) {
	if !s.seen[p.dir] {
		s.seen[p.dir] = true
		s.queue = append(s.queue, p)
	}
}

func (s *scan) rel(path string) string {
	rel, err := filepath.Rel(s.home, path)
	if err != nil {
		return path
	}

	return rel
}

// walk finds every repository of the home and every file outside them.
func (s *scan) walk() {
	var roots []string
	err := filepath.WalkDir(s.home, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			s.answer.Unreadable = true
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				s.size(path)
				return fs.SkipDir
			}
			if _, err := os.Lstat(filepath.Join(path, ".git")); err == nil {
				roots = append(roots, path+string(filepath.Separator))
				s.add(target{dir: path})
			}

			return nil
		}
		if info, err := d.Info(); err == nil {
			s.answer.Bytes += info.Size()
		}
		if d.Name() == ".git" || notWork(s.rel(path)) ||
			slices.ContainsFunc(roots, func(root string) bool { return strings.HasPrefix(path, root) }) {
			return nil
		}
		if len(s.answer.Files) == maxFiles {
			s.answer.More = true
			return nil
		}
		s.answer.Files = append(s.answer.Files, s.rel(path))

		return nil
	})
	s.answer.Unreadable = s.answer.Unreadable || err != nil
}

// size adds the files of a git folder to the folder's. One that went
// while it was read, as a running upkeep's does, adds nothing.
func (s *scan) size(dir string) {
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err == nil {
			s.answer.Bytes += info.Size()
		}

		return err
	})
	s.answer.Unreadable = s.answer.Unreadable || err != nil
}

// inside reports whether path, links resolved, is below the home.
func (s *scan) inside(path string) bool {
	real, err := filepath.EvalSymlinks(path)

	return err == nil && strings.HasPrefix(real, s.home+string(filepath.Separator))
}

// repo is one repository being checked.
type repo struct {
	target
	index  string   // a GIT_INDEX_FILE, where not the repository's own
	origin []string // the addresses of its remote origin
	result UnsavedRepository
}

// git runs git on the repository with nothing of a user's or a machine's
// settings, and answers what it wrote.
func (r *repo) git(stdin []byte, args ...string) (string, error) {
	base := []string{
		"-C", r.dir, "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false",
		"-c", "core.excludesFile=/dev/null", "-c", "core.attributesFile=/dev/null",
	}
	env := append(gitEnv(), "GIT_OPTIONAL_LOCKS=0", "GIT_NO_REPLACE_OBJECTS=1")
	if r.bare {
		base = append(base, "--git-dir=.")
	}
	if r.index != "" {
		env = append(env, "GIT_INDEX_FILE="+r.index)
	}
	cmd := exec.Command("git", append(base, args...)...) //nolint:gosec // git, on the folder the sandbox shows
	cmd.Env, cmd.Stdin = env, bytes.NewReader(stdin)
	out, err := cmd.Output()

	return string(out), err
}

func exitedWith(err error, code int) bool {
	var exit *exec.ExitError

	return errors.As(err, &exit) && exit.ExitCode() == code
}

func (r *repo) reason(why string) {
	if !slices.Contains(r.result.Reasons, why) {
		r.result.Reasons = append(r.result.Reasons, why)
	}
}

// check looks at one repository and adds what it found to the answer.
func (s *scan) check(p target) {
	r := &repo{target: p, result: UnsavedRepository{Path: s.rel(p.dir)}}
	if err := s.look(r); err != nil {
		r.result.Unreadable = true
	}
	s.answer.Repositories = append(s.answer.Repositories, r.result)
}

// look ends at the first thing it cannot tell.
func (s *scan) look(r *repo) error {
	// .git as a link could lead git anywhere.
	if !r.bare {
		info, err := os.Lstat(filepath.Join(r.dir, ".git"))
		if err != nil || info.Mode()&fs.ModeSymlink != 0 {
			return errors.Join(err, errors.New("no .git of its own"))
		}
	}
	out, err := r.git(nil, "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir")
	if err != nil {
		return err
	}
	dirs := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(dirs) != 2 || !s.inside(dirs[0]) || !s.inside(dirs[1]) {
		r.reason(UnsavedShape)
		return nil
	}
	gitDir, common := dirs[0], dirs[1]
	// A folder whose .git is none sends git to a repository around it.
	if !r.bare {
		top, err := r.git(nil, "rev-parse", "--show-toplevel")
		if err != nil || strings.TrimSuffix(top, "\n") != r.dir {
			return cmp.Or(err, errors.New("another repository's folder"))
		}
	}
	module := moduleDir(s.rel(common))
	if err := r.shape(common, module); err != nil {
		return err
	}
	if err := r.busy(gitDir); err != nil {
		return err
	}
	// Git reads the rest by settings that are not known: nothing it says
	// of them would count.
	if slices.Contains(r.result.Reasons, UnsavedShape) {
		return nil
	}
	if err := s.modules(common); err != nil {
		return err
	}
	if err := r.commits(s.kept, module); err != nil {
		return err
	}
	if r.bare {
		return nil
	}
	if err := s.worktrees(r); err != nil {
		return err
	}

	return r.files()
}

// moduleDir reports whether dir is a submodule's git folder, of the
// repository or of one of its linked worktrees.
func moduleDir(dir string) bool {
	_, inGit, ok := strings.Cut(dir, ".git/")

	return ok && (strings.HasPrefix(inGit, "modules/") || strings.HasPrefix(inGit, "worktrees/") && strings.Contains(inGit, "/modules/"))
}

// knownKeys are the settings a repository may hold and be checked: those a
// clone and a commit make, none of which hides a file or runs a program.
var knownKeys = regexp.MustCompile(`^(core\.(repositoryformatversion|filemode|bare|logallrefupdates|ignorecase|precomposeunicode)` +
	`|remote\.origin\.(url|fetch)|branch\..+\.(remote|merge)|user\.(name|email)|submodule\..+\.(url|active))$`)

// shape checks that the repository's settings, exclusions and store are
// ones this check knows.
func (r *repo) shape(common string, module bool) error {
	out, err := r.git(nil, "config", "--file", filepath.Join(common, "config"), "--list", "-z")
	if err != nil {
		return err
	}
	for entry := range strings.SplitSeq(out, "\x00") {
		key, value, _ := strings.Cut(entry, "\n")
		if key == "remote.origin.url" {
			r.origin = append(r.origin, value)
		}
		switch {
		case entry == "", module && key == "core.worktree":
		case !knownKeys.MatchString(key),
			key == "core.filemode" && value != "true",
			(key == "core.bare" || key == "core.ignorecase") && value != "false":
			r.reason(UnsavedShape)
		}
	}
	for _, name := range []string{"info/exclude", "info/attributes"} {
		raw, err := os.ReadFile(filepath.Join(common, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for line := range strings.Lines(string(raw)) {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				r.reason(UnsavedShape)
			}
		}
	}
	unknown := []string{"objects/info/alternates", "objects/info/http-alternates", "info/grafts", "shallow", "config.worktree"}
	for _, name := range unknown {
		if _, err := os.Lstat(filepath.Join(common, name)); !errors.Is(err, fs.ErrNotExist) {
			r.reason(UnsavedShape)
		}
	}
	promisors, err := filepath.Glob(filepath.Join(common, "objects", "pack", "*.promisor"))
	if len(promisors) > 0 {
		r.reason(UnsavedShape)
	}

	return err
}

// maintenanceLock is the lock of the upkeep git starts after a commit and
// leaves running, relative to the git folder. That upkeep repacks what the
// repository already holds, so nothing of a person's waits on it.
const maintenanceLock = "objects/maintenance.lock"

// busy checks for an operation that did not end, and for a lock one left.
func (r *repo) busy(gitDir string) error {
	for _, name := range []string{
		"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer", "BISECT_LOG",
	} {
		if _, err := os.Lstat(filepath.Join(gitDir, name)); !errors.Is(err, fs.ErrNotExist) {
			r.reason(UnsavedBusy)
		}
	}

	return filepath.WalkDir(gitDir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(d.Name(), ".lock") && path != filepath.Join(gitDir, maintenanceLock) {
			r.reason(UnsavedBusy)
		}

		return err
	})
}

// modules adds the git folders of the submodules, which hold commits with
// or without a checkout.
func (s *scan) modules(common string) error {
	dirs, err := filepath.Glob(filepath.Join(common, "worktrees", "*", "modules"))
	if err != nil {
		return err
	}
	for _, dir := range append(dirs, filepath.Join(common, "modules")) {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return err
			}
			if _, err := os.Lstat(filepath.Join(path, "HEAD")); err == nil {
				s.add(target{dir: path, bare: true})
				return fs.SkipDir
			}

			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	return nil
}

// worktrees adds the repository's other worktrees.
func (s *scan) worktrees(r *repo) error {
	out, err := r.git(nil, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return err
	}
	for field := range strings.SplitSeq(out, "\x00") {
		dir, ok := strings.CutPrefix(field, "worktree ")
		if !ok {
			continue
		}
		// A submodule's list names its git folder as its first.
		if moduleDir(s.rel(dir)) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil || !s.inside(dir) {
			r.reason(UnsavedWorktree)
			continue
		}
		s.add(target{dir: dir})
	}

	return nil
}

// commits checks that every ref and HEAD leads only to commits that are
// elsewhere. A submodule's are those of its origin.
func (r *repo) commits(kept []string, module bool) error {
	if _, err := r.git(nil, "rev-parse", "--verify", "--quiet", "refs/stash"); err == nil {
		r.reason(UnsavedStash)
	} else if !exitedWith(err, 1) {
		return err
	}
	refs, err := r.git(nil, "for-each-ref", "--format=%(objecttype) %(*objecttype)")
	if err != nil {
		return err
	}
	for line := range strings.Lines(refs) {
		// A ref of a file or a folder holds what no commit does.
		if kind := strings.Fields(line); kind[len(kind)-1] != "commit" {
			r.reason(UnsavedCommits)
		}
	}
	args := []string{"rev-list", "--ignore-missing", "--max-count=1", "--all"}
	if _, err := r.git(nil, "rev-parse", "--verify", "--quiet", "HEAD"); err == nil {
		args = append(args, "HEAD")
	} else if !exitedWith(err, 1) {
		return err
	}
	// The commit an adapter begins a repository with holds nothing.
	starts, err := r.git(nil, "log", "--all", "--max-parents=0", "--format=%H %T %ae %s")
	if err != nil {
		return err
	}
	args = append(args, "--not")
	for line := range strings.Lines(starts) {
		commit, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		if rest == emptyTree+" bot@garam.invalid start" {
			args = append(args, commit)
		}
	}
	if !module {
		args = append(args, kept...)
	}
	if len(r.origin) > 0 && !slices.ContainsFunc(r.origin, func(a string) bool { return !elsewhere(a) }) {
		args = append(args, "--remotes=origin")
	}
	left, err := r.git(nil, args...)
	if err != nil {
		return err
	}
	if left != "" {
		r.reason(UnsavedCommits)
	}

	return nil
}

// scpAddress is an address that names a host and no scheme.
var scpAddress = regexp.MustCompile(`^(?:[^/@:]+@)?([A-Za-z0-9][A-Za-z0-9.-]+):[^:]`)

// elsewhere reports whether address names a repository on another machine,
// by https or ssh. A path, or a server of this machine, ends with it.
func elsewhere(address string) bool {
	if strings.Contains(address, "::") {
		return false
	}
	host := ""
	if u, err := url.Parse(address); strings.Contains(address, "://") {
		if err != nil || u.Scheme != "https" && u.Scheme != "ssh" {
			return false
		}
		host = u.Hostname()
	} else if m := scpAddress.FindStringSubmatch(address); m != nil {
		host = m[1]
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	ip := net.ParseIP(host)

	return host != "" && host != "localhost" && !strings.HasSuffix(host, ".localhost") &&
		(ip == nil || !ip.IsLoopback() && !ip.IsUnspecified())
}

// emptyTree is git's name of a tree with no file.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// files compares the worktree with its commit through an index made for
// this, so that no mark of the repository's index hides a file, and that
// index with the commit too.
func (r *repo) files() error {
	temp, err := os.MkdirTemp("", "unsaved-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	_, err = r.git(nil, "rev-parse", "--verify", "--quiet", "HEAD")
	born := err == nil
	if !born && !exitedWith(err, 1) {
		return err
	}
	if born {
		_, err = r.git(nil, "diff-index", "--cached", "--quiet", "--ignore-submodules=none", "HEAD", "--")
		if exitedWith(err, 1) {
			r.reason(UnsavedChanges)
		} else if err != nil {
			return err
		}
	} else {
		staged, err := r.git(nil, "ls-files", "-z")
		if err != nil {
			return err
		}
		if staged != "" {
			r.reason(UnsavedChanges)
		}
	}
	r.index = filepath.Join(temp, "index")
	defer func() { r.index = "" }()
	if born {
		if _, err := r.git(nil, "read-tree", "HEAD"); err != nil {
			return err
		}
	}
	if err := r.gitlinks(); err != nil {
		return err
	}
	// A submodule's own files are its repository's check.
	changed, err := r.git(nil, "status", "--porcelain=v2", "-z", "--untracked-files=all", "--ignore-submodules=dirty")
	if err != nil {
		return err
	}
	if changed != "" {
		r.reason(UnsavedChanges)
	}

	return r.ignored()
}

// gitlinks checks that no folder of a submodule holds files without a .git
// of its own: git says nothing of what is in one.
func (r *repo) gitlinks() error {
	staged, err := r.git(nil, "ls-files", "-z", "--stage")
	if err != nil {
		return err
	}
	for entry := range strings.SplitSeq(staged, "\x00") {
		head, name, _ := strings.Cut(entry, "\t")
		if !strings.HasPrefix(head, "160000 ") {
			continue
		}
		dir := filepath.Join(r.dir, name)
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			continue
		}
		info, err := os.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			r.reason(UnsavedChanges)
			continue
		}
		in, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		if len(in) > 0 {
			r.reason(UnsavedChanges)
		}
	}

	return nil
}

// ignored checks that what is left out is left out by a committed
// .gitignore, and not by one that is itself only here.
func (r *repo) ignored() error {
	out, err := r.git(nil, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	if err != nil || out == "" {
		return err
	}
	rules, err := r.git([]byte(out), "check-ignore", "--no-index", "--verbose", "-z", "--stdin")
	if err != nil {
		return err
	}
	committed, err := r.git(nil, "ls-files", "-z")
	if err != nil {
		return err
	}
	tracked := strings.Split(committed, "\x00")
	// Each answer is a source, a line, a pattern and a path.
	fields := strings.Split(strings.TrimSuffix(rules, "\x00"), "\x00")
	for i := 0; i+3 < len(fields); i += 4 {
		if !slices.Contains(tracked, fields[i]) {
			r.reason(UnsavedChanges)
		}
	}

	return nil
}
