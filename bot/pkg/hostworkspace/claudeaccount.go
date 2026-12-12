package hostworkspace

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// ClaudeHarness is the harness whose login is a long-lived token the daemon signs in itself, not a
// folder of an engine's own login files (bot ADR 0058). It is kept as accounts with its own store
// (bot ADR 0073), so it is not in EnginePath, which names the logins the daemon copies into a
// workspace and renews.
const ClaudeHarness = "claude-code"

// maxClaudeToken is the longest token the store takes.
const maxClaudeToken = 4096

// claudeTokenShape is what `claude setup-token` prints: the token's prefix and its alphabet.
var claudeTokenShape = regexp.MustCompile(`^sk-ant-oat[0-9]{2}-[A-Za-z0-9_-]{20,}$`)

// AccountHarness reports whether the harness's login can be kept as accounts: an engine of
// EnginePath or the Claude token.
func AccountHarness(harness string) bool {
	_, engine := EnginePath[harness]

	return engine || harness == ClaudeHarness
}

// ClaudeAccount names the Claude account the token in dir holds: a digest of the token, because a
// token proves no account (it names no email and carries no claims the daemon can read). The same
// token is the same account, whichever folder holds it. The file is read without following a link,
// as a regular file of bounded size, and the token appears in no error.
func ClaudeAccount(dir string) (string, error) {
	token, err := readClaudeToken(dir)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(token))

	return "claude/" + hex.EncodeToString(sum[:]), nil
}

// readClaudeToken reads the token of dir once and answers it trimmed, refusing a file that is no token
// of the shape `claude setup-token` prints. It is the one place a token is read and checked.
func readClaudeToken(dir string) (string, error) {
	files, err := loginFiles(dir, []string{claudeTokenFile})
	if err != nil {
		return "", err
	}
	token := trimToken(files[claudeTokenFile])
	if len(token) > maxClaudeToken || !claudeTokenShape.MatchString(token) {
		return "", errors.New("the folder holds no Claude token of the shape `claude setup-token` prints")
	}

	return token, nil
}

// trimToken drops the line ends and spaces around a token file's content.
func trimToken(raw []byte) string {
	start, end := 0, len(raw)
	for start < end && isTokenSpace(raw[start]) {
		start++
	}
	for end > start && isTokenSpace(raw[end-1]) {
		end--
	}

	return string(raw[start:end])
}

func isTokenSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\r' || b == '\n' }

// importClaudeTo makes the account folder store hold the token of from and nothing else: the folder
// 0700, the token 0600 with no refresh token and no account record, replaced whole.
func importClaudeTo(from, store string) error {
	token, err := readClaudeToken(from)
	if err != nil {
		return fmt.Errorf("%s holds no Claude token: %w", from, err)
	}
	if err := os.MkdirAll(filepath.Dir(store), 0o700); err != nil {
		return err
	}
	staged := store + ".import"
	if err := os.RemoveAll(staged); err != nil {
		return err
	}
	if err := writeLoginDir(staged, map[string][]byte{claudeTokenFile: []byte(token)}); err != nil {
		_ = os.RemoveAll(staged)
		return err
	}

	return swapStore(store, staged)
}
