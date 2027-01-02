package guest

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// remoteGit runs git in dir against the remote at address with the sign-in token, which it puts in the
// environment alone and sends to no other origin. dir holds no file of a Bot's.
func remoteGit(dir, address, token string, most int64, args ...string) (string, Refusal, error) {
	at, err := url.Parse(address)
	if err != nil {
		return "", "", err
	}
	all := append(append([]string{"-C", dir}, guarded...), "-c", "fetch.unpackLimit=1", "-c", "http.followRedirects=false")
	cmd := exec.Command("git", append(all, args...)...) //nolint:gosec // git, on a folder this step made
	protocol := "file"
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	if at.Scheme == "https" {
		protocol = "https"
		auth := "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token))
		cmd.Env = append(cmd.Env, "GIT_CONFIG_COUNT=1",
			"GIT_CONFIG_KEY_0=http."+at.Scheme+"://"+at.Host+"/.extraHeader", "GIT_CONFIG_VALUE_0="+auth)
	}
	cmd.Env = append(cmd.Env, "GIT_ALLOW_PROTOCOL="+protocol)
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := leaveNoCore(); err != nil {
		return "", "", err
	}
	if err := cmd.Start(); err != nil {
		return "", "", err
	}
	// The programs git starts to take the objects in inherit it.
	if most > 0 {
		limit := unix.Rlimit{Cur: uint64(most), Max: uint64(most)}
		if err := unix.Prlimit(cmd.Process.Pid, unix.RLIMIT_FSIZE, &limit, nil); err != nil && !errors.Is(err, unix.ESRCH) {
			return "", "", errors.Join(err, cmd.Process.Kill(), ignoreExit(cmd.Wait()))
		}
	}
	err = cmd.Wait()
	if err == nil {
		return out.String(), "", nil
	}
	if most > 0 && strings.Contains(said.String(), "File too large") {
		return "", RefusedTooLarge, nil
	}
	if refused := remoteRefusal(out.String(), said.String()); refused != "" {
		return "", refused, nil
	}

	// A program ended at the limit says nothing of it, and leaves the file it filled.
	if most > 0 && filled(filepath.Join(dir, "objects"), most) {
		return "", RefusedTooLarge, nil
	}

	// Its words may be another person's, so none of them leaves this step.
	return "", "", fmt.Errorf("git %s: %w", args[0], err)
}

// leaveNoCore has the programs this step starts, which are given the sign-in, leave no core file. A
// write past the limit of a file then fails instead of ending a program by a signal that dumps it, and
// the limit of one byte has the kernel start no handler of a core for any other end; one of none does
// not stop a handler that is a program. A limit held at none already cannot be raised to one.
func leaveNoCore() error {
	signal.Ignore(unix.SIGXFSZ)
	var held unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_CORE, &held); err != nil {
		return err
	}
	one := min(held.Max, 1)

	return unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{Cur: one, Max: one})
}

// filled reports whether a file below dir reached most.
func filled(dir string, most int64) (full bool) {
	_ = filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if info, err := entry.Info(); err == nil && info.Size() >= most {
			full = true
			return fs.SkipAll
		}
		return nil
	})

	return full
}

// remoteRefusal is what a failed git said, as a refusal, and empty for what is none.
func remoteRefusal(out, said string) Refusal {
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(said, w) {
				return true
			}
		}
		return false
	}
	// A porcelain push marks a ref it did not update with "!".
	for line := range strings.Lines(out) {
		if strings.HasPrefix(line, "!\t") {
			return RefusedGitHubPushRejected
		}
	}
	switch {
	case has("Authentication failed", "returned error: 401", "returned error: 403", "Permission to", "could not read Username"):
		return RefusedGitHubRefused
	case has("Repository not found", "returned error: 404", "does not appear to be a git repository"):
		return RefusedGitHubNotFound
	case has("couldn't find remote ref"):
		return RefusedNoBranch
	case has("No space left"):
		return RefusedNoRoom
	case has("fsck error", "did not pass", "bad object"):
		return RefusedBadObject
	case has("unable to access", "Could not resolve", "unexpected disconnect", "the remote end hung up"):
		return RefusedGitHubUnreachable
	default:
		return ""
	}
}

// defaultBranch is the branch the remote's HEAD names, empty where it names none.
func defaultBranch(dir, address, token string) (string, Refusal, error) {
	out, refused, err := remoteGit(dir, address, token, 0, "ls-remote", "--symref", "--", address, "HEAD")
	for line := range strings.Lines(out) {
		if ref, ok := strings.CutPrefix(line, "ref: refs/heads/"); ok {
			name, _, _ := strings.Cut(ref, "\t")
			return name, refused, err
		}
	}

	return "", refused, err
}

// scratchRepository makes a bare repository at dir.
func scratchRepository(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	return gitIn(dir, io.Discard, "init", "--quiet", "--bare")
}

func branchRef(dir, name string) (string, bool) {
	ref := "refs/heads/" + name

	return ref, gitIn(dir, io.Discard, "check-ref-format", ref) == nil
}

func githubDownload(req GitHubDownloadRequest) (answer GitHubDownloadAnswer, err error) {
	if err := scratchRepository(req.Work); err != nil {
		return answer, err
	}
	free, err := freeBytes(req.Work)
	if err != nil {
		return answer, err
	}
	most := min(req.MaxBytes, free-req.MinFree)
	if most <= 0 {
		return GitHubDownloadAnswer{Refused: RefusedNoRoom}, nil
	}
	head, refused, err := defaultBranch(req.Work, req.URL, req.Token)
	if refused != "" || err != nil {
		return GitHubDownloadAnswer{Refused: refused}, err
	}
	var specs []string
	for _, name := range req.Branches {
		ref, ok := branchRef(req.Work, name)
		if !ok {
			return GitHubDownloadAnswer{Refused: RefusedBadName}, nil
		}
		specs = append(specs, "+"+ref+":"+ref)
	}
	if ref, ok := branchRef(req.Work, head); ok {
		specs = append(specs, "+"+ref+":"+ref)
	}
	_, refused, err = remoteGit(req.Work, req.URL, req.Token, most,
		append([]string{"fetch", "--quiet", "--no-tags", "--no-recurse-submodules", "--", req.URL}, specs...)...)
	// The limit was what the disk had left.
	if refused == RefusedTooLarge && most < req.MaxBytes {
		refused = RefusedNoRoom
	}
	if refused != "" || err != nil {
		return GitHubDownloadAnswer{Refused: refused}, err
	}
	var listed bytes.Buffer
	if err := gitIn(req.Work, &listed, "for-each-ref", "--format=%(objectname) %(refname:lstrip=2)", "refs/heads"); err != nil {
		return answer, err
	}
	for line := range strings.Lines(listed.String()) {
		commit, name, ok := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		if ok {
			answer.Branches = append(answer.Branches, GitHubBranch{Name: name, Commit: commit})
		}
		if name == head {
			answer.DefaultBranch = head
		}
	}
	if len(answer.Branches) == 0 {
		return GitHubDownloadAnswer{Refused: RefusedNoBranch}, nil
	}
	var files int64
	if answer.DefaultBranch != "" {
		files, err = treeBytes(req.Work, "refs/heads/"+head, req.MaxBytes)
		if errors.Is(err, errTooMuch) {
			return GitHubDownloadAnswer{Refused: RefusedTooLarge}, nil
		}
		if err != nil {
			return answer, err
		}
	}
	size, refused, err := writeBundle(req.Work, "--branches", BundleRequest{Out: req.Out, MaxBytes: req.MaxBytes, MinFree: req.MinFree})
	if refused != "" || err != nil {
		return GitHubDownloadAnswer{Refused: refused}, err
	}
	answer.Bytes = size + files

	return answer, nil
}

// below is the path of folder below home, where no link and no file leads to it, and whether it is
// there.
func below(home, folder string) (dir string, there, ok bool) {
	if !filepath.IsLocal(folder) || filepath.Clean(folder) == "." {
		return "", false, false
	}
	dir = home
	there = true
	for _, part := range strings.Split(filepath.Clean(folder), string(filepath.Separator)) {
		dir = filepath.Join(dir, part)
		if !there {
			continue
		}
		info, err := os.Lstat(dir)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			there = false
		case err != nil || !info.IsDir():
			return "", false, false
		}
	}

	return dir, there, true
}

// remoteRefs is where a fetch writes the branches of a bundle.
const remoteRefs = "+refs/heads/*:refs/remotes/origin/*"

func githubApply(req GitHubApplyRequest) (answer GitHubApplyAnswer, err error) {
	temp := filepath.Join(req.Home, req.Temp)
	if req.Drop {
		return answer, errors.Join(os.RemoveAll(temp), os.RemoveAll(temp+checkSuffix))
	}
	dir, there, ok := below(req.Home, req.Folder)
	if !ok {
		return GitHubApplyAnswer{Refused: RefusedNoRepository}, nil
	}
	_, held := repository(req.Home, req.Folder)
	if there && !held {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			return GitHubApplyAnswer{Refused: RefusedNoRepository}, err
		}
	}
	size, refused, err := arrived(req.Bundle, req.MaxBytes)
	if err != nil || refused != "" {
		return GitHubApplyAnswer{Refused: refused}, err
	}
	free, err := freeBytes(req.Home)
	if err != nil {
		return answer, err
	}
	need := 2 * size
	if !held {
		need = size + req.Bytes
	}
	if free-need < req.MinFree {
		return GitHubApplyAnswer{Refused: RefusedNoRoom}, nil
	}
	sound, err := soundObjects(req.Bundle, temp+checkSuffix)
	if err != nil || !sound {
		if err == nil {
			answer.Refused = RefusedBadObject
		}
		return answer, err
	}
	// The home's setting does not have a fetch of some branches remove the others.
	fetch := []string{"fetch", "--quiet", "--no-tags", "--no-prune", "--no-recurse-submodules", "--atomic", "--", req.Bundle, remoteRefs}
	if held {
		clash, err := branchClash(dir, req.Bundle)
		if err != nil || clash {
			if clash {
				answer.Refused = RefusedGitHubBranchClash
			}
			return answer, err
		}
		return answer, gitIn(dir, io.Discard, fetch...)
	}
	if err := os.Mkdir(temp, 0o700); err != nil {
		return answer, err
	}
	// Nothing of a clone stays unless it took its name.
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(temp))
		}
	}()
	steps := [][]string{{"init", "--quiet"}, {"remote", "add", "origin", req.Origin}, fetch}
	if head := req.DefaultBranch; head != "" {
		steps = append(steps,
			[]string{"symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/" + head},
			[]string{"checkout", "--quiet", "--no-recurse-submodules", "-B", head, "--track", "origin/" + head})
	}
	for _, step := range steps {
		if err := gitIn(temp, io.Discard, step...); err != nil {
			return answer, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return answer, err
	}

	// It takes the place of an empty folder, and of nothing else.
	return answer, os.Rename(temp, dir)
}

// branchClash reports whether a branch of the bundle lies over or under the name of one the
// repository at dir holds of the remote, which git cannot keep beside it.
func branchClash(dir, bundle string) (bool, error) {
	var held, coming bytes.Buffer
	if err := gitIn(dir, &held, "for-each-ref", "--format=%(refname:lstrip=3)", "refs/remotes/origin"); err != nil {
		return false, err
	}
	if err := gitIn(dir, &coming, "bundle", "list-heads", "--", bundle); err != nil {
		return false, err
	}
	for line := range strings.Lines(coming.String()) {
		_, name, ok := strings.Cut(strings.TrimSuffix(line, "\n"), " refs/heads/")
		if !ok {
			continue
		}
		for old := range strings.Lines(held.String()) {
			old = strings.TrimSuffix(old, "\n")
			if strings.HasPrefix(old, name+"/") || strings.HasPrefix(name, old+"/") {
				return true, nil
			}
		}
	}

	return false, nil
}

func githubUpload(req GitHubUploadRequest) (answer GitHubUploadAnswer, err error) {
	if err := scratchRepository(req.Work); err != nil {
		return answer, err
	}
	ref, ok := branchRef(req.Work, req.Branch)
	if !ok {
		return GitHubUploadAnswer{Refused: RefusedBadName}, nil
	}
	size, refused, err := arrived(req.Bundle, req.MaxBytes)
	if err != nil || refused != "" {
		return GitHubUploadAnswer{Refused: refused}, err
	}
	free, err := freeBytes(req.Work)
	if err != nil {
		return answer, err
	}
	if free-2*size < req.MinFree {
		return GitHubUploadAnswer{Refused: RefusedNoRoom}, nil
	}
	sound, err := soundObjects(req.Bundle, req.Work+checkSuffix)
	if err != nil || !sound {
		if err == nil {
			answer.Refused = RefusedBadObject
		}
		return answer, err
	}
	if err := gitIn(req.Work, io.Discard, "fetch", "--quiet", "--no-tags", "--", req.Bundle, ref+":"+ref); err != nil {
		return answer, err
	}
	// A branch can move while it is bundled: what is pushed is the commit the caller answers.
	at, err := gitLine(req.Work, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return answer, err
	}
	if at != req.Commit {
		return GitHubUploadAnswer{Refused: RefusedGitHubPushRejected}, nil
	}
	head, refused, err := defaultBranch(req.Work, req.URL, req.Token)
	if refused != "" || err != nil {
		return GitHubUploadAnswer{Refused: refused}, err
	}
	if head == req.Branch {
		return GitHubUploadAnswer{Refused: RefusedGitHubDefaultBranch}, nil
	}
	push := []string{"push", "--porcelain", "--no-follow-tags", "--no-recurse-submodules"}
	if req.Replaces != "" {
		push = append(push, "--force-with-lease="+ref+":"+req.Replaces)
	}
	_, refused, err = remoteGit(req.Work, req.URL, req.Token, 0, append(push, "--", req.URL, ref+":"+ref)...)

	return GitHubUploadAnswer{Refused: refused}, err
}
