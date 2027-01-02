package hostworkspace

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// Clone asks for a repository of one workspace's home as a clone in
// another's (ADR 0158).
type Clone struct {
	Folder string // the repository, below the source's DataPath
	Branch string // the one branch the clone holds
	Name   string // the clone's folder, below the worker's DataPath
	// Labels are the worker's, LabelBotName and LabelBotUID, for one
	// that never ran: its folder is made for the clone to be in.
	Labels map[string]string
}

// Generation names what a workspace's folder was when it was checked. It is
// another once the workspace started, or a copy reached the folder.
type Generation string

// Cloned is what a clone was made of.
type Cloned struct {
	Base string // the commit it begins at
}

// Bring asks for a branch or files of a clone in a worker's home to be
// brought to the home the clone was made of (ADR 0158).
type Bring struct {
	Clone  string   // the clone's name
	Branch string   // the clone's branch, or
	Files  []string // files of the clone, below it
	// As names what arrives: the branch worker/As of the repository the
	// clone was made of, or the folder from-workers/As of the home.
	As string
}

// Brought is what was brought back.
type Brought struct {
	Base   string // the commit the clone was made at
	Commit string // the branch's, and empty for files
}

// fromWorkers is the folder of a home that files arrive in, and maxFiles
// the most of them at once.
const (
	fromWorkers = "from-workers"
	maxFiles    = 256
)

func (b Bring) valid() error {
	switch {
	case !validCloneName(b.Clone) || !validCloneName(b.As):
		return fmt.Errorf("%w: no name of a clone", v1alpha1.ErrInvalid)
	case (b.Branch == "") == (len(b.Files) == 0):
		return fmt.Errorf("%w: a branch or files are brought back", v1alpha1.ErrInvalid)
	case len(b.Files) > maxFiles:
		return fmt.Errorf("%w: over %d files", v1alpha1.ErrInvalid, maxFiles)
	}
	for _, f := range b.Files {
		// A .git that arrived would be a repository with settings and
		// hooks of the worker's, which the source's git would follow.
		git := slices.ContainsFunc(strings.Split(f, "/"), func(part string) bool { return strings.EqualFold(part, ".git") })
		// Files that make a folder with a HEAD can make it a repository
		// with no .git.
		head := slices.ContainsFunc(strings.Split(f, "/"), func(part string) bool { return strings.EqualFold(part, "HEAD") })
		if !filepath.IsLocal(f) || filepath.Clean(f) != f || f == "." || git || head {
			return fmt.Errorf("%w: %q is no file of a clone to bring", v1alpha1.ErrInvalid, f)
		}
	}

	return nil
}

// copies holds off the removal of a workspace while a copy reaches its
// folder, and cancels the copy when the removal comes.
type copies struct {
	mu    sync.Mutex
	named map[v1alpha1.Name]*copyLock
}

type copyLock struct {
	sync.RWMutex
	removed context.Context //nolint:containedctx // done once a removal came
	remove  context.CancelFunc
}

func (c *copies) of(name v1alpha1.Name) *copyLock {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.named[name]
	if l == nil {
		l = &copyLock{}
		l.removed, l.remove = context.WithCancel(context.Background())
		if c.named == nil {
			c.named = map[v1alpha1.Name]*copyLock{}
		}
		c.named[name] = l
	}

	return l
}

// begin holds the worker's folder alone and the source's beside other
// copies from it. from is what holds the source's, another provider's
// where the two differ. The context ends when either is to be removed.
func (c *copies) begin(ctx context.Context, worker v1alpha1.Name, from *copies, source v1alpha1.Name) (context.Context, func(), error) {
	if worker == source {
		return nil, nil, fmt.Errorf("%w: a workspace copies to another", v1alpha1.ErrInvalid)
	}
	w, s := c.of(worker), from.of(source)
	// In the order of the names, so that two copies each way wait for none.
	if source < worker {
		s.RLock()
		w.Lock()
	} else {
		w.Lock()
		s.RLock()
	}
	ctx, cancel := context.WithCancel(ctx)
	stopW, stopS := context.AfterFunc(w.removed, cancel), context.AfterFunc(s.removed, cancel)
	done := func() {
		stopW()
		stopS()
		cancel()
		s.RUnlock()
		w.Unlock()
	}
	if w.removed.Err() != nil || s.removed.Err() != nil {
		done()
		return nil, nil, v1alpha1.ErrNotFound
	}

	return ctx, done, nil
}

// alone holds the folder of name against every copy and its removal. The context ends when it is to
// be removed, and the wait for the folder ends with it.
func (c *copies) alone(ctx context.Context, name v1alpha1.Name) (context.Context, func(), error) {
	l := c.of(name)
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(l.removed, cancel)
	if err := lockIn(ctx, &l.RWMutex); err != nil {
		stop()
		cancel()
		if l.removed.Err() != nil {
			return nil, nil, v1alpha1.ErrNotFound
		}
		return nil, nil, err
	}
	done := func() {
		stop()
		cancel()
		l.Unlock()
	}
	if l.removed.Err() != nil {
		done()
		return nil, nil, v1alpha1.ErrNotFound
	}

	return ctx, done, nil
}

// remove cancels the copies of name and waits for them to end. The caller
// removes the folder and then calls what remove answers.
func (c *copies) remove(name v1alpha1.Name) func() {
	l := c.of(name)
	l.remove()
	l.Lock()

	return func() {
		c.mu.Lock()
		delete(c.named, name)
		c.mu.Unlock()
		l.Unlock()
	}
}

// The refusals of a clone and of a bringing back, beside v1alpha1.ErrInvalid.
var (
	ErrNoRepository = errors.New("the folder holds no repository")
	ErrNoBranch     = errors.New("the repository has no such branch")
	ErrCloneExists  = errors.New("the name is taken")
	ErrCloneTooBig  = errors.New("the branch is too large to copy")
	ErrNoRoom       = errors.New("the disk has too little room")
	ErrIncomplete   = errors.New("the repository does not hold the branch's whole history")
	ErrNoClone      = errors.New("no such clone of this repository was made")
	ErrCheckedOut   = errors.New("the branch is checked out")
	ErrRewritten    = errors.New("the branch's history was rewritten")
	ErrNoFile       = errors.New("no such file, or a link leads to it")
	ErrRunning      = errors.New("the workspace is not stopped")
	ErrBadObject    = errors.New("the branch holds an object that git refuses")
	ErrChanged      = errors.New("the workspace's folder may have changed since it was checked")
)

const (
	// maxBundle is the most one bundle is, and minFree what a copy leaves
	// free on the disk.
	maxBundle = 4 << 30
	minFree   = 5 << 30
)

// commitID is a commit's name. A step's answer is a Bot's to shape, and
// this one becomes an argument of git over another Bot's repository.
var commitID = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// checked is err, or why the answer of a bundling step is not one to act
// on.
func checked(base string, bytes int64, err error) error {
	if err == nil && (!commitID.MatchString(base) || bytes < 0) {
		return errors.New("the copy's first step answered no commit")
	}

	return err
}

// cloneName is a folder of its own in a home: one part, which hides
// nothing and is none of the folders an adapter keeps there.
var cloneName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,99}$`)

func validCloneName(name string) bool {
	switch name {
	case workFolder, "tasks", "memory", fromWorkers:
		return false
	}

	return cloneName.MatchString(name)
}

// scpOrigin is the form of an address that names a host and no scheme.
var scpOrigin = regexp.MustCompile(`^(?:[^/@:]*(?::[^/@]*)?@)?([A-Za-z0-9][A-Za-z0-9.-]+:[^:].*)$`)

// bareOrigin is address without the user and password in it, and empty
// where it names no repository elsewhere: a path of the source's home, or
// a helper, which git would run.
func bareOrigin(address string) string {
	if strings.Contains(address, "::") {
		return ""
	}
	if !strings.Contains(address, "://") {
		if m := scpOrigin.FindStringSubmatch(address); m != nil {
			return m[1]
		}
		return ""
	}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return ""
	}
	switch u.Scheme {
	case "http", "https", "ssh", "git":
	default:
		return ""
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""

	return u.String()
}
