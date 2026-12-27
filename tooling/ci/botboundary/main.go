// Command botboundary holds the module boundary the bot/ tree exists
// behind (ADR-0218): code under bot/ imports nothing of garam outside
// bot/, and code outside bot/ imports of bot/ only its api/ module.
// The daemon's API boundary becomes a module boundary, so garam reaches
// a bot through bot/api alone and bot/ never reaches back into garam.
//
// It reads the quoted import paths out of the tracked Go files, and the
// module paths out of the tracked go.mod files, so it needs no module
// graph: git names the files, and an import string is the token the Go
// parser reads. A path in a comment or a string that is not an import
// reads as one too, which is the safe direction for a boundary check.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	// A line matches only where the quoted path is its first token,
	// apart from the import keyword and an import alias (_, . or a
	// name), so a path in a comment or in a string that is not an
	// import does not read as one.
	importLine = regexp.MustCompile(`^[[:space:]]*(?:import[[:space:]]+)?(?:[A-Za-z0-9_.]+[[:space:]]+)?("github\.com/garamsh/garam/[^"]*")`)
	// A module line names the file's own module and is not a
	// dependency.
	moduleLine = regexp.MustCompile(`^[[:space:]]*module[[:space:]]`)
	modulePath = regexp.MustCompile(`github\.com/garamsh/garam[A-Za-z0-9_./-]*`)

	// A module path boundary, exactly: the path is the module or sits
	// under it, so a sibling that merely starts with the same letters
	// (bot/botx, bot/apix) is neither.
	botPath = regexp.MustCompile(`^"github\.com/garamsh/garam/bot(/[^"]*)?"$`)
	apiPath = regexp.MustCompile(`^"github\.com/garamsh/garam/bot/api(/[^"]*)?"$`)
)

// errCrossed is returned once the crossing paths are on stderr.
var errCrossed = errors.New("the boundary is crossed")

func main() {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err == nil {
		err = check(strings.TrimSuffix(string(out), "\n"), os.Stdout, os.Stderr)
	}
	if err != nil {
		if !errors.Is(err, errCrossed) {
			fmt.Fprintln(os.Stderr, "bot-boundary:", err)
		}
		os.Exit(1)
	}
}

// side is one side of the boundary: the tracked files on it and the
// garam paths they import or require.
type side struct {
	goFiles int
	paths   []string
}

// check reads the repository at root and reports on both directions.
func check(root string, stdout, stderr io.Writer) error {
	list := exec.Command("git", "ls-files", "-z", "--", "*.go", "go.mod", "*/go.mod")
	list.Dir = root
	out, err := list.Output()
	if err != nil {
		return fmt.Errorf("git ls-files: %w", err)
	}

	var bot, outside side
	for name := range strings.SplitSeq(string(out), "\x00") {
		if name == "" {
			continue
		}
		s := &outside
		if strings.HasPrefix(name, "bot/") {
			s = &bot
		}
		isGo := strings.HasSuffix(name, ".go")
		if isGo {
			s.goFiles++
		}
		content, err := os.ReadFile(filepath.Join(root, name))
		if errors.Is(err, fs.ErrNotExist) {
			// Deleted in the working tree and not yet staged.
			continue
		}
		if err != nil {
			return err
		}
		for line := range strings.SplitSeq(string(content), "\n") {
			if isGo {
				if m := importLine.FindStringSubmatch(line); m != nil {
					s.paths = append(s.paths, m[1])
				}
				continue
			}
			line, _, _ = strings.Cut(line, "//")
			if moduleLine.MatchString(line) {
				continue
			}
			for _, path := range modulePath.FindAllString(line, -1) {
				s.paths = append(s.paths, `"`+path+`"`)
			}
		}
	}

	badIn := matching(bot.paths, func(p string) bool { return !botPath.MatchString(p) })
	badOut := matching(outside.paths, func(p string) bool {
		return botPath.MatchString(p) && !apiPath.MatchString(p)
	})
	report(stderr, "bot-boundary: code under bot/ imports or requires garam outside bot/:", badIn)
	report(stderr, "bot-boundary: garam outside bot/ imports or requires a bot/ package other than bot/api:", badOut)
	if len(badIn)+len(badOut) > 0 {
		return errCrossed
	}
	_, err = fmt.Fprintf(stdout, "bot-boundary: %d Go files under bot/ and %d outside it import only across bot/api\n",
		bot.goFiles, outside.goFiles)
	return err
}

// matching returns the paths that bad holds for, sorted and each once.
func matching(paths []string, bad func(string) bool) []string {
	var found []string
	for _, p := range paths {
		if bad(p) {
			found = append(found, p)
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func report(w io.Writer, heading string, paths []string) {
	if len(paths) == 0 {
		return
	}
	fmt.Fprintln(w, heading)
	for _, p := range paths {
		fmt.Fprintln(w, p)
	}
}
