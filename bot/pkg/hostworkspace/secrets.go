package hostworkspace

import (
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

// This file is the one list of what in a workspace's folder is a secret, which is removed for good
// before the folder goes to the trash, and of what is an engine's record of its conversations
// (bot ADR 0116).

// secretFolders are folders that hold keys, by name, wherever they are.
var secretFolders = []string{".ssh", ".aws", ".kube", ".gnupg"}

// secretFiles are files that hold a sign-in, a token or a key, as patterns of path.Match of a name,
// wherever they are.
var secretFiles = []string{
	".credentials.json*", ".claude.json*", "oauth_creds.json", "mcp.json", ".mcp.json",
	".netrc", ".git-credentials", ".npmrc", ".env", ".env.*",
}

// secretPaths are files that hold one under a name other files have too, by the end of their path.
var secretPaths = []string{".docker/config.json", ".config/gh/hosts.yml", ".codex/auth.json", "opencode/auth.json"}

// examples are the ends of the names of files that show the shape of a secret and hold none.
var examples = []string{".example", ".sample", ".template"}

// isSecret reports whether the file at, a path from the workspace's folder, holds a secret.
func isSecret(at string) bool {
	name := path.Base(at)
	if slices.ContainsFunc(examples, func(end string) bool { return strings.HasSuffix(name, end) }) {
		return false
	}
	for _, pattern := range secretFiles {
		if ok, _ := path.Match(pattern, name); ok {
			return true
		}
	}
	// The engine's folder is Codex's or opencode's own, where the login file is at its top or below.
	if name == "auth.json" && strings.HasPrefix(at, "engine/") {
		return true
	}

	return slices.ContainsFunc(secretPaths, func(end string) bool { return strings.HasSuffix("/"+at, "/"+end) })
}

// engineFolders are the folders of a workspace an engine keeps its records in.
var engineFolders = []string{
	"engine", "data/.claude", "data/.home/.codex",
	"home/.claude", "home/.codex", "home/.local/share/opencode", "home/.gemini",
}

// engineRecords are what an engine's folder holds of its conversations, as patterns of path.Match.
// Claude Code's projects folder is taken apart from these, as it holds the Bot's memory too.
var engineRecords = []string{
	"history.jsonl", "file-history", "todos", "session-env", "tasks", "debug", "sessions",
	"shell-snapshots", "storage", "snapshot", "log", "tmp", "*.sqlite*", "opencode.db*",
}

// removeSecrets removes every secret in the folder root, following no link.
func removeSecrets(root *os.Root) error {
	for _, top := range folderParts {
		err := fs.WalkDir(root.FS(), top, func(at string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if slices.Contains(secretFolders, entry.Name()) {
					if err := removeAll(root, at); err != nil {
						return err
					}

					return fs.SkipDir
				}

				// The Bot may have closed a folder of its own, which would keep a secret in it.
				return open(root, at, entry)
			}
			if isSecret(at) {
				return root.Remove(at)
			}

			return nil
		})
		if err != nil && !isMissing(err, root, top) {
			return err
		}
	}

	return nil
}

// removeRecords removes the engines' records of their conversations from the folder root.
func removeRecords(root *os.Root) error {
	for _, dir := range engineFolders {
		entries, err := fs.ReadDir(root.FS(), dir)
		if err != nil {
			if isMissing(err, root, dir) {
				continue
			}

			return err
		}
		for _, entry := range entries {
			at := path.Join(dir, entry.Name())
			if entry.Name() == "projects" && entry.IsDir() {
				if err := removeProjectRecords(root, at); err != nil {
					return err
				}

				continue
			}
			for _, pattern := range engineRecords {
				if ok, _ := path.Match(pattern, entry.Name()); ok {
					if err := removeAll(root, at); err != nil {
						return err
					}

					break
				}
			}
		}
	}

	return nil
}

// removeProjectRecords removes all Claude Code keeps of each working folder but the memory.
func removeProjectRecords(root *os.Root, projects string) error {
	folders, err := fs.ReadDir(root.FS(), projects)
	if err != nil {
		return err
	}
	for _, folder := range folders {
		at := path.Join(projects, folder.Name())
		if !folder.IsDir() {
			continue
		}
		entries, err := fs.ReadDir(root.FS(), at)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Name() == "memory" {
				continue
			}
			if err := removeAll(root, path.Join(at, entry.Name())); err != nil {
				return err
			}
		}
	}

	return nil
}

// removeAll removes at whole, the folders the Bot closed among it.
func removeAll(root *os.Root, at string) error {
	if info, err := root.Lstat(at); err == nil && info.IsDir() {
		err := fs.WalkDir(root.FS(), at, func(below string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.IsDir() {
				return err
			}

			return open(root, below, entry)
		})
		if err != nil {
			return err
		}
	}

	return root.RemoveAll(at)
}

// open gives the account its own rights to the folder at, which entry says is a folder and no link.
func open(root *os.Root, at string, entry fs.DirEntry) error {
	info, err := entry.Info()
	if err != nil || info.Mode().Perm()&0o700 == 0o700 {
		return err
	}

	return root.Chmod(at, info.Mode().Perm()|0o700)
}

// isMissing reports whether err is that the folder at is not there, or is no folder.
func isMissing(err error, root *os.Root, at string) bool {
	info, statErr := root.Lstat(at)

	return os.IsNotExist(statErr) || statErr == nil && !info.IsDir() && err != nil
}
