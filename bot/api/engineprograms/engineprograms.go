// Package engineprograms says which programs of the PC a Bot of an
// engine runs from in the host sandbox, and where they have to be.
package engineprograms

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// SystemPath is the PATH a workspace of the host sandbox starts with.
// A workspace sees these folders of the host and none of the person's
// home, so a program anywhere else runs no Bot, but for the two their
// makers' installers put below a home: ClaudeInstalled and
// OpencodeInstalled.
const SystemPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// ClaudeInstalled is where Claude Code's installer links the person's
// claude, below their home. It is the one command of a home a workspace
// is given of it: the file the link names, read-only, and nothing
// beside it.
const ClaudeInstalled = ".local/bin/claude"

// The variables by which a sandbox of the host names to the adapter what
// the place fetched and no PATH leads to.
const (
	// CodexVariable is the Codex the adapter has codex-acp start.
	CodexVariable = "GARAM_BOT_CODEX"
	// CodexACPRunnerVariable is the Node that runs the codex-acp of
	// CodexACPScriptVariable.
	CodexACPRunnerVariable = "GARAM_BOT_CODEX_ACP_NODE"
	CodexACPScriptVariable = "GARAM_BOT_CODEX_ACP"
)

// OpencodeInstalled is where opencode's installer puts the program,
// below the person's home. A workspace is given that one file, as it is
// given Claude Code's (bot ADR 0157).
const OpencodeInstalled = ".opencode/bin/opencode"

// SystemDirs are the host's folders a workspace sees read-only, or as
// the links they are.
func SystemDirs() []string {
	return []string{"/usr", "/bin", "/sbin", "/lib", "/lib32", "/lib64", "/libx32", "/etc", "/opt"}
}

// programs are the commands of each engine a Bot of it needs: the one
// its sign-in runs and, last, the one its adapter starts.
var programs = map[string][]string{
	"claude-code": {"claude"},
	"codex":       {"codex", "codex-acp"},
	"opencode":    {"opencode"},
}

// beside are the programs an engine starts from the folder its own is
// in. A PC's installation holds them there, so only where the programs
// are fetched one by one are they asked for.
var beside = map[string][]string{"codex": {"codex-code-mode-host"}}

// Beside answers the programs that have to be beside those of Of.
func Beside(harness string) []string { return slices.Clone(beside[harness]) }

// Of answers the programs a Bot of harness needs, the one its adapter
// starts last, none where this package does not know them.
func Of(harness string) []string { return slices.Clone(programs[harness]) }

// Claude answers the claude a Bot runs: the first a folder of path, a
// PATH, holds, else own, the person's own where ClaudeInstalled is,
// empty for none. It answers the empty string where neither is an
// executable file.
func Claude(path, own string) string {
	for _, dir := range filepath.SplitList(path) {
		if file := filepath.Join(dir, "claude"); filepath.IsAbs(dir) && executable(file) {
			return file
		}
	}
	if filepath.IsAbs(own) && executable(own) {
		return own
	}
	return ""
}

// Opencode answers the opencode a Bot runs: the first a folder of path,
// a PATH, holds that is no link into home, else the person's own where
// OpencodeInstalled is below home and OwnOpencode takes it. It answers
// the empty string where there is neither.
//
// A link to anywhere else counts, though a workspace may not see the
// file: which other folders it is shown is the place's to say, and the
// daemon looks again with them.
func Opencode(path, home string) string {
	for _, dir := range filepath.SplitList(path) {
		if file := filepath.Join(dir, "opencode"); filepath.IsAbs(dir) && executable(file) && !linksInto(file, home) {
			return file
		}
	}
	if home == "" {
		return ""
	}
	file, _ := OwnOpencode(filepath.Join(home, OpencodeInstalled))
	return file
}

// linksInto reports whether a link leads file into the folder dir.
func linksInto(file, dir string) bool {
	resolved, err := filepath.EvalSymlinks(file)
	if err != nil || resolved == file || !filepath.IsAbs(dir) {
		return false
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	return strings.HasPrefix(resolved, filepath.Clean(dir)+string(filepath.Separator))
}

// OpencodeRefused reports whether something is where OpencodeInstalled is
// below home that no workspace is given (OwnOpencode).
func OpencodeRefused(home string) bool {
	if !filepath.IsAbs(home) {
		return false
	}
	own := filepath.Join(home, OpencodeInstalled)
	if _, err := os.Lstat(own); err != nil {
		return false
	}
	_, ok := OwnOpencode(own)
	return !ok
}

// OwnOpencode answers the file a workspace is given of own, the
// person's opencode where OpencodeInstalled is, its folders' links
// followed, and false where it is not one to give: a link, a file that
// is not a program by itself, such as a script, which reads more files
// than a workspace is given, or one another account than the person's
// or root's could have written or could replace, through one of the two
// folders OpencodeInstalled names.
func OwnOpencode(own string) (string, bool) {
	if !filepath.IsAbs(own) {
		return "", false
	}
	info, err := os.Lstat(own)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 || !personsAlone(info) {
		return "", false
	}
	for _, dir := range []string{filepath.Dir(own), filepath.Dir(filepath.Dir(own))} {
		if folder, err := os.Stat(dir); err != nil || !personsFolder(folder) {
			return "", false
		}
	}
	f, err := os.Open(own)
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()
	magic := make([]byte, 4)
	if _, err := io.ReadFull(f, magic); err != nil || string(magic) != "\x7fELF" {
		return "", false
	}
	file, err := filepath.EvalSymlinks(own)
	if err != nil {
		return "", false
	}
	return file, true
}

// seen reports whether a workspace sees the file file names, its links
// followed: one below a system folder or a folder of dirs.
func seen(file string, dirs []string) bool {
	resolved, err := filepath.EvalSymlinks(file)
	if err != nil {
		return false
	}
	return resolved == file || slices.ContainsFunc(append(SystemDirs(), dirs...), func(dir string) bool {
		return strings.HasPrefix(resolved, filepath.Clean(dir)+string(filepath.Separator))
	})
}

// Missing answers those of harness's programs a Bot finds none of: on
// path, a PATH, and for claude and opencode below home too. An empty
// home is none.
func Missing(harness, path, home string) []string {
	var missing []string
	for _, name := range programs[harness] {
		found := held(name, filepath.SplitList(path))
		switch {
		case name == "claude" && home != "":
			found = Claude(path, filepath.Join(home, ClaudeInstalled)) != ""
		case name == "opencode" && home != "":
			found = Opencode(path, home) != ""
		}
		if !found {
			missing = append(missing, name)
		}
	}
	return missing
}

// Elsewhere reports whether one of names, which Missing answered, is on
// this PC where no bot runs it: in a folder of path, the PATH of the
// program that asks, or one below home that a per-user install puts
// commands in, or on the system's paths as a link out of what a
// workspace sees. The file is looked for and never run.
func Elsewhere(names []string, home, path string) bool {
	return elsewhere(names, home, path, filepath.SplitList(SystemPath))
}

// elsewhere is Elsewhere with the system's paths system.
func elsewhere(names []string, home, path string, system []string) bool {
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
	dirs = slices.DeleteFunc(dirs, func(dir string) bool { return slices.Contains(system, dir) })
	return slices.ContainsFunc(names, func(name string) bool {
		// On a system path it is the person's where a workspace does not follow its link.
		return held(name, dirs) || slices.ContainsFunc(system, func(dir string) bool {
			file := filepath.Join(dir, name)
			return executable(file) && !seen(file, system)
		})
	})
}

// held reports whether one of dirs holds an executable file of name.
func held(name string, dirs []string) bool {
	return slices.ContainsFunc(dirs, func(dir string) bool {
		return filepath.IsAbs(dir) && executable(filepath.Join(dir, name))
	})
}

// executable reports whether file, its links followed, is one to run.
func executable(file string) bool {
	info, err := os.Stat(file)
	return err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0
}
