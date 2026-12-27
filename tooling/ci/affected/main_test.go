package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// repository is a scratch repository laid out as this one is: two Go
// modules in go.work, one requiring the other; a pnpm package depending
// on the first through the table; a folder no module owns.
type repository struct {
	t    *testing.T
	root string
}

func newRepository(t *testing.T) repository {
	t.Helper()
	r := repository{t: t, root: t.TempDir()}
	for path, content := range map[string]string{
		"tooling/ci/modules":  "# A comment, and a blank line after it.\n\nlib\napp\nweb lib\ntooling\n",
		"go.work":             "go 1.27\n\nuse (\n\t./app\n\t./lib\n\t./bot\n)\n",
		"pnpm-workspace.yaml": "packages:\n  - web\n",
		"lib/go.mod":          "module example.com/lib\n\ngo 1.27\n",
		"app/go.mod":          "module example.com/app\n\ngo 1.27\n\nrequire example.com/lib v0.0.0\nrequire github.com/garamsh/garam/bot/api v0.0.0\n",
		"bot/go.mod":          "module example.com/bot\n\ngo 1.27\n",
		"web/package.json":    "{\n  \"name\": \"web\",\n  \"private\": true\n}\n",
		"lib/Makefile":        "ci:\n",
		"app/Makefile":        "ci:\n",
		"web/Makefile":        "ci:\n",
		"tooling/Makefile":    "ci:\n",
		"lib/lib.go":          "package lib\n",
		"app/main.go":         "package main\n",
		"web/index.ts":        "export {};\n",
		"bot/bot.go":          "package bot\n",
		"bot/api/api.go":      "package api\n",
		"docs/README.md":      "# Docs\n",
		"Makefile":            "all:\n",
	} {
		r.write(path, content)
	}
	r.git("init", "-q")
	r.commit()
	return r
}

func (r repository) write(path, content string) {
	r.t.Helper()
	full := filepath.Join(r.root, path)
	require.NoError(r.t, os.MkdirAll(filepath.Dir(full), 0o755))
	f, err := os.OpenFile(full, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	require.NoError(r.t, err)
	_, err = f.WriteString(content)
	require.NoError(r.t, err)
	require.NoError(r.t, f.Close())
}

func (r repository) git(args ...string) {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@invalid"}, args...)...)
	cmd.Dir = r.root
	out, err := cmd.CombinedOutput()
	require.NoError(r.t, err, "git %v: %s", args, out)
}

func (r repository) commit() {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-qm", "change")
}

// change commits a line appended to each path.
func (r repository) change(paths ...string) {
	r.t.Helper()
	for _, p := range paths {
		r.write(p, "// changed\n")
	}
	r.commit()
}

// selected runs the selection against the commit before, and returns
// the lines printed and what the output file holds.
func (r repository) selected(req request) (lines []string, written string) {
	r.t.Helper()
	if req.base == "" {
		req.base = "HEAD~1"
	}
	req.ownJob = []string{"web"}
	req.output = filepath.Join(r.t.TempDir(), "github-output")
	var stdout strings.Builder
	require.NoError(r.t, affected(r.root, req, &stdout))
	content, err := os.ReadFile(req.output)
	require.NoError(r.t, err)
	return strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n"), string(content)
}

// modules returns the "  module: reason" lines, which say what was
// selected and, by what is absent, what was not.
func modules(lines []string) []string {
	found := []string{}
	for _, l := range lines {
		if strings.HasPrefix(l, "  ") {
			found = append(found, strings.TrimSpace(l))
		}
	}
	return found
}

func TestSelection(t *testing.T) {
	cases := []struct {
		name  string
		paths []string
		want  []string
		lines []string
	}{
		{
			name:  "a module's file selects it alone",
			paths: []string{"app/main.go"},
			want:  []string{"app: changed (app/main.go)"},
			lines: []string{"affected: 1 of 4 modules", "affected: package — changed (app/main.go)"},
		},
		{
			name:  "a module selects those depending on it",
			paths: []string{"lib/lib.go"},
			want:  []string{"lib: changed (lib/lib.go)", "app: depends on lib", "web: depends on lib"},
			lines: []string{"affected: 3 of 4 modules"},
		},
		{
			name:  "a root file selects every module",
			paths: []string{"go.work"},
			want:  []string{"lib: root file go.work", "app: root file go.work", "web: root file go.work", "tooling: root file go.work"},
			lines: []string{"affected: 4 of 4 modules"},
		},
		{
			name:  "a document in no module selects none",
			paths: []string{"docs/README.md"},
			want:  []string{},
			lines: []string{"affected: in no module, so selecting none: docs/README.md", "affected: 0 of 4 modules"},
		},
		{
			name:  "an excluded workspace module selects none",
			paths: []string{"bot/bot.go"},
			want:  []string{},
			lines: []string{"affected: in no module, so selecting none: bot/bot.go", "affected: 0 of 4 modules"},
		},
		{
			name:  "bot/api selects the modules requiring it",
			paths: []string{"bot/api/api.go"},
			want:  []string{"app: requires bot/api, changed (bot/api/api.go)"},
			lines: []string{"affected: 1 of 4 modules"},
		},
		{
			name:  "an unknown file selects every module",
			paths: []string{"an-unknown-file"},
			want: []string{
				"lib: unknown file an-unknown-file", "app: unknown file an-unknown-file",
				"web: unknown file an-unknown-file", "tooling: unknown file an-unknown-file",
			},
			lines: []string{"affected: 4 of 4 modules"},
		},
		{
			name:  "the public skills select tooling and package nothing",
			paths: []string{"skills/catalog/one/entry.yaml"},
			want:  []string{"tooling: the public skills, changed (skills/catalog/one/entry.yaml)"},
			lines: []string{"affected: 1 of 4 modules", "affected: no package — only documents, tests or test data changed"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRepository(t)
			r.change(c.paths...)

			lines, _ := r.selected(request{})

			assert.Equal(t, c.want, modules(lines))
			assert.Subset(t, lines, c.lines)
		})
	}
}

func TestOutputFile(t *testing.T) {
	cases := []struct {
		name  string
		paths []string
		want  string
	}{
		{name: "one module", paths: []string{"app/main.go"}, want: "ci=[\"app\"]\npackage=true\n"},
		{name: "a job of its own before the shared one", paths: []string{"lib/lib.go"}, want: "ci=[\"web\",\"lib app\"]\npackage=true\n"},
		{
			name:  "only documents, tests and test data",
			paths: []string{"docs/README.md", "app/main_test.go", "app/testdata/case.json", "web/src/App.test.tsx", "web/index.test.ts", "web/README.md"},
			want:  "ci=[\"web\",\"app\"]\npackage=false\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRepository(t)
			r.change(c.paths...)

			lines, written := r.selected(request{})

			assert.Equal(t, c.want, written)
			assert.Contains(t, lines[len(lines)-1], "written to ")
		})
	}
}

func TestAnyOtherFilePackages(t *testing.T) {
	for _, input := range []string{
		"web/frontend/Makefile", "web/frontend/index.html", "bot/cmd/garam-bot/main.go",
		"app/assets_production.go", "bot/packaging/unit.service", "lib/go.mod", "an-unknown-file",
	} {
		t.Run(input, func(t *testing.T) {
			r := newRepository(t)
			r.change(input)

			lines, _ := r.selected(request{})

			assert.Contains(t, lines, "affected: package — changed ("+input+")")
		})
	}
}

func TestEveryModule(t *testing.T) {
	r := newRepository(t)
	r.change("docs/README.md")

	lines, _ := r.selected(request{every: "a promotion into main"})

	assert.Len(t, modules(lines), 4)
	assert.Subset(t, lines, []string{
		"  app: a promotion into main",
		"affected: 4 of 4 modules",
		"affected: package — a promotion into main",
	})
}

func TestAMoveOutOfPackagingPackages(t *testing.T) {
	r := newRepository(t)
	r.change("bot/packaging/unit.service")
	r.git("mv", "bot/packaging/unit.service", "docs/unit.service")
	r.git("commit", "-qm", "move")

	lines, _ := r.selected(request{})

	assert.Contains(t, lines, "affected: package — changed (bot/packaging/unit.service)")
}

func TestAnUncommittedChangeCounts(t *testing.T) {
	r := newRepository(t)
	r.write("app/main.go", "// not committed\n")

	lines, _ := r.selected(request{base: "HEAD"})

	assert.Equal(t, []string{"app: changed (app/main.go)"}, modules(lines))
}

func TestATableThatDisagreesIsRefused(t *testing.T) {
	// The same tree with the table as it stands is accepted.
	r := newRepository(t)
	var stdout strings.Builder
	require.NoError(t, affected(r.root, request{base: "HEAD", ownJob: []string{"web"}}, &stdout))

	t.Run("an own job the table does not list", func(t *testing.T) {
		err := affected(r.root, request{base: "HEAD", ownJob: []string{"gone"}}, &stdout)

		assert.EqualError(t, err, "AFFECTED_OWN_JOB names gone, and tooling/ci/modules lists no such module")
	})
	t.Run("a go.work module missing from the table", func(t *testing.T) {
		r := newRepository(t)
		require.NoError(t, os.WriteFile(filepath.Join(r.root, table), []byte("lib\nweb lib\ntooling\n"), 0o644))

		err := affected(r.root, request{base: "HEAD", ownJob: []string{"web"}}, &stdout)

		assert.EqualError(t, err, "app is a workspace module and tooling/ci/modules does not list it")
	})
}
