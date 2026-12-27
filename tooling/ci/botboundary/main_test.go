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

const m = "github.com/garamsh/garam"

// clean is a tree that crosses the boundary only through bot/api.
func clean() map[string]string {
	return map[string]string{
		"bot/go.mod":        "module " + m + "/bot\n\nrequire " + m + "/bot/api v0.0.0\n",
		"connector/go.mod":  "module " + m + "/connector\n\nrequire " + m + "/bot/api v0.0.0\n",
		"bot/internal/a.go": "package a\n\nimport \"" + m + "/bot/api\"\n",
		"connector/p.go":    "package p\n\nimport (\n\tx \"" + m + "/bot/api/agent/v1\"\n)\n",
	}
}

// repository writes files into a new repository and tracks them.
func repository(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v: %s", args, out)
	}
	return root
}

func TestCheckPasses(t *testing.T) {
	cases := []struct {
		name  string
		extra map[string]string
		count string
	}{
		{name: "a clean tree", count: "1 Go files under bot/ and 1 outside it"},
		{
			name: "a bot-internal import, and a path in a comment",
			extra: map[string]string{
				"bot/internal/b.go": "package a\n\nimport _ \"" + m + "/bot/operator/pkg\"\n\n// \"" + m + "/lib/grn\" in a comment\n",
			},
			count: "2 Go files under bot/ and 1 outside it",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := clean()
			for name, content := range c.extra {
				files[name] = content
			}
			var stdout, stderr strings.Builder

			err := check(repository(t, files), &stdout, &stderr)

			require.NoError(t, err, stderr.String())
			assert.Contains(t, stdout.String(), c.count)
		})
	}
}

func TestCheckRefusesACrossing(t *testing.T) {
	const inward = "code under bot/ imports or requires garam outside bot/"
	const outward = "garam outside bot/ imports or requires a bot/ package other than bot/api"
	goIn := func(line string) (string, string) { return "bot/internal/b.go", "package a\n\n" + line + "\n" }
	goOut := func(line string) (string, string) { return "connector/q.go", "package p\n\n" + line + "\n" }
	botMod := func(path string) (string, string) {
		return "bot/go.mod", "module " + m + "/bot\n\nrequire " + path + " v0.0.0\n"
	}
	connectorMod := func(path string) (string, string) {
		return "connector/go.mod", "module " + m + "/connector\n\nrequire " + path + " v0.0.0\n"
	}

	type crossing struct{ name, file, content, heading, path string }
	add := func(name, heading, path, file, content string) crossing {
		return crossing{name: name, file: file, content: content, heading: heading, path: path}
	}
	lib := m + "/lib/grn"
	var cases []crossing
	for _, form := range []string{
		`import "` + lib + `"`,
		`import _ "` + lib + `"`,
		`import g "` + lib + `"`,
		`import . "` + lib + `"`,
		"import (\n\t_ \"" + lib + "\"\n)",
	} {
		file, content := goIn(form)
		cases = append(cases, add("bot/ imports garam outside bot/: "+form, inward, lib, file, content))
	}
	file, content := botMod(lib)
	cases = append(cases, add("bot/go.mod requires garam outside bot/", inward, lib, file, content))

	for _, c := range []struct{ line, path string }{
		{`import "` + m + `/bot/internal/x"`, m + "/bot/internal/x"},
		{`import _ "` + m + `/bot/operator"`, m + "/bot/operator"},
		{`import g "` + m + `/bot"`, m + "/bot"},
		{"import (\n\t_ \"" + m + "/bot/operator/pkg\"\n)", m + "/bot/operator/pkg"},
	} {
		file, content := goOut(c.line)
		cases = append(cases, add("garam imports bot/ beyond bot/api: "+c.line, outward, c.path, file, content))
	}
	file, content = connectorMod(m + "/bot/operator")
	cases = append(cases, add("connector/go.mod requires bot/operator", outward, m+"/bot/operator", file, content))

	file, content = goOut(`import _ "` + m + `/bot/apix"`)
	cases = append(cases, add("bot/apix is not bot/api", outward, m+"/bot/apix", file, content))
	file, content = goIn(`import _ "` + m + `/botx/y"`)
	cases = append(cases, add("botx is not under bot/", inward, m+"/botx/y", file, content))

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := clean()
			files[c.file] = c.content
			var stdout, stderr strings.Builder

			err := check(repository(t, files), &stdout, &stderr)

			require.ErrorIs(t, err, errCrossed)
			assert.Equal(t, "bot-boundary: "+c.heading+":\n\""+c.path+"\"\n", stderr.String())
			assert.Empty(t, stdout.String())
		})
	}
}
