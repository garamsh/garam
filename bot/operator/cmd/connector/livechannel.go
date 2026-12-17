package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"

	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/livechannel"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// sandboxResource is agent-sandbox's resource, the agent-sandbox place's workspaces.
var sandboxResource = schema.GroupVersionResource{Group: "agents.x-k8s.io", Version: "v1beta1", Resource: "sandboxes"}

// liveChannelEnv is what the live channel is built from beside its options.
type liveChannelEnv struct {
	rest         *rest.Config
	release      workspaceaccess.Release
	declarations declaration.Service
	baseURL      string
	garam        *http.Client
	token        func(ctx context.Context) (string, error)
	invalidate   func(token string)
}

// liveChannel builds the live channel's configuration (operator ADR 0117), or answers nil where it is
// off: the agent-sandbox place off, or no node API credential given. The node API's two files are
// given together or not at all.
func liveChannel(o workspaceOptions, env liveChannelEnv) (*livechannel.Config, error) {
	switch {
	case o.sandboxNodeCredentialFile == "" && o.sandboxNodeCAFile == "":
		return nil, nil
	case o.sandboxNodeCredentialFile == "" || o.sandboxNodeCAFile == "":
		return nil, errors.New("--agent-sandbox-node-api-credential-file and --agent-sandbox-node-api-ca-file are " +
			"given together or not at all")
	case o.sandboxNamespace == "":
		return nil, nil
	}
	node, err := nodeTransport(o.sandboxNodeCAFile)
	if err != nil {
		return nil, err
	}
	dynamicClient, err := dynamic.NewForConfig(env.rest)
	if err != nil {
		return nil, fmt.Errorf("build the Sandbox client: %w", err)
	}
	garamTransport, ok := env.garam.Transport.(*http.Transport)
	if !ok {
		return nil, errors.New("the garam client's transport is not an *http.Transport")
	}
	declarations := env.declarations
	targets := livechannel.SandboxTargets{
		Bot: func(id string) (livechannel.AppliedBot, bool) {
			ref, bot, ok := declarations.BotOf(id)
			return livechannel.AppliedBot{Namespace: ref.Namespace, Name: ref.Name, UID: bot.UID}, ok
		},
		Release:   env.release,
		Namespace: o.sandboxNamespace,
		Sandbox: func(ctx context.Context, name string) (*unstructured.Unstructured, error) {
			return dynamicClient.Resource(sandboxResource).Namespace(o.sandboxNamespace).Get(ctx, name, metav1.GetOptions{})
		},
	}
	credentialFile := o.sandboxNodeCredentialFile
	dialer := livechannel.Dialer{BaseURL: env.baseURL, TLS: garamTransport.TLSClientConfig, Proxy: garamTransport.Proxy}
	return &livechannel.Config{
		Dial:       dialer.Dial,
		Token:      env.token,
		Invalidate: env.invalidate,
		Handler: livechannel.Handler(targets, livechannel.NodeAPI{
			Transport: node,
			Token:     func() (string, error) { return readCredential(credentialFile) },
		}, nil),
	}, nil
}

// nodeTransport reaches the node agents: TLS 1.3 against the roots in caFile alone (mvmd ADR 0125 item
// 4), HTTP/2 where the node offers it, and no proxy, since every node is in the cluster.
func nodeTransport(caFile string) (*http.Transport, error) {
	pem, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("read the node API's roots: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("%s holds no PEM certificate", caFile)
	}
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, errors.New("the default HTTP transport is not an *http.Transport")
	}
	transport := base.Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}
	transport.ForceAttemptHTTP2 = true
	return transport, nil
}

// readCredential reads the projected token kubelet keeps fresh, at each call.
func readCredential(file string) (string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("read the node API credential: %w", err)
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return "", errors.New("the node API credential file is empty")
	}
	return token, nil
}
