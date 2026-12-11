package hostworkspace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// maxAuthFile is the most of an engine's auth file read for its account.
const maxAuthFile = 1 << 20

func readAuth(dir string) ([]byte, error) {
	f, err := os.Open(filepath.Join(dir, "auth.json")) //nolint:gosec // the provider names the folder
	if err != nil {
		return nil, errors.New("the folder holds no auth.json")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxAuthFile+1))
	if err != nil || len(raw) > maxAuthFile {
		return nil, errors.New("auth.json cannot be read or is too large")
	}

	return raw, nil
}

// CodexAccount is the account Codex's login folder is signed in as: the account id its auth.json
// holds beside the tokens. A folder with no id is not a login (an API key holds none, and is not
// the owner's engine login).
func CodexAccount(dir string) (string, error) {
	raw, err := readAuth(dir)
	if err != nil {
		return "", err
	}
	var auth struct {
		Tokens struct {
			AccountID string `json:"account_id"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(raw, &auth); err != nil || auth.Tokens.AccountID == "" {
		return "", errors.New("auth.json holds no signed-in account")
	}

	return auth.Tokens.AccountID, nil
}

// OpencodeAccount is who opencode's data folder is signed in as: each provider its auth.json holds,
// with the account id of an OAuth login and a digest of an API key, so that a folder with a provider
// added, dropped or signed in as another account is another account. The digest is of the key and is
// not the key.
func OpencodeAccount(dir string) (string, error) {
	raw, err := readAuth(dir)
	if err != nil {
		return "", err
	}
	var auth map[string]struct {
		Type      string `json:"type"`
		AccountID string `json:"accountId"`
		Key       string `json:"key"`
	}
	if err := json.Unmarshal(raw, &auth); err != nil || len(auth) == 0 {
		return "", errors.New("auth.json holds no signed-in provider")
	}
	parts := make([]string, 0, len(auth))
	for provider, a := range auth {
		who := a.AccountID
		switch {
		case a.Type == "api" && a.Key != "":
			sum := sha256.Sum256([]byte(a.Key))
			who = hex.EncodeToString(sum[:8])
		case who == "":
			// Nothing in the entry proves whose it is, and its tokens rotate, so another
			// account's could not be told from a refresh of this one.
			return "", fmt.Errorf("the %s entry of auth.json carries no account id, so its account cannot be proven", provider)
		}
		parts = append(parts, fmt.Sprintf("%s/%s/%s", provider, a.Type, who))
	}
	sort.Strings(parts)

	return strings.Join(parts, "\n"), nil
}

// EnginePath is where each engine whose login location is known keeps it, relative to HOME: the
// folder, its login files and who it is signed in as. Antigravity is not in it: its credential
// folder is not documented (ADR 0064), so its login is not copied.
var EnginePath = map[string]struct {
	Path    string
	Files   []string
	Account func(string) (string, error)
}{
	"codex":    {".codex", []string{"auth.json"}, CodexAccount},
	"opencode": {".local/share/opencode", []string{"auth.json"}, OpencodeAccount},
}
