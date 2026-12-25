package app

import (
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
)

// installed says whether executable is an app that a package brought or
// that the package's launcher runs (ADR-0395): the garam-desktop
// package's, the garam package's, one that package replaced, or a
// version in the person's folder. An AppImage or a build run from its
// folder is none.
func installed(executable string) bool {
	const name = "/garam-desktop"
	dir, ok := strings.CutSuffix(executable, name)
	return ok && (slices.Contains([]string{"/usr/bin", "/usr/lib/garam"}, dir) ||
		path.Dir(dir) == "/usr/lib/garam-previous" || strings.HasSuffix(path.Dir(dir), "/garam/versions"))
}

// FromRepository returns the check of whether this PC takes the app's
// updates from one of garam's package repositories (ADR-0376): the app
// running is the package's and apt, dnf or pacman names a repository
// under releases. system is the PC's root folder. It is read at each
// call, so a registration made while the app runs counts.
func FromRepository(executable string, system fs.FS, releases string) func() bool {
	releases = strings.TrimRight(releases, "/")
	return func() bool {
		return installed(executable) &&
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
				enabled = !off(value)
			}
		}
	}
	return false
}

// dnfSection is one repository's section of a dnf file.
type dnfSection struct {
	id     string
	fields map[string]string
}

func dnfSections(system fs.FS, name string) []dnfSection {
	var found []dnfSection
	for _, line := range lines(system, name) {
		if id, ok := strings.CutPrefix(line, "["); ok {
			found = append(found, dnfSection{strings.TrimSuffix(id, "]"), map[string]string{}})
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok && len(found) > 0 {
			found[len(found)-1].fields[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	return found
}

// off says whether a switch of apt's or dnf's is set to no.
func off(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "0", "no", "false", "off":
		return true
	}
	return false
}

// dnfNames reads the .repo files and then dnf5's override files, in name
// order, whose sections name repositories by id or by a pattern of ids.
// `dnf config-manager setopt` writes there.
func dnfNames(system fs.FS, url string) bool {
	enabled := map[string]bool{}
	for _, file := range glob(system, "etc/yum.repos.d/*.repo") {
		for _, section := range dnfSections(system, file) {
			if sameURL(section.fields["baseurl"], url) {
				enabled[section.id] = !off(section.fields["enabled"])
			}
		}
	}
	for _, file := range glob(system, "etc/dnf/repos.override.d/*.repo") {
		for _, section := range dnfSections(system, file) {
			value, set := section.fields["enabled"]
			if !set {
				continue
			}
			for id := range enabled {
				// A malformed pattern names no repository.
				if named, _ := path.Match(section.id, id); named {
					enabled[id] = !off(value)
				}
			}
		}
	}
	return slices.Contains(slices.Collect(maps.Values(enabled)), true)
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
