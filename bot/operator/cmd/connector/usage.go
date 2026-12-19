package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/usage"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// usageEnv is what the usage receiver is built from beside its options.
type usageEnv struct {
	kube         kubernetes.Interface
	dynamic      dynamic.Interface
	keys         bottoken.Keys
	release      workspaceaccess.Release
	declarations declaration.Service
	buffer       *usage.Buffer
	log          *slog.Logger
}

// serviceAccounts reads a flag of comma-separated <namespace>/<name> ServiceAccounts: --usage-senders
// and --token-broker-senders.
func serviceAccounts(flagName, value string) ([]string, error) {
	var senders []string
	for s := range strings.SplitSeq(value, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		namespace, name, ok := strings.Cut(s, "/")
		if !ok || namespace == "" || name == "" || strings.Contains(name, "/") {
			return nil, fmt.Errorf("--%s holds %q, and must hold <namespace>/<name> ServiceAccounts", flagName, s)
		}
		senders = append(senders, s)
	}
	return senders, nil
}

// usageReceiver serves the egress gateway's events (operator ADR 0119) for the workspaces of the
// release's two places: a Sandbox of the agent-sandbox place, or a Pod of the Pod place, whose labels
// name this release and the Bot it runs.
func usageReceiver(o options, w workspaceOptions, env usageEnv, senders []string) *usage.Receiver {
	declarations := env.declarations
	return usage.NewReceiver(usage.Config{
		Senders:  senders,
		Audience: o.usageAudience,
		Keys:     env.keys,
		Workspace: func(ctx context.Context, namespace, name string) (usage.Workspace, bool, error) {
			var labels map[string]string
			switch {
			case namespace == "":
				return usage.Workspace{}, false, nil
			case namespace == w.sandboxNamespace && env.dynamic != nil:
				sandbox, err := env.dynamic.Resource(sandboxResource).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
				if apierrors.IsNotFound(err) {
					return usage.Workspace{}, false, nil
				}
				if err != nil {
					return usage.Workspace{}, false, err
				}
				labels = sandbox.GetLabels()
			case namespace == w.namespace:
				pod, err := env.kube.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
				if apierrors.IsNotFound(err) {
					return usage.Workspace{}, false, nil
				}
				if err != nil {
					return usage.Workspace{}, false, err
				}
				labels = pod.Labels
			default:
				return usage.Workspace{}, false, nil
			}
			if labels[workspaceaccess.LabelReleaseNamespace] != env.release.Namespace ||
				labels[workspaceaccess.LabelReleaseName] != env.release.Name {
				return usage.Workspace{}, false, nil
			}
			return usage.Workspace{
				BotNamespace: labels[workspaceaccess.LabelBotNamespace],
				BotName:      labels[workspaceaccess.LabelBotName],
				BotUID:       labels[workspaceaccess.LabelBotUID],
			}, true, nil
		},
		Bot: func(namespace, name string) (string, string, bool) {
			applied, ok := declarations.Bot(namespace, name)
			return applied.DeclarationID, applied.UID, ok
		},
		Buffer: env.buffer,
		Log:    env.log,
	})
}

// besideWith serves h at pattern, the usage receiver at usage.Path or the token broker below
// tokenbroker.PathPrefix, and every other request as beside did.
func besideWith(beside http.Handler, pattern string, h http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(pattern, h)
	if beside != nil {
		mux.Handle("/", beside)
	}
	return mux
}
