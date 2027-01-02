package githubread_test

import (
	"encoding/json"
	"net/http"
	"strconv"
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
	at := func(ref, kind, sha string) object {
		return object{"ref": ref, "object": object{"type": kind, "sha": sha}}
	}
	g.rest = map[string]any{
		"/repos/O/R":                    object{"id": home, "full_name": "O/R", "default_branch": "main"},
		"/repos/O/R/git/ref/heads/main": at("refs/heads/main", "commit", master),
		"/repos/O/R/git/ref/heads/side": at("refs/heads/side", "commit", head),
		"/repos/O/R/git/ref/tags/v1":    at("refs/tags/v1", "tag", tagged),
		"/repos/O/R/git/tags/" + tagged: at("", "commit", head),
		"/repos/O/R/branches":           []object{{"name": "main", "commit": object{"sha": master}}},
		"/repos/O/R/tags":               []object{{"name": "v1", "commit": object{"sha": head}}},
		"/repos/O/R/labels":             []object{{"name": "bug"}},
	}
	g.raw = map[string]string{
		"/repos/O/R/contents/a.go":                    "hello",
		"/repos/O/R/compare/" + master + "..." + head: "the diff",
	}
	g.answers = map[string]http.HandlerFunc{"/graphql": g.objects(map[string]object{
		"":     {"tree": object{"entries": []object{entry("a.go", 0o100644, 5)}}},
		"a.go": {"file": object{"mode": 0o100644, "size": 5}},
		"dir": {"file": object{"mode": 0o040000, "object": object{"entries": []object{
			entry("run", 0o100755, 3), entry("link", 0o120000, 4), entry("mod", 0o160000, 0),
		}}}},
		"link":   {"file": object{"mode": 0o120000, "size": 4}},
		"mod":    {"file": object{"mode": 0o160000}},
		"absent": {"file": nil},
	})}
	g.asked = nil
	return g, s
}

func entry(name string, mode, size int) object {
	return object{"name": name, "mode": mode, "size": size}
}

// objects answers a question of a commit's tree by the path it asks of,
// and one of anything else with the list.
func (g *github) objects(paths map[string]object) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var asked struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&asked)
		list := g.list
		if strings.Contains(asked.Query, "tree {") || strings.Contains(asked.Query, "file(path:") {
			at, _ := asked.Variables["path"].(string)
			list = paths[at]
		}
		_ = json.NewEncoder(w).Encode(object{"data": object{"repository": object{
			"databaseId": g.id, "nameWithOwner": "O/R", "list": list,
		}}})
	}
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

func TestRead_GivesOfALinkASubmoduleAndABinaryFileTheKindAlone(t *testing.T) {
	g, s := repo(t)
	g.set(func() { g.raw["/repos/O/R/contents/a.go"] = "he\x00llo" })
	of := func(path string) []githubread.Entry {
		a, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartFile, Path: path})
		assert.Empty(t, a.Content, path)
		return a.Entries
	}

	assert.Equal(t, []githubread.Entry{
		{Path: "dir/run", Type: "file", Size: 3}, {Path: "dir/link", Type: "symlink"},
		{Path: "dir/mod", Type: "submodule"},
	}, of("dir"))
	g.set(func() { g.asked = nil })
	assert.Equal(t, []githubread.Entry{{Path: "link", Type: "symlink"}}, of("link"))
	assert.Equal(t, []githubread.Entry{{Path: "mod", Type: "submodule"}}, of("mod"))
	for _, path := range g.asked {
		assert.NotContains(t, path, "/contents", "GitHub follows a link it is asked the content of")
	}
	assert.Equal(t, []githubread.Entry{{Path: "a.go", Type: "binary", Size: 5}}, of("a.go"))
	g.set(func() { g.raw["/repos/O/R/contents/a.go"] = "\xff\xfe" })
	assert.Equal(t, githubread.TypeBinary, of("a.go")[0].Type)
}

func TestRead_SaysWhereAFolderOrADiffHoldsMore(t *testing.T) {
	g, s := repo(t)
	var many []object
	for i := range 1001 {
		many = append(many, entry(strconv.Itoa(i), 0o100644, 1))
	}
	g.set(func() {
		g.answers["/graphql"] = g.objects(map[string]object{"": {"tree": object{"entries": many}}})
		g.raw["/repos/O/R/compare/"+master+"..."+head] = strings.Repeat("a", 4<<20+1)
	})

	folder, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartFile})
	diff, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartCompare, Base: "main", Ref: "side"})

	assert.Len(t, folder.Entries, 1000)
	assert.True(t, folder.Truncated)
	assert.True(t, diff.Truncated)
}

func TestRead_NamesNothingOutsideTheRepository(t *testing.T) {
	g, s := repo(t)
	for _, q := range []githubread.RepositoryQuery{
		{Ref: "someone:main"}, {Ref: "../../pulls/1"}, {Ref: "main~1"}, {Ref: "a//b"},
		{Ref: head}, {Ref: strings.Repeat("A", 40)}, {Ref: "refs/heads/main"}, {Ref: "refs/pull/5/head"},
		{Base: "someone:main", Part: githubread.PartCompare}, {Base: head, Part: githubread.PartCompare},
		{Path: "../../other/repo"}, {Path: "a/./b"},
	} {
		q.Repository = "o/r"
		if q.Part == "" {
			q.Part = githubread.PartFile
		}
		g.set(func() { g.asked = nil })

		_, err := s.Read(t.Context(), "mira", q)

		require.Error(t, err, q)
		assert.Equal(t, []string{"/repos/O/R"}, g.asked, q)
	}
}

func TestRead_TakesOnlyACommitThatABranchOrTagNames(t *testing.T) {
	g, s := repo(t)
	g.set(func() {
		g.rest["/repos/O/R/git/ref/tags/tree"] = object{"ref": "refs/tags/tree", "object": object{"type": "tree", "sha": head}}
	})

	for _, ref := range []string{"tree", head} {
		_, err := s.Read(t.Context(), "mira", githubread.RepositoryQuery{
			Repository: "o/r", Part: githubread.PartFile, Ref: ref,
		})

		require.Error(t, err, ref)
	}
	assert.NotContains(t, g.asked, "/graphql")
}

func TestRead_TakesOnlyTheRefOfTheExactName(t *testing.T) {
	g, s := repo(t)
	g.set(func() {
		g.rest["/repos/O/R/git/ref/heads/pull/5/head"] = object{
			"ref": "refs/pull/5/head", "object": object{"type": "commit", "sha": head},
		}
	})

	_, err := s.Read(t.Context(), "mira", githubread.RepositoryQuery{
		Repository: "o/r", Part: githubread.PartFile, Ref: "pull/5/head",
	})

	require.Error(t, err)
}

func TestRead_EscapesANameInTheAddress(t *testing.T) {
	g, s := repo(t)

	_, err := s.Read(t.Context(), "mira", githubread.RepositoryQuery{
		Repository: "o/r", Part: githubread.PartFile, Ref: "a/%2e%2e",
	})

	require.Error(t, err)
	assert.Contains(t, g.asked, "/repos/O/R/git/ref/heads/a/%2e%2e")
}

func TestRead_ComparesTheCommitsOfTwoNames(t *testing.T) {
	_, s := repo(t)

	a, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartCompare, Base: "main", Ref: "side"})

	assert.Equal(t, "the diff", a.Diff)
}

func TestRead_GivesAHistorysMessagesByWritersAlone(t *testing.T) {
	g, s := repo(t)
	by := func(message string, authors ...string) object {
		return commitBy(message, authors...)["commit"].(object)
	}
	merge := by("of a merge", "alice")
	merge["parents"] = object{"totalCount": 2}
	g.list = object{"history": nodes(by("of a writer", "alice"), by("of a stranger", "mallory"),
		by("shared with a stranger", "alice", "mallory"), merge)}

	a, written := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartHistory})

	require.Len(t, a.Commits, 1)
	assert.Equal(t, "of a writer", a.Commits[0].Body)
	assert.Equal(t, []githubread.Hidden{
		{Count: 1, Reason: githubread.Untold}, {Count: 2, Reason: githubread.ByOthers},
	}, a.Hidden)
	assert.NotContains(t, written, "stranger")
}

func TestRead_GivesAReleasesNamesWhereItsAuthorMayWriteAndNeverItsText(t *testing.T) {
	g, s := repo(t)
	release := func(tag, who string) object {
		return object{"tag_name": tag, "name": "name by " + who, "body": "notes of " + who,
			"author": object{"type": "User", "login": who}, "assets": []object{{"name": "file by " + who, "size": 1}}}
	}
	g.set(func() { g.rest["/repos/O/R/releases"] = []object{release("v2", "alice"), release("v1", "mallory")} })

	a, written := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartReleases})

	require.Len(t, a.Releases, 2)
	assert.Equal(t, "name by alice", a.Releases[0].Name)
	assert.Len(t, a.Releases[0].Assets, 1)
	assert.Equal(t, "v1", a.Releases[1].Tag)
	assert.NotContains(t, written, "mallory")
	assert.NotContains(t, written, "notes of")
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
	g.set(func() { g.raw["/repos/O/R/contents/a.go"] = whole })

	first, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartFile, Path: "a.go"})
	second, _ := readRepo(t, s, githubread.RepositoryQuery{Part: githubread.PartFile, Path: "a.go", After: first.Next})

	assert.Equal(t, whole, first.Content+second.Content)
	assert.Empty(t, second.Next)
}
