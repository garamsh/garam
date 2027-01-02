package githubread_test

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/githubread"
)

// repo is a hub and GitHub with a branch main, a branch side and an
// annotated tag v1.
func repo(t *testing.T) (*github, githubread.Service) {
	t.Helper()
	g, s := open(t)
	at := func(kind, sha string) object { return object{"object": object{"type": kind, "sha": sha}} }
	g.rest = map[string]any{
		"/repos/O/R":                    object{"id": home, "full_name": "O/R", "default_branch": "main"},
		"/repos/O/R/git/ref/heads/main": at("commit", master),
		"/repos/O/R/git/ref/heads/side": at("commit", head),
		"/repos/O/R/git/ref/tags/v1":    at("tag", tagged),
		"/repos/O/R/git/tags/" + tagged: at("commit", head),
		"/repos/O/R/contents":           []object{{"path": "a.go", "type": "file", "size": 5}},
		"/repos/O/R/contents/a.go": object{"type": "file", "encoding": "base64",
			"content": base64.StdEncoding.EncodeToString([]byte("hello"))},
		"/repos/O/R/branches": []object{{"name": "main", "commit": object{"sha": master}}},
		"/repos/O/R/tags":     []object{{"name": "v1", "commit": object{"sha": head}}},
		"/repos/O/R/labels":   []object{{"name": "bug"}},
	}
	g.raw = map[string]string{"/repos/O/R/compare/" + master + "..." + head: "the diff"}
	g.asked = nil
	return g, s
}

const tagged = "3333333333333333333333333333333333333333"

func readRepo(t *testing.T, s githubread.Service, q githubread.RepositoryQuery) (githubread.RepositoryAnswer, string) {
	t.Helper()
	q.Repository = "o/r"
	a, err := s.Read(t.Context(), "mira", q)
	require.NoError(t, err)
	written, err := json.Marshal(a)
	require.NoError(t, err)
	return a, string(written)
}

func TestRead_GivesAFolderAndAFileOfABranchOrATag(t *testing.T) {
	_, s := repo(t)

	folder, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartFile})
	file, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartFile, Ref: "v1", Path: "a.go"})

	assert.Equal(t, []githubread.Entry{{Path: "a.go", Type: "file", Size: 5}}, folder.Entries)
	assert.Equal(t, "hello", file.Content)
	assert.Equal(t, "main", file.Default)
}

func TestRead_NamesNothingOutsideTheRepository(t *testing.T) {
	g, s := repo(t)
	for _, q := range []githubread.RepositoryQuery{
		{Ref: "someone:main"}, {Ref: "../../pulls/1"}, {Ref: "main~1"}, {Ref: "a//b"},
		{Path: "../../other/repo"}, {Path: "a/./b"},
	} {
		q.Repository, q.Part = "o/r", githubread.PartFile
		g.set(func() { g.asked = nil })

		_, err := s.Read(t.Context(), "mira", q)

		require.Error(t, err, q)
		assert.Equal(t, []string{"/repos/O/R"}, g.asked, q)
	}
}

func TestRead_TakesOnlyACommitThatABranchOrTagNames(t *testing.T) {
	g, s := repo(t)
	g.set(func() {
		g.rest["/repos/O/R/git/ref/tags/tree"] = object{"object": object{"type": "tree", "sha": head}}
	})

	for _, ref := range []string{"tree", head} {
		_, err := s.Read(t.Context(), "mira", githubread.RepositoryQuery{
			Repository: "o/r", Part: githubread.PartFile, Ref: ref,
		})

		require.Error(t, err, ref)
	}
	assert.NotContains(t, g.asked, "/repos/O/R/contents")
}

func TestRead_ComparesTheCommitsOfTwoNames(t *testing.T) {
	_, s := repo(t)

	a, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartCompare, Base: "main", Ref: "side"})

	assert.Equal(t, "the diff", a.Diff)
}

func TestRead_GivesAHistorysMessagesByWritersAlone(t *testing.T) {
	g, s := repo(t)
	by := func(message, who string) object {
		return object{"message": message, "author": object{"user": user(who)}, "committer": object{"user": user(who)}}
	}
	g.list = object{"history": nodes(by("of a writer", "alice"), by("of a stranger", "mallory"))}

	a, written := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartHistory})

	require.Len(t, a.Commits, 1)
	assert.Equal(t, "of a writer", a.Commits[0].Body)
	assert.Equal(t, []githubread.Hidden{{Count: 1, Reason: githubread.ByOthers}}, a.Hidden)
	assert.NotContains(t, written, "stranger")
}

func TestRead_GivesAReleasesWordsWhereItsAuthorMayWrite(t *testing.T) {
	g, s := repo(t)
	release := func(tag, who string) object {
		return object{"tag_name": tag, "name": "name by " + who, "body": "body by " + who,
			"author": object{"type": "User", "login": who}, "assets": []object{{"name": "file by " + who, "size": 1}}}
	}
	g.set(func() { g.rest["/repos/O/R/releases"] = []object{release("v2", "alice"), release("v1", "mallory")} })

	a, written := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartReleases})

	require.Len(t, a.Releases, 2)
	assert.Equal(t, "body by alice", a.Releases[0].Body)
	assert.Len(t, a.Releases[0].Assets, 1)
	assert.Equal(t, "v1", a.Releases[1].Tag)
	assert.NotContains(t, written, "mallory")
}

func TestRead_ListsBranchesTagsAndLabels(t *testing.T) {
	_, s := repo(t)

	branches, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartBranches})
	tags, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartTags})
	labels, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartLabels})

	assert.Equal(t, []githubread.Named{{Name: "main", SHA: master}}, branches.Names)
	assert.Equal(t, []githubread.Named{{Name: "v1", SHA: head}}, tags.Names)
	assert.Equal(t, []string{"bug"}, labels.Labels)
}

func TestRead_ReadsALongFileInPieces(t *testing.T) {
	g, s := repo(t)
	whole := strings.Repeat("가", 30_000)
	g.set(func() {
		g.rest["/repos/O/R/contents/a.go"] = object{"type": "file", "encoding": "base64",
			"content": base64.StdEncoding.EncodeToString([]byte(whole))}
	})

	first, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartFile, Path: "a.go"})
	second, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartFile, Path: "a.go", After: first.Next})

	assert.Equal(t, whole, first.Content+second.Content)
	assert.Empty(t, second.Next)
}
