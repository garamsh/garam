package hostworkspace

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

// This file is the one list of what in a workspace's folder is a secret, which is removed for good
// before the folder goes to the trash, and of what is an engine's record of its conversations
// (bot ADR 0116).

// secretFolders are folders that hold keys, by the end of their path, wherever they are.
var secretFolders = []string{".ssh", ".aws", ".kube", ".gnupg", ".azure", ".config/gcloud"}

// secretFiles are files that hold a sign-in, a token or a key, as patterns of path.Match of a name,
// wherever they are.
var secretFiles = []string{
	".credentials.json*", ".claude.json*", "oauth_creds.json", "mcp.json", ".mcp.json",
	".netrc", ".git-credentials", ".pypirc", ".pgpass", ".env", ".env.*",
}

// secretPaths are files that hold one under a name other files have too, by the end of their path.
var secretPaths = []string{
	".docker/config.json", ".config/gh/hosts.yml", ".codex/auth.json", "opencode/auth.json",
	".cargo/credentials", ".cargo/credentials.toml", ".config/git/credentials",
}

// gitConfigs are repositories' configurations, which stay: what signs in goes from their addresses.
var gitConfigs = []string{".git/config"}

// signedAddress is an address that signs in: an http or https one with a user or a token, and any
// other with a password. A user alone, as in ssh://git@host, is part of the address.
var signedAddress = regexp.MustCompile(`(?i)(https?://)[^/\s"]*@|([a-z][a-z0-9+.-]*://)[^/\s"@:]*:[^/\s"]*@`)

// maxGitConfig bounds the read of a repository's configuration, which the Bot writes.
const maxGitConfig = 16 << 20

// keyFiles are names a private key is kept under, which certificates and public keys are too, so the
// file's beginning says which it is.
var keyFiles = []string{"*.pem", "id_*"}

var privateKey = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY`)

// npmToken is a line of an .npmrc that signs in to a registry.
var npmToken = regexp.MustCompile(`(?m)^[^#;\n]*(_authToken|_auth|_password)\s*=`)

// examples are the ends of the names of files that show the shape of a secret and hold none.
var examples = []string{".example", ".sample", ".template"}

// headOfFile is how much of a file is read to tell whether it holds a secret.
const headOfFile = 64 << 10

// endsWith reports whether the path at ends with one of the paths ends.
func endsWith(at string, ends []string) bool {
	return slices.ContainsFunc(ends, func(end string) bool { return strings.HasSuffix("/"+at, "/"+end) })
}

func matches(name string, patterns []string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		ok, _ := path.Match(pattern, name)

		return ok
	})
}

// isSecret reports whether the file at, a path from the workspace's folder, holds a secret. A file
// whose contents say so is read only where it is a regular file, so that no link is followed.
func isSecret(root *os.Root, at string, entry fs.DirEntry) (bool, error) {
	name := path.Base(at)
	if slices.ContainsFunc(examples, func(end string) bool { return strings.HasSuffix(name, end) }) {
		return false, nil
	}
	if matches(name, secretFiles) || endsWith(at, secretPaths) {
		return true, nil
	}
	// The engine's folder is Codex's or opencode's own, where the login file is at its top or below.
	engines := strings.HasPrefix(at, "engine/")
	if name == "auth.json" && engines {
		return true, nil
	}
	// opencode keeps its credentials in its own database, beside its conversations.
	if matches(name, []string{"opencode.db*", "opencode-*.db*"}) && (engines || path.Base(path.Dir(at)) == "opencode") {
		return true, nil
	}
	switch {
	case !entry.Type().IsRegular():
		return false, nil
	case name == ".npmrc":
		return holds(root, at, npmToken)
	case matches(name, keyFiles):
		return holds(root, at, privateKey)
	}

	return false, nil
}

// signOutGit takes what signs in out of the addresses of the repository's configuration at, which
// is a regular file.
func signOutGit(root *os.Root, at string) error {
	info, err := readable(root, at)
	if err != nil {
		return err
	}
	if info.Size() > maxGitConfig {
		return fmt.Errorf("%s is no repository's configuration", at)
	}
	raw, err := root.ReadFile(at)
	if err != nil {
		return err
	}
	clean := signedAddress.ReplaceAll(raw, []byte("$1$2"))
	if bytes.Equal(clean, raw) {
		return nil
	}
	// Written beside and renamed over, so that another name of the same file is left as it was.
	next := at + ".garam"
	if err := root.RemoveAll(next); err != nil {
		return err
	}
	if err := root.WriteFile(next, clean, info.Mode().Perm()); err != nil {
		return err
	}

	return root.Rename(next, at)
}

// readable lets the account read the file at, which the Bot may have closed, and describes it.
func readable(root *os.Root, at string) (fs.FileInfo, error) {
	info, err := root.Lstat(at)
	if err != nil || info.Mode().Perm()&0o400 != 0 {
		return info, err
	}
	if err := root.Chmod(at, info.Mode().Perm()|0o400); err != nil {
		return nil, err
	}

	return root.Lstat(at)
}

// holds reports whether the beginning of the file at matches what.
func holds(root *os.Root, at string, what *regexp.Regexp) (bool, error) {
	if _, err := readable(root, at); err != nil {
		return false, err
	}
	f, err := root.Open(at)
	if err != nil {
		return false, err
	}
	head, err := io.ReadAll(io.LimitReader(f, headOfFile))

	return what.Match(head), errors.Join(err, f.Close())
}

// engineFolders are the folders of a workspace an engine keeps its records in.
var engineFolders = []string{
	"engine", "claude", "data/.claude", "data/.home/.codex",
	"home/.claude", "home/.codex", "home/.local/share/opencode", "home/.gemini",
}

// engineRecords are what an engine's folder holds of its conversations, as patterns of path.Match.
// Claude Code's projects folder is taken apart from these, as it holds the Bot's memory too.
var engineRecords = []string{
	"history.jsonl", "file-history", "todos", "session-env", "tasks", "debug", "sessions",
	"archived_sessions", "session_index.jsonl", "plans", "paste-cache", "transcripts",
	"shell-snapshots", "storage", "snapshot", "log", "tmp", "*.sqlite*",
}

// entries lists the folder at of root by the names' bytes, which need not be UTF-8: root.FS() takes
// no other name.
func entries(root *os.Root, at string) ([]fs.DirEntry, error) {
	f, err := root.Open(at)
	if err != nil {
		return nil, err
	}
	list, err := f.ReadDir(-1)

	return list, errors.Join(err, f.Close())
}

// walk calls visit for everything below the folder at, following no link, and goes into the folders
// visit answers true for.
func walk(root *os.Root, at string, visit func(at string, entry fs.DirEntry) (bool, error)) error {
	list, err := entries(root, at)
	if err != nil {
		return err
	}
	for _, entry := range list {
		below := at + "/" + entry.Name()
		enter, err := visit(below, entry)
		if err != nil {
			return err
		}
		if enter && entry.IsDir() {
			if err := walk(root, below, visit); err != nil {
				return err
			}
		}
	}

	return nil
}

// folderAt reports whether at is a folder and no link, giving the account its own rights to it.
func folderAt(root *os.Root, at string) (bool, error) {
	info, err := root.Lstat(at)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return false, nil
	}
	if err != nil || !info.IsDir() {
		return false, err
	}

	return true, open(root, at, info)
}

// removeSecrets removes every secret in the folder root, following no link: a file that is one, and
// of a repository's configuration what signs in.
func removeSecrets(root *os.Root) error {
	for _, top := range folderParts {
		there, err := folderAt(root, top)
		if err != nil {
			return err
		}
		if !there {
			continue
		}
		err = walk(root, top, func(at string, entry fs.DirEntry) (bool, error) {
			if entry.IsDir() {
				if endsWith(at, secretFolders) {
					return false, removeAll(root, at)
				}
				// The Bot may have closed a folder of its own, which would keep a secret in it.
				_, err := folderAt(root, at)

				return true, err
			}
			if endsWith(at, gitConfigs) && entry.Type().IsRegular() {
				return false, signOutGit(root, at)
			}
			secret, err := isSecret(root, at, entry)
			if err != nil || !secret {
				return false, err
			}

			return false, root.Remove(at)
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// removeRecords removes the engines' records of their conversations from the folder root.
func removeRecords(root *os.Root) error {
	for _, dir := range engineFolders {
		there, err := folderAt(root, dir)
		if err != nil {
			return err
		}
		if !there {
			continue
		}
		list, err := entries(root, dir)
		if err != nil {
			return err
		}
		for _, entry := range list {
			at := dir + "/" + entry.Name()
			switch {
			case entry.Name() == "projects" && entry.IsDir():
				err = removeProjectRecords(root, at)
			case matches(entry.Name(), engineRecords):
				err = removeAll(root, at)
			}
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// removeProjectRecords removes all Claude Code keeps of each working folder but the memory.
func removeProjectRecords(root *os.Root, projects string) error {
	folders, err := entries(root, projects)
	if err != nil {
		return err
	}
	for _, folder := range folders {
		at := projects + "/" + folder.Name()
		if !folder.IsDir() {
			continue
		}
		list, err := entries(root, at)
		if err != nil {
			return err
		}
		for _, entry := range list {
			if entry.Name() == "memory" {
				continue
			}
			if err := removeAll(root, at+"/"+entry.Name()); err != nil {
				return err
			}
		}
	}

	return nil
}

// removeAll removes at whole, the folders the Bot closed among it.
func removeAll(root *os.Root, at string) error {
	there, err := folderAt(root, at)
	if err != nil {
		return err
	}
	if there {
		err := walk(root, at, func(below string, entry fs.DirEntry) (bool, error) {
			if !entry.IsDir() {
				return false, nil
			}
			_, err := folderAt(root, below)

			return true, err
		})
		if err != nil {
			return err
		}
	}

	return root.RemoveAll(at)
}

// open gives the account its own rights to the folder at, which info says is a folder and no link.
func open(root *os.Root, at string, info fs.FileInfo) error {
	if info.Mode().Perm()&0o700 == 0o700 {
		return nil
	}

	return root.Chmod(at, info.Mode().Perm()|0o700)
}
