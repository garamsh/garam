package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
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
// release's two places, whose labels name this release and the Bot each runs: by the UID of a place's
// Pod, or as a Sandbox of the agent-sandbox place or a Pod of the Pod place named <namespace>/<name>.
// The Pods it answers are listed by their Run.
func usageReceiver(o options, w workspaceOptions, env usageEnv, senders []string) (*usage.Receiver, *usage.Pods) {
	declarations := env.declarations
	pods := usage.NewPods(usage.PodsConfig{
		List: func(ctx context.Context) (map[string]usage.Workspace, error) {
			return releasePods(ctx, env, w.sandboxNamespace, w.namespace)
		},
		Log: env.log,
	})
	return usage.NewReceiver(usage.Config{
		Pods:     pods,
		Senders:  senders,
		Audience: o.usageAudience,
		Keys:     env.keys,
		Workspace: func(ctx context.Context, namespace, name string) (usage.Workspace, bool, error) {
			var found map[string]string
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
				found = sandbox.GetLabels()
			case namespace == w.namespace:
				pod, err := env.kube.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
				if apierrors.IsNotFound(err) {
					return usage.Workspace{}, false, nil
				}
				if err != nil {
					return usage.Workspace{}, false, err
				}
				found = pod.Labels
			default:
				return usage.Workspace{}, false, nil
			}
			bot, ok := releaseWorkspace(env.release, found)
			return bot, ok, nil
		},
		Bot: func(namespace, name string) (string, string, bool) {
			applied, ok := declarations.Bot(namespace, name)
			return applied.DeclarationID, applied.UID, ok
		},
		Buffer: env.buffer,
		Log:    env.log,
	}), pods
}

// releaseWorkspace answers the Bot a workspace object's labels name, and false for another release's.
func releaseWorkspace(release workspaceaccess.Release, of map[string]string) (usage.Workspace, bool) {
	if of[workspaceaccess.LabelReleaseNamespace] != release.Namespace ||
		of[workspaceaccess.LabelReleaseName] != release.Name {
		return usage.Workspace{}, false
	}
	return usage.Workspace{
		BotNamespace: of[workspaceaccess.LabelBotNamespace],
		BotName:      of[workspaceaccess.LabelBotName],
		BotUID:       of[workspaceaccess.LabelBotUID],
	}, true
}

// releasePods answers, by UID, the Pods of this release's workspaces in the places' namespaces, an empty
// one being a place that is off.
func releasePods(ctx context.Context, env usageEnv, namespaces ...string) (map[string]usage.Workspace, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	selector := labels.Set{
		workspaceaccess.LabelReleaseNamespace: env.release.Namespace,
		workspaceaccess.LabelReleaseName:      env.release.Name,
	}.String()
	found := map[string]usage.Workspace{}
	for _, namespace := range namespaces {
		if namespace == "" {
			continue
		}
		pods, err := env.kube.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
		if err != nil {
			return nil, fmt.Errorf("list the Pods of %s: %w", namespace, err)
		}
		for _, pod := range pods.Items {
			if w, ok := releaseWorkspace(env.release, pod.Labels); ok {
				found[string(pod.UID)] = w
			}
		}
	}
	return found, nil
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
