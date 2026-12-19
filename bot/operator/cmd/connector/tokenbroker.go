package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	botkube "github.com/garamsh/garam/bot/operator/internal/bottoken/kube"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// brokerEnv is what the token broker is built from beside its options.
type brokerEnv struct {
	kube         kubernetes.Interface
	dynamic      dynamic.Interface
	release      workspaceaccess.Release
	declarations declaration.Service
	// garamURL and garam reach garam's interface 4 with the record's token.
	garamURL string
	garam    *http.Client
	log      *slog.Logger
}

// tokenBrokerSenders reads --token-broker-senders, which the broker serves only where garam is on, as it
// asks garam for each token, and beside the agent-sandbox place, whose workspaces alone it serves.
func tokenBrokerSenders(o options, garamOn bool) ([]string, error) {
	senders, err := serviceAccounts("token-broker-senders", o.tokenBrokerSenders)
	switch {
	case err != nil:
		return nil, err
	case len(senders) > 0 && !garamOn:
		return nil, errors.New("--token-broker-senders is set while garam is off: the broker asks garam for each token")
	case len(senders) > 0 && o.workspaces.sandboxNamespace == "":
		return nil, errors.New("--token-broker-senders is set without --agent-sandbox-namespace: the broker serves " +
			"only the agent-sandbox place's workspaces")
	}
	return senders, nil
}

// tokenBrokerCA reads --token-broker-ca-namespaces and --token-broker-ca-configmap beside the senders they
// copy the trust bundle for: each gateway mounts the copy in its own namespace (garam#3131).
func tokenBrokerCA(o options, garamOn bool) (botkube.GatewayTrust, error) {
	senders, err := tokenBrokerSenders(o, garamOn)
	if err != nil {
		return botkube.GatewayTrust{}, err
	}
	trust := botkube.GatewayTrust{
		Namespaces: watchedNamespaces(o.tokenBrokerCANamespaces), Name: o.tokenBrokerCAConfigMap,
	}
	if err := trust.Check(o.releaseNamespace, senders); err != nil {
		return botkube.GatewayTrust{}, err
	}
	return trust, nil
}

// tokenBroker serves the app connection token broker (garam root ADR-0344) to the egress gateways
// senders names, for the agent-sandbox place's workspaces alone: the Pod place's leave by no gateway.
func tokenBroker(o options, w workspaceOptions, env brokerEnv, senders []string) *tokenbroker.Broker {
	declarations := env.declarations
	return tokenbroker.New(tokenbroker.Config{
		Senders:   senders,
		Audience:  o.tokenBrokerAudience,
		Reviews:   tokenbroker.KubeReviewer{Kube: env.kube},
		Workspace: brokerWorkspace(env.dynamic, w.sandboxNamespace, env.release),
		Bot: func(namespace, name string) (string, string, bool) {
			applied, ok := declarations.Bot(namespace, name)
			return applied.DeclarationID, applied.UID, ok
		},
		Garam: tokenbroker.HTTPGaram{BaseURL: env.garamURL, Client: env.garam},
		Log:   env.log,
	})
}

// brokerWorkspace answers the Bot a Sandbox of the agent-sandbox place runs, where its labels name this
// release, and the Sandbox's uid (CTOK-2). A Sandbox of any other namespace is not the release's.
func brokerWorkspace(
	client dynamic.Interface, sandboxNamespace string, release workspaceaccess.Release,
) func(ctx context.Context, namespace, name string) (tokenbroker.Workspace, bool, error) {
	return func(ctx context.Context, namespace, name string) (tokenbroker.Workspace, bool, error) {
		if sandboxNamespace == "" || namespace != sandboxNamespace {
			return tokenbroker.Workspace{}, false, nil
		}
		sandbox, err := client.Resource(sandboxResource).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
			return tokenbroker.Workspace{}, false, nil
		case err != nil:
			return tokenbroker.Workspace{}, false, err
		}
		labels := sandbox.GetLabels()
		if labels[workspaceaccess.LabelReleaseNamespace] != release.Namespace ||
			labels[workspaceaccess.LabelReleaseName] != release.Name {
			return tokenbroker.Workspace{}, false, nil
		}
		return tokenbroker.Workspace{
			UID:          string(sandbox.GetUID()),
			BotNamespace: labels[workspaceaccess.LabelBotNamespace],
			BotName:      labels[workspaceaccess.LabelBotName],
			BotUID:       labels[workspaceaccess.LabelBotUID],
		}, true, nil
	}
}
