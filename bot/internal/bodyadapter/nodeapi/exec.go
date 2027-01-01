// Package nodeapi reaches a body's computer through exec of the node API.
package nodeapi

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/garamsh/garam/bot/internal/bodyadapter"
)

// endCommand is the helper's call that ends what is left in the computer, and HelperPath where the
// agent-sandbox place puts that helper in a computer (pkg/podguest).
const (
	endCommand = "end"
	HelperPath = "/.garam-bot/bin/workspacefile"
)

// The bounds of what is read of an exec's answer.
const (
	maxAnswer = 1 << 20
	maxSaid   = 1 << 10
)

// Computer is the one Sandbox that is a body's computer, reached through exec of the node API.
type Computer struct {
	// URL is the node API's base URL, https.
	URL, Namespace, Sandbox string
	// TokenFile holds what is sent as the bearer token, read for each call. Behind a gateway it is the
	// placeholder the gateway puts the token in the place of.
	TokenFile string
	// Gateway is the Unix socket of the container's gateway, which is told the whole address as an
	// HTTP proxy is and carries the call on over TLS. Empty, the call goes to URL itself.
	Gateway string
	// CAFile holds the authority of the node API's certificate where there is no gateway. Empty, the
	// system's.
	CAFile string
}

var _ bodyadapter.Computer = Computer{}

// EndProcesses runs the helper in the computer, which exits 0 once nothing is left.
func (n Computer) EndProcesses(ctx context.Context) error {
	client, target, err := n.client()
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	token, err := os.ReadFile(n.TokenFile)
	if err != nil {
		return fmt.Errorf("read the computer's token: %w", err)
	}
	body, err := json.Marshal(map[string][]string{"command": {HelperPath, endCommand}})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	request.Header.Set("Content-Type", "application/json")
	answer, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("exec in the computer: %w", err)
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("exec in the computer: the node API answered %s", answer.Status)
	}

	return ended(answer.Body)
}

// ended reads the lines of an exec's answer to its exit.
func ended(answer io.Reader) error {
	lines := json.NewDecoder(io.LimitReader(answer, maxAnswer))
	var said []byte
	for {
		var line struct {
			Stream string `json:"stream"`
			Data   []byte `json:"data"`
			Exit   *struct {
				Code   int    `json:"code"`
				Reason string `json:"reason"`
			} `json:"exit"`
		}
		if err := lines.Decode(&line); err != nil {
			return fmt.Errorf("the exec's answer broke off: %w", err)
		}
		switch {
		case line.Exit != nil:
			if line.Exit.Code == 0 && line.Exit.Reason == "" {
				return nil
			}

			return fmt.Errorf("exit %d %s: %s", line.Exit.Code, line.Exit.Reason, strings.TrimSpace(string(said)))
		case line.Stream == "stderr":
			said = append(said, line.Data[:min(len(line.Data), maxSaid-len(said))]...)
		}
	}
}

// client is the client of one call and the address of the Sandbox's exec for it.
func (n Computer) client() (*http.Client, string, error) {
	base, err := url.Parse(n.URL)
	if err != nil || base.Scheme != "https" || base.Host == "" {
		return nil, "", errors.New("the node API's URL is not an https one")
	}
	transport := &http.Transport{}
	switch {
	case n.Gateway != "":
		// The gateway speaks TLS to the node and has to see the port, the default one too.
		base.Scheme = "http"
		if base.Port() == "" {
			base.Host = net.JoinHostPort(base.Hostname(), "443")
		}
		transport.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: "gateway"})
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", n.Gateway)
		}
	case n.CAFile != "":
		pem, err := os.ReadFile(n.CAFile)
		if err != nil {
			return nil, "", fmt.Errorf("read the node API's authority: %w", err)
		}
		authorities := x509.NewCertPool()
		if !authorities.AppendCertsFromPEM(pem) {
			return nil, "", errors.New("the node API's authority holds no certificate")
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: authorities, MinVersion: tls.VersionTLS12}
	}
	client := &http.Client{
		Transport: transport,
		// A redirected exec would run a second time.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	return client, base.JoinPath("v1", "namespaces", n.Namespace, "sandboxes", n.Sandbox, "exec").String(), nil
}
