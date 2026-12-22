package app

import (
	"io/fs"
	"path"
	"slices"
	"strings"
)

// installedExecutable is where the garam package puts the app. An
// AppImage or a build run from its folder is not there.
const installedExecutable = "/usr/bin/garam-desktop"

// FromRepository returns the check of whether this PC takes the app's
// updates from one of garam's package repositories (ADR-0376): the app
// running is the package's and apt, dnf or pacman names a repository
// under releases. system is the PC's root folder. It is read at each
// call, so a registration made while the app runs counts.
func FromRepository(executable string, system fs.FS, releases string) func() bool {
	releases = strings.TrimRight(releases, "/")
	return func() bool {
		return executable == installedExecutable &&
			(aptNames(system, releases+"/apt") ||
				dnfNames(system, releases+"/rpm/x86_64") ||
				pacmanNames(system, releases+"/arch"))
	}
}

// lines returns a file's lines, trimmed, comments left out; a file that
// cannot be read has none.
func lines(system fs.FS, name string) []string {
	raw, err := fs.ReadFile(system, name)
	if err != nil {
		return nil
	}
	var kept []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		if line = strings.TrimSpace(line); !strings.HasPrefix(line, "#") {
			kept = append(kept, line)
		}
	}
	return kept
}

func glob(system fs.FS, pattern string) []string {
	// The one error is a malformed pattern, which names no file.
	found, _ := fs.Glob(system, pattern)
	return found
}

func sameURL(a, b string) bool { return strings.TrimRight(a, "/") == b }

func aptNames(system fs.FS, url string) bool {
	names := func(value string) bool {
		return slices.ContainsFunc(strings.Fields(value), func(f string) bool { return sameURL(f, url) })
	}
	for _, file := range append(glob(system, "etc/apt/sources.list.d/*.list"), "etc/apt/sources.list") {
		for _, line := range lines(system, file) {
			if strings.HasPrefix(line, "deb ") && names(line) {
				return true
			}
		}
	}
	// The deb822 form: stanzas of fields, a blank line between two.
	for _, file := range glob(system, "etc/apt/sources.list.d/*.sources") {
		uris, enabled := false, true
		for _, line := range append(lines(system, file), "") {
			if line == "" {
				if uris && enabled {
					return true
				}
				uris, enabled = false, true
				continue
			}
			key, value, _ := strings.Cut(line, ":")
			switch strings.ToLower(key) {
			case "uris":
				uris = names(value)
			case "enabled":
				enabled = !strings.EqualFold(strings.TrimSpace(value), "no")
			}
		}
	}
	return false
}

func dnfNames(system fs.FS, url string) bool {
	for _, file := range glob(system, "etc/yum.repos.d/*.repo") {
		named, enabled := false, true
		for _, line := range append(lines(system, file), "[") {
			if strings.HasPrefix(line, "[") {
				if named && enabled {
					return true
				}
				named, enabled = false, true
				continue
			}
			key, value, _ := strings.Cut(line, "=")
			switch strings.TrimSpace(key) {
			case "baseurl":
				named = sameURL(strings.TrimSpace(value), url)
			case "enabled":
				enabled = strings.TrimSpace(value) != "0"
			}
		}
	}
	return false
}

// pacmanNames reads pacman.conf and the files it includes.
func pacmanNames(system fs.FS, url string) bool {
	files := []string{"etc/pacman.conf"}
	for _, line := range lines(system, files[0]) {
		key, value, _ := strings.Cut(line, "=")
		if strings.TrimSpace(key) == "Include" {
			included := strings.TrimPrefix(path.Clean(strings.TrimSpace(value)), "/")
			files = append(files, glob(system, included)...)
		}
	}
	for _, file := range files {
		for _, line := range lines(system, file) {
			key, value, _ := strings.Cut(line, "=")
			value = strings.TrimSpace(value)
			if strings.TrimSpace(key) == "Server" &&
				(sameURL(value, url+"/$arch") || sameURL(value, url+"/x86_64")) {
				return true
			}
		}
	}
	return false
}
