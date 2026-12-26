package catalog_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/skilltext"
	"github.com/garamsh/garam/tooling/skills-catalog/catalog"
)

const commit = "cda82fc853026cda5cfac488ea6d931cf5c89859"

func entry(version string) string {
	return "version: " + version + `
name: {ko: 이름, en: Name}
summary: {ko: 소개, en: Line}
categories: [docs]
author: Somebody
repository: https://github.com/somebody/skills
path: a/skills/b
commit: ` + commit + `
license: Apache-2.0
left: 0
`
}

// list writes a list of the entries, each the files of one folder.
func list(t *testing.T, entries map[string]map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for id, files := range entries {
		require.NoError(t, os.Mkdir(filepath.Join(dir, id), 0o755))
		for name, content := range files {
			require.NoError(t, os.WriteFile(filepath.Join(dir, id, name), []byte(content), 0o644))
		}
	}
	return dir
}

func files(body, version string) map[string]string {
	return map[string]string{
		"SKILL.md":    "---\nname: x\ndescription: y\n---\n" + body,
		"entry.yaml":  entry(version),
		"LICENSE.txt": "the licence",
	}
}

func TestBuild(t *testing.T) {
	dir := list(t, map[string]map[string]string{
		"b-two": files("Run `x` <here> & there.\n", "2"),
		"a-one": files("One.\n", "1"),
	})
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("about"), 0o644))

	built, err := catalog.Build(dir, 7)
	require.NoError(t, err)
	again, err := catalog.Build(dir, 7)
	require.NoError(t, err)
	assert.Equal(t, string(built), string(again))
	assert.Contains(t, string(built), "<here> & there")

	var out struct {
		Format   int
		Sequence int64
		Items    []catalog.Item
	}
	require.NoError(t, json.Unmarshal(built, &out))
	require.Equal(t, 1, out.Format)
	assert.Equal(t, int64(7), out.Sequence)
	_, err = catalog.Build(dir, 0)
	require.Error(t, err, "a list that names no sequence is older than any that does")
	require.Len(t, out.Items, 2)
	assert.Equal(t, catalog.Item{
		ID: "a-one", Version: 1,
		Name: catalog.Words{Ko: "이름", En: "Name"}, Summary: catalog.Words{Ko: "소개", En: "Line"},
		Categories: []string{"docs"}, Body: "One.\n",
		SHA256:  "77cff70ea8937d628a3741880862dfc662d1d1c57d6bdcb4a50b7d4e62b4a61e",
		Source:  catalog.Source{Author: "Somebody", Repository: "https://github.com/somebody/skills", Path: "a/skills/b", Commit: commit},
		License: catalog.License{SPDX: "Apache-2.0", Text: "the licence"},
	}, out.Items[0])

	require.NoError(t, os.RemoveAll(filepath.Join(dir, "a-one")))
	built, err = catalog.Build(dir, 8)
	require.NoError(t, err)
	assert.NotContains(t, string(built), "a-one")
}

func TestRead_Refused(t *testing.T) {
	good := func() map[string]string { return files("Text.\n", "1") }
	with := func(name, content string) map[string]string {
		f := good()
		f[name] = content
		return f
	}
	without := func(name string) map[string]string {
		f := good()
		delete(f, name)
		return f
	}
	edit := func(old, new string) map[string]string {
		return with("entry.yaml", strings.Replace(entry("1"), old, new, 1))
	}
	_, err := catalog.Read(list(t, map[string]map[string]string{"ok": good()}))
	require.NoError(t, err)

	for why, held := range map[string]map[string]string{
		"no text":                   without("SKILL.md"),
		"no licence":                without("LICENSE.txt"),
		"another file":              with("run.sh", "x"),
		"a text nobody sees all of": with("SKILL.md", "a\u202eb"),
		"an unknown key":            with("entry.yaml", entry("1")+"checked: true\n"),
		"two documents":             with("entry.yaml", entry("1")+"---\nversion: 2\n"),
		"version 0":                 with("entry.yaml", entry("0")),
		"an unknown category":       edit("[docs]", "[games]"),
		"no category":               edit("[docs]", "[]"),
		"a short commit":            edit(commit, commit[:7]),
		"another host":              edit("github.com", "example.com"),
		"no English line":           edit("en: Line", "en: ''"),
		"no Korean name":            edit("ko: 이름", "ko: ''"),
	} {
		t.Run(why, func(t *testing.T) {
			_, err := catalog.Read(list(t, map[string]map[string]string{"one": held}))
			assert.Error(t, err)
		})
	}

	t.Run("a link", func(t *testing.T) {
		dir := list(t, map[string]map[string]string{"one": without("LICENSE.txt")})
		outside := filepath.Join(t.TempDir(), "secret")
		require.NoError(t, os.WriteFile(outside, []byte("x"), 0o644))
		require.NoError(t, os.Symlink(outside, filepath.Join(dir, "one", "LICENSE.txt")))
		_, err := catalog.Read(dir)
		assert.Error(t, err)
	})
}

func TestCheck(t *testing.T) {
	one := func(f map[string]string) string { return list(t, map[string]map[string]string{"one": f}) }
	before := one(files("Text.\n", "2"))
	moved := func(version string) map[string]string {
		f := files("Text.\n", version)
		f["entry.yaml"] = strings.Replace(entry(version), "a/skills/b", "a/skills/c", 1)
		return f
	}
	renamed := files("Text.\n", "2")
	renamed["entry.yaml"] = strings.Replace(entry("2"), "en: Name", "en: Other", 1)

	for why, tc := range map[string]struct {
		now     map[string]string
		refused bool
	}{
		"nothing changed":                  {now: files("Text.\n", "2")},
		"words of garam's own":             {now: renamed},
		"a new text under a new version":   {now: files("New.\n", "3")},
		"a new text under the old one":     {now: files("New.\n", "2"), refused: true},
		"a new source under the old one":   {now: moved("2"), refused: true},
		"a new source under a new version": {now: moved("3")},
		"a version that goes down":         {now: files("Text.\n", "1"), refused: true},
	} {
		t.Run(why, func(t *testing.T) {
			err := catalog.Check(one(tc.now), before)
			assert.Equal(t, tc.refused, err != nil, "%v", err)
		})
	}
	require.NoError(t, catalog.Check(before, filepath.Join(t.TempDir(), "not-there")))
}

func TestBuild_TooLarge(t *testing.T) {
	body := strings.Repeat("a", skilltext.MaxBodyBytes-1) + "\n"
	entries := map[string]map[string]string{}
	for i := range catalog.MaxBytes/skilltext.MaxBodyBytes + 1 {
		entries[fmt.Sprintf("skill-%d", i)] = files(body, "1")
	}
	_, err := catalog.Build(list(t, entries), 1)
	assert.ErrorContains(t, err, "over the")
}

// The list this repository publishes is one that is built.
func TestRepositoryList(t *testing.T) {
	_, err := catalog.Build("../../../skills/catalog", 1)
	require.NoError(t, err)
}
