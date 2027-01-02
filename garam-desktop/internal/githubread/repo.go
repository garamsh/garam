package githubread

import (
	"context"
	"time"
)

// Repositories reads a picked repository's own branches and tags: what
// stands in them, their history, and its releases and labels.
type Repositories interface {
	Read(ctx context.Context, bot string, q RepositoryQuery) (RepositoryAnswer, error)
}

// RepositoryPart is what of a repository is read.
type RepositoryPart string

// The parts.
const (
	PartFile     RepositoryPart = "file"
	PartHistory  RepositoryPart = "history"
	PartCompare  RepositoryPart = "compare"
	PartBranches RepositoryPart = "branches"
	PartTags     RepositoryPart = "tags"
	PartReleases RepositoryPart = "releases"
	PartLabels   RepositoryPart = "labels"
)

// RepositoryQuery is one read. Ref and Base name a branch or a tag of
// the repository, never a commit: GitHub serves a fork's commits by the
// same address. Ref left out is the default branch.
type RepositoryQuery struct {
	Repository string
	Part       RepositoryPart
	Ref, Base  string
	// Path is the file or folder of PartFile, the root if left out.
	Path  string
	After string
}

// The kinds of an entry.
const (
	TypeFile      = "file"
	TypeDir       = "dir"
	TypeSymlink   = "symlink"
	TypeSubmodule = "submodule"
	TypeBinary    = "binary"
	// TypeOther is an entry of a mode garam does not know.
	TypeOther = "other"
)

// Entry is one thing in a folder. Of a link, a submodule or a binary
// file no more than this is given.
type Entry struct {
	Path string `json:"path"`
	Type string `json:"type"`
	Size int    `json:"size,omitempty"`
}

// Named is a branch or a tag with its commit.
type Named struct {
	Name string `json:"name"`
	SHA  string `json:"sha"`
}

// Release is a release. Its own text is never given: GitHub words one
// from the titles of pull requests, whoever wrote them. Its name and its
// files' names are empty where its author may not write.
type Release struct {
	Tag        string     `json:"tag"`
	Name       string     `json:"name,omitempty"`
	Draft      bool       `json:"draft,omitempty"`
	Prerelease bool       `json:"prerelease,omitempty"`
	Published  *time.Time `json:"published,omitempty"`
	Assets     []Asset    `json:"assets,omitempty"`
}

// Asset is a file of a release.
type Asset struct {
	Name string `json:"name"`
	Size int    `json:"size"`
}

// RepositoryAnswer is what a read of a repository is answered.
type RepositoryAnswer struct {
	Default  string    `json:"defaultBranch,omitempty"`
	Entries  []Entry   `json:"entries,omitempty"`
	Content  string    `json:"content,omitempty"`
	Diff     string    `json:"diff,omitempty"`
	Commits  []Post    `json:"commits,omitempty"`
	Names    []Named   `json:"names,omitempty"`
	Releases []Release `json:"releases,omitempty"`
	Labels   []string  `json:"labels,omitempty"`
	// Truncated says there is more of the diff or the folder than garam
	// reads, which no next piece gives.
	Truncated bool     `json:"truncated,omitempty"`
	Next      string   `json:"next,omitempty"`
	Hidden    []Hidden `json:"hidden,omitempty"`
}
