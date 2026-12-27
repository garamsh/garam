package acpadapter

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// fencedVariable is the variable by which a place says the adapter runs
// in a sandbox of its own, spelled as guest.FencedVariable.
const fencedVariable = "GARAM_BOT_FENCED"

// codexProfile names the permission profile the fenced Codex runs under.
const codexProfile = "garam"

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
	codex, err := bundledCodex()
	if err != nil {
		return nil, err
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

// bundledCodex is the Codex that codex-acp runs where nothing names
// another: the @openai/codex package Node resolves from codex-acp.
func bundledCodex() (string, error) {
	acp, err := exec.LookPath("codex-acp")
	if err == nil {
		acp, err = filepath.EvalSymlinks(acp)
	}
	if err != nil {
		return "", fmt.Errorf("find codex-acp: %w", err)
	}
	for dir := filepath.Dir(acp); ; dir = filepath.Dir(dir) {
		codex := filepath.Join(dir, "node_modules/@openai/codex/bin/codex.js")
		if _, err := os.Stat(codex); err == nil {
			return codex, nil
		}
		if dir == filepath.Dir(dir) {
			return "", errors.New("codex-acp has no @openai/codex beside it")
		}
	}
}

// shellQuote is s as one word of a shell's.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
