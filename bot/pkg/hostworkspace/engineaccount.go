package hostworkspace

import (
	"crypto/sha256"
	"encoding/base64"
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

// accountFile is the file of the store, beside the login files, that records whose login the store
// holds. The import writes it from the owner's own login, and a workspace never sees the store, so
// no workspace can change it.
const accountFile = ".account"

// claims reads the claims of a JWT's payload. It does not verify the token's signature: the daemon
// holds no issuer's keys, so what it reads is what the token says, which the account checks
// compare, and are not proof the issuer signed it (ADR 0064).
func claims(token string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("not a JWT")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("not a JWT")
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("not a JWT")
	}

	return out, nil
}

// subjectOf is who a JWT's claims name: its issuer and subject, and the ChatGPT account the token
// names where it carries one. A token with no subject names nobody.
func subjectOf(token string) (string, error) {
	c, err := claims(token)
	if err != nil {
		return "", err
	}
	iss, _ := c["iss"].(string)
	sub, _ := c["sub"].(string)
	if sub == "" {
		return "", errors.New("the token has no subject")
	}
	who := iss + "|" + sub
	if auth, ok := c["https://api.openai.com/auth"].(map[string]any); ok {
		if id, _ := auth["chatgpt_account_id"].(string); id != "" {
			who += "|" + id
		}
	}

	return who, nil
}

// CodexAccount is the account Codex's login folder is signed in as, read from its id token's own
// claims (issuer, subject and ChatGPT account), never from the account_id field beside the tokens,
// which a process that writes the file sets as it likes.
func CodexAccount(dir string) (string, error) {
	raw, err := readAuth(dir)
	if err != nil {
		return "", err
	}
	var auth struct {
		Tokens struct {
			IDToken string `json:"id_token"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(raw, &auth); err != nil || auth.Tokens.IDToken == "" {
		return "", errors.New("auth.json holds no id token")
	}
	who, err := subjectOf(auth.Tokens.IDToken)
	if err != nil {
		return "", fmt.Errorf("auth.json's id token: %w", err)
	}

	return who, nil
}

// OpencodeAccount is who the opencode login in dir's auth.json is signed in as. The file is the
// output of `opencode auth export`, an array of credentials, each with the integration it is for
// and a value: for an OAuth value, the claims of its access token (as CodexAccount reads them) and,
// for a key, a digest of the key, which is not the key. No other field is read. A value that is
// neither, or an OAuth value whose access token is not a JWT with a subject, names nobody, and the
// folder is refused, since its account could not be told from another's (bot ADR 0068).
func OpencodeAccount(dir string) (string, error) {
	raw, err := readAuth(dir)
	if err != nil {
		return "", err
	}
	var auth []struct {
		IntegrationID string `json:"integrationID"`
		Value         struct {
			Type   string `json:"type"`
			Access string `json:"access"`
			Key    string `json:"key"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &auth); err != nil || len(auth) == 0 {
		return "", errors.New("auth.json holds no signed-in integration")
	}
	parts := make([]string, 0, len(auth))
	for _, a := range auth {
		var who string
		switch {
		case a.IntegrationID == "":
			return "", errors.New("an entry of auth.json names no integration")
		case a.Value.Type == "key" && a.Value.Key != "":
			sum := sha256.Sum256([]byte(a.Value.Key))
			who = hex.EncodeToString(sum[:8])
		case a.Value.Type == "oauth":
			var err error
			if who, err = subjectOf(a.Value.Access); err != nil {
				return "", fmt.Errorf("the %s entry of auth.json has no account its access token proves: %w", a.IntegrationID, err)
			}
		default:
			return "", fmt.Errorf("the %s entry of auth.json is of a kind with no account to prove", a.IntegrationID)
		}
		parts = append(parts, fmt.Sprintf("%s/%s/%s", a.IntegrationID, a.Value.Type, who))
	}
	sort.Strings(parts)

	return strings.Join(parts, "\n"), nil
}

// EnginePath is where each engine whose login location is known keeps it, relative to HOME: the
// folder, its login files and who it is signed in as. Antigravity is not in it: its credential
// folder is not documented (ADR 0064), so its login is not copied. opencode's login is the file its
// `auth export` prints, kept as auth.json (bot ADR 0068).
var EnginePath = map[string]struct {
	Path    string
	Files   []string
	Account func(string) (string, error)
}{
	"codex":    {".codex", []string{"auth.json"}, CodexAccount},
	"opencode": {".local/share/opencode", []string{"auth.json"}, OpencodeAccount},
}
