// Package engineprograms says which programs of the PC a Bot of an
// engine runs from in the host sandbox, and where they have to be.
package engineprograms

import (
	"os"
	"path/filepath"
	"slices"
)

// SystemPath is the PATH a workspace of the host sandbox starts with.
// A workspace sees these folders of the host and none of the person's
// home, so a program anywhere else runs no Bot.
const SystemPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// programs are the commands of each engine a Bot of it needs: the one
// its sign-in runs and the one its adapter starts.
var programs = map[string][]string{
	"codex":    {"codex", "codex-acp"},
	"opencode": {"opencode"},
}

// Of answers the programs a Bot of harness needs, none where this
// package does not know them.
func Of(harness string) []string { return slices.Clone(programs[harness]) }

// Missing answers those of harness's programs that no folder of path, a
// PATH, holds.
func Missing(harness, path string) []string {
	var missing []string
	for _, name := range programs[harness] {
		if !held(name, filepath.SplitList(path)) {
			missing = append(missing, name)
		}
	}
	return missing
}

// Elsewhere reports whether a folder of the person's own holds one of
// names: one of path, the PATH of the program that asks, or one below
// home that a per-user install puts commands in. The file is looked
// for and never run.
func Elsewhere(names []string, home, path string) bool {
	dirs := filepath.SplitList(path)
	if filepath.IsAbs(home) {
		for _, dir := range []string{
			".local/bin", ".npm-global/bin", ".local/share/npm/bin", ".local/share/pnpm",
			".local/share/mise/shims", ".volta/bin", ".bun/bin", ".opencode/bin",
		} {
			dirs = append(dirs, filepath.Join(home, dir))
		}
		versions, _ := filepath.Glob(filepath.Join(home, ".nvm/versions/node/*/bin"))
		dirs = append(dirs, versions...)
	}
	system := filepath.SplitList(SystemPath)
	dirs = slices.DeleteFunc(dirs, func(dir string) bool { return slices.Contains(system, dir) })
	return slices.ContainsFunc(names, func(name string) bool { return held(name, dirs) })
}

// held reports whether one of dirs holds an executable file of name.
func held(name string, dirs []string) bool {
	return slices.ContainsFunc(dirs, func(dir string) bool {
		if !filepath.IsAbs(dir) {
			return false
		}
		info, err := os.Stat(filepath.Join(dir, name))
		return err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0
	})
}
