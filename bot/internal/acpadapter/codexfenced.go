package acpadapter

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/garamsh/garam/bot/api/engineprograms"
)

// fencedVariable is the variable by which a place says the adapter runs
// in a sandbox of its own, spelled as guest.FencedVariable.
const fencedVariable = "GARAM_BOT_FENCED"

// codexProfile names the permission profile the fenced Codex runs under.
const codexProfile = "garam"

// codexChecked is the Codex codexOverrides were checked with. An older
// one may know no permission profile or reviewer and fail to start.
var codexChecked = []int{0, 172, 0}

// errUnfenced is a Fenced that cannot do its work on what is installed:
// the agent is started as it is.
var errUnfenced = errors.New("the agent keeps its own sandbox")

// codexOverrides are the configuration that has Codex run its commands
// with no sandbox of its own and go on asking. Its modes without a
// sandbox never ask; a permission profile that writes everywhere makes
// no sandbox either, and keeps the approval policy and the reviewer that
// Codex's default mode has. It is not Codex's full access, so a web
// search stays as configured.
var codexOverrides = []string{
	`permissions.` + codexProfile +
		`={filesystem={":root"="write"},network={enabled=true}}`,
	`default_permissions="` + codexProfile + `"`,
	`approval_policy="on-request"`,
	`approvals_reviewer="auto_review"`,
}

// codexFenced writes under home the program codex-acp starts Codex by,
// which adds codexOverrides to the Codex codex-acp ships with, and
// answers the variables that name it and the profile. It is written at
// each start of the agent, so a change the Bot made to it does not stay.
func codexFenced(home string) ([]string, error) {
	codex, err := codexProgram()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUnfenced, err)
	}
	script := "#!/bin/sh\nexec " + shellQuote(codex)
	for _, override := range codexOverrides {
		script += " -c " + shellQuote(override)
	}
	script += ` "$@"` + "\n"
	path := filepath.Join(home, "codex-fenced")
	if err := os.RemoveAll(path); err != nil {
		return nil, fmt.Errorf("replace Codex's starter: %w", err)
	}
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		return nil, fmt.Errorf("write Codex's starter: %w", err)
	}

	return []string{
		"CODEX_PATH=" + path,
		"INITIAL_AGENT_MODE=permission-profile:" + codexProfile,
	}, nil
}

// codexProgram is the Codex the fenced one is started from: the one the
// sandbox names as fetched, whose version the list of engines holds to,
// and else the one codex-acp ships with.
func codexProgram() (string, error) {
	if fetched := os.Getenv(engineprograms.CodexVariable); fetched != "" {
		return fetched, nil
	}
	return bundledCodex()
}

// bundledCodex is the Codex that codex-acp runs where nothing names
// another: the @openai/codex package Node resolves from codex-acp, where
// it can be run and is no older than codexChecked.
func bundledCodex() (string, error) {
	acp, err := exec.LookPath("codex-acp")
	if err == nil {
		acp, err = filepath.EvalSymlinks(acp)
	}
	if err != nil {
		return "", fmt.Errorf("find codex-acp: %w", err)
	}
	for dir := filepath.Dir(acp); ; dir = filepath.Dir(dir) {
		pkg := filepath.Join(dir, "node_modules/@openai/codex")
		codex := filepath.Join(pkg, "bin/codex.js")
		if _, err := os.Stat(codex); err == nil {
			if _, err := exec.LookPath(codex); err != nil {
				return "", fmt.Errorf("run Codex: %w", err)
			}

			return codex, checkCodexVersion(pkg)
		}
		if dir == filepath.Dir(dir) {
			return "", errors.New("codex-acp has no @openai/codex beside it")
		}
	}
}

// checkCodexVersion refuses the package in dir where its version is
// older than codexChecked or cannot be read. A prerelease of
// codexChecked is older than it.
func checkCodexVersion(dir string) error {
	raw, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return fmt.Errorf("read Codex's version: %w", err)
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return fmt.Errorf("read Codex's version: %w", err)
	}
	core, _, prerelease := strings.Cut(manifest.Version, "-")
	var version []int
	for _, part := range strings.Split(core, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return fmt.Errorf("the Codex version %q is not a version", manifest.Version)
		}
		version = append(version, n)
	}
	order := slices.Compare(version, codexChecked)
	if order < 0 || order == 0 && prerelease {
		return fmt.Errorf("the Codex version %s is older than the one checked", manifest.Version)
	}

	return nil
}

// shellQuote is s as one word of a shell's.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
