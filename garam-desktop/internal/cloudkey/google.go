package cloudkey

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/oauth2/google"
)

// googleKinds are the kinds of Google credentials the app takes.
var googleKinds = []google.CredentialsType{
	google.AuthorizedUser, google.ServiceAccount, google.ImpersonatedServiceAccount,
	google.ExternalAccount, google.ExternalAccountAuthorizedUser,
}

// googleCredentials is what of a file of Google credentials says who is
// asked for a token.
type googleCredentials struct {
	Type           google.CredentialsType `json:"type"`
	TokenURI       string                 `json:"token_uri"`
	TokenURL       string                 `json:"token_url"`
	Impersonation  string                 `json:"service_account_impersonation_url"`
	UniverseDomain string                 `json:"universe_domain"`
	Source         *struct {
		URL         string          `json:"url"`
		RegionURL   string          `json:"region_url"`
		VerifyURL   string          `json:"regional_cred_verification_url"`
		SessionURL  string          `json:"imdsv2_session_token_url"`
		Environment string          `json:"environment_id"`
		Executable  json.RawMessage `json:"executable"`
		Certificate json.RawMessage `json:"certificate"`
	} `json:"credential_source"`
	// From are the credentials an impersonation starts from.
	From *googleCredentials `json:"source_credentials"`
}

// takes reports whether raw, a file of Google credentials, is of a kind
// the app takes and has only Google asked. One that is no such file at
// all is taken, and fails as a sign-in.
func takes(raw []byte) bool {
	var c googleCredentials
	return json.Unmarshal(raw, &c) != nil || c.Type == "" || c.googles()
}

func (c googleCredentials) googles() bool {
	if !slices.Contains(googleKinds, c.Type) || c.UniverseDomain != "" && c.UniverseDomain != "googleapis.com" {
		return false
	}
	addresses := []string{c.TokenURI, c.TokenURL, c.Impersonation}
	if s := c.Source; s != nil {
		// A command, and what AWS's metadata says, are no address of
		// Google's.
		if s.Executable != nil || s.Certificate != nil || s.Environment != "" {
			return false
		}
		addresses = append(addresses, s.URL, s.RegionURL, s.VerifyURL, s.SessionURL)
	}
	for _, address := range addresses {
		if address != "" && !isGoogle(address) {
			return false
		}
	}
	return c.From == nil || c.From.googles()
}

// isGoogle reports whether address is an https one of a host of
// Google's.
func isGoogle(address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	host := u.Hostname()
	return host == "accounts.google.com" || strings.HasSuffix(host, ".googleapis.com")
}

// googleFile is the file of Google credentials a key is made of: the
// one named, and where none is the one `gcloud auth application-default
// login` writes in home.
func (k *Keys) googleFile(home, named string) string {
	if named != "" {
		return named
	}
	config := filepath.Join(home, ".config")
	if k.system == "windows" {
		if config = os.Getenv("APPDATA"); config == "" {
			config = filepath.Join(home, "AppData", "Roaming")
		}
	}
	return filepath.Join(config, "gcloud", "application_default_credentials.json")
}
