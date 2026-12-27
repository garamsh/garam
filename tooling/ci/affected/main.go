// Command affected prints the modules a change can affect, each with
// the reason it was chosen (ci.md §One entry point per task, #1661):
// the modules whose files the change touches, every module depending on
// one of those, and every module when the change touches a file the
// root owns. The modules and the edges no workspace file declares are
// tooling/ci/modules; the rest are read from go.work's go.mod files and
// from pnpm `workspace:` dependencies.
//
// It runs from the repository root, as `make affected BASE=<ref>` does.
// The change is everything between the merge base of <ref> and HEAD and
// the working tree, so a local run counts what is not committed yet.
//
// AFFECTED_EVERY, when set, selects every module with it as the reason:
// a promotion into the branch releases are cut from runs them all.
// AFFECTED_OUTPUT, when set, names a file the selection is appended to
// as a `ci=` line, a JSON list of the jobs that run the selected
// modules' gates, each the modules of one job apart by a space, and a
// `package=` line, true or false, in the form GitHub Actions reads from
// $GITHUB_OUTPUT.
//
// A module AFFECTED_OWN_JOB names has a job of its own, and the others
// share one: setting a runner up takes longer than most of their gates,
// and each job waits for a runner of its own.
//
// `package` says whether the package jobs have to run (ADR-0392). They
// run unless every changed file is one known to reach no package:
// documents, tests and test data. A file not known to be one of those
// counts as an input. AFFECTED_EVERY packages whatever changed.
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

const table = "tooling/ci/modules"

var (
	// What the repository root owns: a change to any of them can reach
	// every module. A path ending in / is a folder.
	rootFiles = []string{
		"go.work", "go.work.sum", "package.json", "pnpm-lock.yaml",
		"pnpm-workspace.yaml", "Makefile", ".gitignore", ".github/",
		"tooling/", "packaging/",
	}
	// Workspace modules this selection does not cover. bot/ is a tree
	// of its own with its own workflows (.github/workflows/bot-*), so a
	// change under it selects no module here: the two are kept apart on
	// purpose (ADR-0218). The one edge across is bot/api, the module
	// garam reaches a bot through: a change under bot/api selects every
	// module here whose go.mod requires it, so a breaking change to it
	// is tested where it breaks.
	workspaceExclude = []string{"bot", "bot/api", "bot/operator"}

	goWorkEntry  = regexp.MustCompile(`^[[:space:]]*\./([^[:space:])]*)`)
	pnpmEntry    = regexp.MustCompile(`^[[:space:]]*-[[:space:]]*([^[:space:]#]*)`)
	moduleLine   = regexp.MustCompile(`^module[[:space:]]*(.*)`)
	packageName  = regexp.MustCompile(`^  "name": "(.*)",$`)
	ciTarget     = regexp.MustCompile(`(?m)^ci:`)
	botAPIModule = "github.com/garamsh/garam/bot/api"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "affected:", err)
		os.Exit(1)
	}
}

// request is what the caller asks: the ref to read the change from, and
// the three settings the environment carries.
type request struct {
	base, every, output string
	ownJob              []string
}

func run(args []string, stdout io.Writer) error {
	if len(args) != 1 || args[0] == "" {
		return errors.New("no base — usage: make affected BASE=<ref>")
	}
	ownJob := os.Getenv("AFFECTED_OWN_JOB")
	if ownJob == "" {
		ownJob = "garam-desktop"
	}
	return affected(".", request{
		base:   args[0],
		every:  os.Getenv("AFFECTED_EVERY"),
		output: os.Getenv("AFFECTED_OUTPUT"),
		ownJob: strings.Fields(ownJob),
	}, stdout)
}

// graph is the modules in the table's order, and for each the modules
// depending on it in the order the edges were read.
type graph struct {
	modules    []string
	dependents map[string][]string
}

// selection is the modules chosen, each with the first reason it was.
type selection struct {
	order  []string
	reason map[string]string
}

func (s *selection) add(module, reason string) bool {
	if _, ok := s.reason[module]; ok {
		return false
	}
	s.order = append(s.order, module)
	s.reason[module] = reason
	return true
}

// affected reads the repository at root and prints the selection.
func affected(root string, req request, stdout io.Writer) error {
	g, err := readGraph(root, req.ownJob)
	if err != nil {
		return err
	}
	chosen := &selection{reason: map[string]string{}}
	var packaged string
	if req.every != "" {
		for _, m := range g.modules {
			chosen.add(m, req.every)
		}
		fmt.Fprintf(stdout, "affected: every module — %s\n", req.every)
		packaged = req.every
	} else {
		packaged, err = selectChanged(root, req.base, g, chosen, stdout)
		if err != nil {
			return err
		}
	}
	return report(root, req, g, chosen, packaged, stdout)
}

// selectChanged selects the modules the change since base touches and
// those depending on them, and returns why the package jobs have to
// run, or nothing.
func selectChanged(root, base string, g graph, chosen *selection, stdout io.Writer) (string, error) {
	out, err := git(root, "merge-base", base, "HEAD")
	if err != nil {
		return "", fmt.Errorf("git found no merge base of %s and HEAD", base)
	}
	mergeBase := strings.TrimSpace(out)
	out, err = git(root, "diff", "--name-only", "--no-renames", "-z", mergeBase, "--")
	if err != nil {
		return "", fmt.Errorf("git diff: %w", err)
	}
	files := slices.DeleteFunc(strings.Split(out, "\x00"), func(f string) bool { return f == "" })
	fmt.Fprintf(stdout, "affected: %d files changed since %s (merge base %.12s), read by git diff against the working tree\n",
		len(files), base, mergeBase)

	var packaged string
	var outside []string
	for _, f := range files {
		if packaged == "" && !reachesNoPackage(f) {
			packaged = "changed (" + f + ")"
		}
		if rootFile(f) {
			for _, m := range g.modules {
				chosen.add(m, "root file "+f)
			}
			continue
		}
		if strings.HasPrefix(f, "bot/api/") {
			for _, m := range g.modules {
				goMod, err := read(root, m, "go.mod")
				if err != nil {
					return "", err
				}
				if requires(goMod, botAPIModule) {
					chosen.add(m, "requires bot/api, changed ("+f+")")
				}
			}
		}
		// The public skills are no module; tooling builds and checks
		// them.
		if strings.HasPrefix(f, "skills/") {
			chosen.add("tooling", "the public skills, changed ("+f+")")
			continue
		}
		if m := moduleOf(g.modules, f); m != "" {
			chosen.add(m, "changed ("+f+")")
			continue
		}
		// Outside every module, only documents and bot/, which has its
		// own workflows, are known to need none here. Any other file
		// selects them all.
		if strings.HasPrefix(f, "docs/") || strings.HasPrefix(f, "bot/") || strings.HasSuffix(f, ".md") {
			outside = append(outside, f)
			continue
		}
		for _, m := range g.modules {
			chosen.add(m, "unknown file "+f)
		}
	}
	if len(outside) > 0 {
		fmt.Fprintf(stdout, "affected: in no module, so selecting none: %s\n", strings.Join(outside, " "))
	}

	// Every module depending on a selected one, until none is added.
	for added := true; added; {
		added = false
		for _, m := range slices.Clone(chosen.order) {
			for _, n := range g.dependents[m] {
				if chosen.add(n, "depends on "+m) {
					added = true
				}
			}
		}
	}
	return packaged, nil
}

func report(root string, req request, g graph, chosen *selection, packaged string, stdout io.Writer) error {
	fmt.Fprintf(stdout, "affected: %d of %d modules\n", len(chosen.order), len(g.modules))
	var jobs, shared []string
	for _, m := range g.modules {
		reason, ok := chosen.reason[m]
		if !ok {
			continue
		}
		fmt.Fprintf(stdout, "  %s: %s\n", m, reason)
		makefile, err := read(root, m, "Makefile")
		if err != nil {
			return err
		}
		if !ciTarget.MatchString(makefile) {
			continue
		}
		if slices.Contains(req.ownJob, m) {
			jobs = append(jobs, `"`+m+`"`)
		} else {
			shared = append(shared, m)
		}
	}
	if len(shared) > 0 {
		jobs = append(jobs, `"`+strings.Join(shared, " ")+`"`)
	}
	if packaged != "" {
		fmt.Fprintf(stdout, "affected: package — %s\n", packaged)
	} else {
		fmt.Fprintln(stdout, "affected: no package — only documents, tests or test data changed")
	}
	if req.output == "" {
		return nil
	}
	ci := strings.Join(jobs, ",")
	f, err := os.OpenFile(req.output, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "ci=[%s]\npackage=%t\n", ci, packaged != "")
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "affected: ci=[%s] written to %s\n", ci, req.output)
	return nil
}

// readGraph reads the table and the edges: the table's, then go.mod
// requires between Go modules, then pnpm workspace: dependencies
// between packages. It refuses a table that does not agree with the
// tree.
func readGraph(root string, ownJob []string) (graph, error) {
	g := graph{dependents: map[string][]string{}}
	content, err := os.ReadFile(filepath.Join(root, table))
	if errors.Is(err, fs.ErrNotExist) {
		return g, fmt.Errorf("%s not found — run from the repository root", table)
	}
	if err != nil {
		return g, err
	}
	var rows [][]string
	for line := range strings.SplitSeq(string(content), "\n") {
		line, _, _ = strings.Cut(line, "#")
		if fields := strings.Fields(line); len(fields) > 0 {
			rows = append(rows, fields)
			g.modules = append(g.modules, fields[0])
		}
	}
	if len(rows) == 0 {
		return g, fmt.Errorf("%s lists no module", table)
	}

	listed := func(m string) bool { return slices.Contains(g.modules, m) }
	for _, m := range g.modules {
		if _, err := os.Stat(filepath.Join(root, m, "Makefile")); err != nil {
			return g, fmt.Errorf("%s lists %s, and %s/Makefile does not exist", table, m, m)
		}
	}
	for _, m := range ownJob {
		if !listed(m) {
			return g, fmt.Errorf("AFFECTED_OWN_JOB names %s, and %s lists no such module", m, table)
		}
	}
	for _, row := range rows {
		for _, dep := range row[1:] {
			if !listed(dep) {
				return g, fmt.Errorf("%s names %s as a dependency, and lists no such module", table, dep)
			}
			g.dependents[dep] = append(g.dependents[dep], row[0])
		}
	}

	// Every module a workspace file names is in the table.
	for _, w := range []struct {
		file  string
		entry *regexp.Regexp
	}{{"go.work", goWorkEntry}, {"pnpm-workspace.yaml", pnpmEntry}} {
		content, err := read(root, "", w.file)
		if err != nil {
			return g, err
		}
		for _, name := range submatches(content, w.entry) {
			if name != "" && !slices.Contains(workspaceExclude, name) && !listed(name) {
				return g, fmt.Errorf("%s is a workspace module and %s does not list it", name, table)
			}
		}
	}

	goMods, packages := map[string]string{}, map[string]string{}
	for _, m := range g.modules {
		if goMods[m], err = read(root, m, "go.mod"); err != nil {
			return g, err
		}
		if packages[m], err = read(root, m, "package.json"); err != nil {
			return g, err
		}
	}
	for _, m := range g.modules {
		if paths := submatches(goMods[m], moduleLine); len(paths) == 1 {
			for _, n := range g.modules {
				if n != m && requires(goMods[n], paths[0]) {
					g.dependents[m] = append(g.dependents[m], n)
				}
			}
		}
		if names := submatches(packages[m], packageName); len(names) == 1 {
			for _, n := range g.modules {
				if n != m && strings.Contains(packages[n], `"`+names[0]+`": "workspace:`) {
					g.dependents[m] = append(g.dependents[m], n)
				}
			}
		}
	}
	return g, nil
}

// read returns a file's content, and nothing for one that is not there.
func read(root, module, name string) (string, error) {
	content, err := os.ReadFile(filepath.Join(root, module, name))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(content), err
}

// submatches returns the first group of every line pattern matches.
func submatches(content string, pattern *regexp.Regexp) []string {
	var found []string
	for line := range strings.SplitSeq(content, "\n") {
		if m := pattern.FindStringSubmatch(line); m != nil {
			found = append(found, m[1])
		}
	}
	return found
}

// requires reports whether the go.mod requires the module path, on a
// require line or inside a require block.
func requires(goMod, path string) bool {
	return regexp.MustCompile(`(?m)^([ \t]|require[ \t]+)` + regexp.QuoteMeta(path) + `[ \t]+v`).MatchString(goMod)
}

// moduleOf returns the module a path falls in: the longest module
// folder holding it.
func moduleOf(modules []string, path string) string {
	best := ""
	for _, m := range modules {
		if len(m) > len(best) && strings.HasPrefix(path, m+"/") {
			best = m
		}
	}
	return best
}

func rootFile(path string) bool {
	return slices.ContainsFunc(rootFiles, func(r string) bool {
		if strings.HasSuffix(r, "/") {
			return strings.HasPrefix(path, r)
		}
		return path == r
	})
}

// reachesNoPackage reports a file no package is built from or checked
// by.
func reachesNoPackage(path string) bool {
	for _, prefix := range []string{"docs/", "skills/", "testdata/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	for _, suffix := range []string{".md", "_test.go", ".test.ts", ".test.tsx"} {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	return strings.Contains(path, "/testdata/")
}

func git(root string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	return string(out), err
}
