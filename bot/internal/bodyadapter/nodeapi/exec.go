// Package nodeapi reaches a body's computer through exec of the node API.
package nodeapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	bodyv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/body/v1alpha1"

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

// computerPlugin is the name the body's spec gives the plugin that works on the computer.
const computerPlugin = "computer"

// Computer is the one Sandbox that is a body's computer, reached through exec of the node API.
type Computer struct {
	// URL is the node API's base URL, https.
	URL, Namespace, Sandbox string
	// Token is sent as the bearer token. It is the placeholder the gateway puts the token in the
	// place of, and is not secret.
	Token string
	// Gateway is the Unix socket of the container's gateway, which is told the whole address as an
	// HTTP proxy is and carries the call on over TLS.
	Gateway string
}

var _ bodyadapter.Computer = Computer{}

// Of is the computer that the spec's plugin "computer" works on, reached through gateway: its
// settings url, namespace and sandbox, and as the token the placeholder of the secret of its box
// that its setting secret names (ADR 0153 decision 5).
func Of(spec *bodyv1.Spec, gateway string) (Computer, error) {
	for _, plugin := range spec.GetPlugins() {
		if plugin.GetName() != computerPlugin {
			continue
		}
		settings := plugin.GetSettings().GetFields()
		computer := Computer{
			URL:       settings["url"].GetStringValue(),
			Namespace: settings["namespace"].GetStringValue(),
			Sandbox:   settings["sandbox"].GetStringValue(),
			Gateway:   gateway,
		}
		secret := settings["secret"].GetStringValue()
		for _, named := range []struct{ name, value string }{
			{"url", computer.URL}, {"namespace", computer.Namespace}, {"sandbox", computer.Sandbox}, {"secret", secret},
		} {
			if named.value == "" {
				return Computer{}, fmt.Errorf("the plugin %q has no setting %q", computerPlugin, named.name)
			}
		}
		for _, held := range plugin.GetBox().GetSecrets() {
			if held.GetName() == secret {
				computer.Token = held.GetPlaceholder()
			}
		}
		if computer.Token == "" {
			return Computer{}, fmt.Errorf("the box of the plugin %q has no placeholder for its setting %q", computerPlugin, "secret")
		}
		if _, err := computer.target(); err != nil {
			return Computer{}, err
		}

		return computer, nil
	}

	return Computer{}, fmt.Errorf("the body's spec has no plugin %q", computerPlugin)
}

// EndProcesses runs the helper in the computer, which exits 0 once nothing is left.
func (n Computer) EndProcesses(ctx context.Context) error {
	target, err := n.target()
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string][]string{"command": {HelperPath, endCommand}})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+n.Token)
	request.Header.Set("Content-Type", "application/json")
	client := n.client()
	defer client.CloseIdleConnections()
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

// target is the address of the Sandbox's exec as the gateway is told it: the gateway speaks TLS to
// the node and has to see the port, the default one too.
func (n Computer) target() (string, error) {
	base, err := url.Parse(n.URL)
	if err != nil || base.Scheme != "https" || base.Host == "" {
		return "", errors.New("the node API's URL is not an https one")
	}
	base.Scheme = "http"
	if base.Port() == "" {
		base.Host = net.JoinHostPort(base.Hostname(), "443")
	}

	return base.JoinPath("v1", "namespaces", n.Namespace, "sandboxes", n.Sandbox, "exec").String(), nil
}

// client is the client of one call.
func (n Computer) client() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: "gateway"}),
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", n.Gateway)
			},
		},
		// A redirected exec would run a second time.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
