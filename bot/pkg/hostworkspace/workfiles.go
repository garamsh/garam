package hostworkspace

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// Clone asks for a repository of one workspace's home as a clone in
// another's (ADR 0158).
type Clone struct {
	Folder string // the repository, below the source's DataPath
	Branch string // the one branch the clone holds
	Name   string // the clone's folder, below the worker's DataPath
}

// Cloned is what a clone was made of.
type Cloned struct {
	Base string // the commit it begins at
}

// The refusals of a clone, beside v1alpha1.ErrInvalid.
var (
	ErrNoRepository = errors.New("the folder holds no repository")
	ErrNoBranch     = errors.New("the repository has no such branch")
	ErrCloneExists  = errors.New("the name is taken")
	ErrCloneTooBig  = errors.New("the branch is too large to copy")
	ErrNoRoom       = errors.New("the disk has too little room")
	ErrBadObject    = errors.New("the branch holds an object that git refuses")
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
	case workFolder, "tasks", "memory", "from-workers":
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
