package bot

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"k8s.io/apimachinery/pkg/util/validation"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// controllerBinding is what a part takes of the binding the assignment carries (interface 9's
// ASSIGN-1, interface 12's BIND-1): the controller's interface 6 server, the roots it is verified
// against, and the file holding the place's credential for it.
type controllerBinding struct {
	botTokenURL    string
	trust          placeTrust
	credentialFile string
}

// parseControllerBinding parses raw, and takes its credential from the file of the binding's name in
// credentialDir.
func parseControllerBinding(raw json.RawMessage, credentialDir string) (*controllerBinding, error) {
	var b daemon.Binding
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("the controller binding: %w", err)
	}
	// The name becomes a file name.
	if len(validation.IsDNS1123Label(b.Name)) > 0 {
		return nil, fmt.Errorf("the controller binding's name %q is not a DNS label", b.Name)
	}
	// The credential and the proof are sent over TLS alone (interface 6's T-1).
	if u, err := url.Parse(b.BotTokenURL); err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("the controller binding %s: botTokenUrl is not an https URL", b.Name)
	}
	pem := []byte(b.Trust)
	if !(&placeTrust{pem: pem}).certificates() {
		return nil, fmt.Errorf("the controller binding %s: trust holds no PEM certificate", b.Name)
	}
	return &controllerBinding{botTokenURL: b.BotTokenURL, trust: placeTrust{pem: pem}, credentialFile: filepath.Join(credentialDir, b.Name)}, nil
}

// tokenSource obtains the bot's token from the binding's server, bound to key.
func (b *controllerBinding) tokenSource(key *ecdsa.PrivateKey, now func() time.Time,
	wait func(ctx context.Context, d time.Duration) error,
) *TokenSource {
	return newTokenSource(b.botTokenURL, b.trust, b.credentialFile, key, now, wait)
}

// messageBinding is the controller binding a bot run alone is given in --controller-binding-file
// (runtime.md §The controller binding): the binding's name, which the Bot's bot.garam.sh/managed-by
// names, where its controller's messages are read, the origin its proofs and signatures name, and
// the file of the roots its certificate chains to.
type messageBinding struct {
	Name             string `json:"name"`
	MessageSourceURL string `json:"messageSourceUrl"`
	MessageOrigin    string `json:"messageOrigin"`
	TrustFile        string `json:"trustFile"`
}

// readMessageBinding reads the binding at path, nil where path is empty. A binding that names no
// binding, no message source, origin or trust file, or a member it does not define, fails the start.
func readMessageBinding(path string) (*messageBinding, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read --controller-binding-file: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var b messageBinding
	if err := decoder.Decode(&b); err != nil {
		return nil, fmt.Errorf("--controller-binding-file: %w", err)
	}
	switch {
	case b.Name == v1alpha1.ManagedByCluster || len(validation.IsDNS1123Label(b.Name)) > 0:
		return nil, fmt.Errorf("--controller-binding-file: the name %q is not a binding's, a DNS label other than %q", b.Name, v1alpha1.ManagedByCluster)
	case b.MessageSourceURL == "" || b.MessageOrigin == "" || b.TrustFile == "":
		return nil, fmt.Errorf("--controller-binding-file %s: messageSourceUrl, messageOrigin and trustFile are given together", b.Name)
	}
	return &b, nil
}
