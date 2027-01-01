package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	botkube "github.com/garamsh/garam/bot/operator/internal/bottoken/kube"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/operator/internal/ownaudience"
	servingkube "github.com/garamsh/garam/bot/operator/internal/replicaserving/kube"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	workspacekube "github.com/garamsh/garam/bot/operator/internal/workspaceaccess/kube"
)

// brokerEnv is what the token broker is built from beside its options.
type brokerEnv struct {
	// bodies are the bodies' place, whose containers the broker answers too, nil where bodies are off.
	bodies       *bodies
	kube         kubernetes.Interface
	dynamic      dynamic.Interface
	release      workspaceaccess.Release
	declarations declaration.Service
	// garamURL and garam reach garam's interface 4 with the record's token.
	garamURL string
	garam    *http.Client
	log      *slog.Logger
	// record is the cluster's record, which a Bot's GRN is built under where garam sent none.
	record string
	// delegation answers the services the Bots' declarations name.
	delegation tokenbroker.Delegator
	// run answers the run a Bot is at.
	run func(uid string) (string, bool)
	// stands answers whether a run of a Bot stands.
	stands func(ctx context.Context, uid, run string) bool
	// held is told until when a gateway may use a token of a run.
	held func(ctx context.Context, uid, run string, until time.Time)
	// ownAudience answers whether a service of the cluster's own accepts an audience.
	ownAudience func(ctx context.Context, audience string) (bool, error)
}

// The ways the connector proves its workload to garam (interface 4's WID-5), and where the projected
// ServiceAccount token is mounted by default.
const (
	workloadProofKubernetes  = "kubernetes"
	workloadProofSPIFFE      = "spiffe"
	defaultWorkloadProofFile = "/var/run/secrets/garam/workload-identity/token"
)

// workloadProof reads --workload-proof: how the workload is proved at garam's delegation exchange. It
// refuses a proof that is neither of the two ways.
func workloadProof(o options) (machinetoken.WorkloadProof, error) {
	file := o.workloadProofFile
	if file == "" {
		file = defaultWorkloadProofFile
	}
	switch o.workloadProof {
	case workloadProofKubernetes, "":
		return machinetoken.KubernetesProof(file), nil
	case workloadProofSPIFFE:
		return machinetoken.SPIFFEProof(file), nil
	default:
		return nil, fmt.Errorf("--workload-proof is %q, and must be %s or %s",
			o.workloadProof, workloadProofKubernetes, workloadProofSPIFFE)
	}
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
		Namespaces: commaList(o.tokenBrokerCANamespaces), Name: o.tokenBrokerCAConfigMap,
	}
	if err := trust.Check(o.releaseNamespace, senders); err != nil {
		return botkube.GatewayTrust{}, err
	}
	return trust, nil
}

// tokenBroker serves the app connection token broker (garam root ADR-0344) to the egress gateways
// senders names, for the agent-sandbox place's workspaces alone: the Pod place's leave by no gateway.
func tokenBroker(o options, w workspaceOptions, env brokerEnv, senders []string) *tokenbroker.Broker {
	config := tokenbroker.Config{
		Senders:     senders,
		Audience:    o.tokenBrokerAudience,
		Reviews:     tokenbroker.KubeReviewer{Kube: env.kube},
		Workspace:   brokerWorkspace(env.dynamic, w.sandboxNamespace, env.release),
		Bot:         brokerBots(env.declarations, env.record),
		Garam:       tokenbroker.HTTPGaram{BaseURL: env.garamURL, Client: env.garam},
		Delegation:  env.delegation,
		Run:         env.run,
		Stands:      env.stands,
		Held:        env.held,
		OwnAudience: env.ownAudience,
		Log:         env.log,
	}
	if env.bodies != nil {
		config.Bodies = env.bodies.tokens
	}
	return tokenbroker.New(config)
}

// brokerBots answers the Bot at namespace/name this record applied, with the services the declaration garam
// sent names. A Bot garam sent no GRN for has the one built from its declaration's identifier.
func brokerBots(declarations declaration.Service, record string) func(namespace, name string) (tokenbroker.Bot, bool) {
	return func(namespace, name string) (tokenbroker.Bot, bool) {
		applied, ok := declarations.Bot(namespace, name)
		if !ok {
			return tokenbroker.Bot{}, false
		}
		grn := applied.GRN
		if grn == "" {
			derived, err := bottoken.BotGRN(record, applied.DeclarationID)
			if err != nil {
				return tokenbroker.Bot{}, false
			}
			grn = string(derived)
		}
		return tokenbroker.Bot{DeclarationID: applied.DeclarationID, GRN: grn, UID: applied.UID,
			Services: servicesOf(applied.Services)}, true
	}
}

// servicesOf are the services a declaration garam sent names, each at the hosts the workspace's connection
// for it names.
func servicesOf(declared []botv1.ServicePermission) map[string]tokenbroker.Service {
	services := make(map[string]tokenbroker.Service, len(declared))
	for _, service := range declared {
		services[service.Name] = tokenbroker.Service{
			Audience: service.Audience, Scope: service.Scope, Hosts: workspaceaccess.ServiceHosts(service.Server),
		}
	}
	return services
}

// serviceAudiences are the audiences no Bot's service may name (interface 1 SVC-2): the place's, garam's own,
// and those the connector's other endpoints and the node API accept.
func serviceAudiences(o options) []string {
	place := placeAudiences(o.workspaces, workspaceEnv{botTokenAudience: o.botTokenAudience})
	all := append(place, o.garamAudience, o.tokenBrokerAudience, o.usageAudience, o.workspaces.sandboxNodeAudience)
	return slices.DeleteFunc(all, func(audience string) bool { return audience == "" })
}

// ownAudiences answers whether a service of the cluster's own accepts an audience: one of own, or the API
// server's ServiceAccount issuer, as keys read it.
func ownAudiences(own []string, keys bottoken.Keys) func(ctx context.Context, audience string) (bool, error) {
	return func(ctx context.Context, audience string) (bool, error) {
		issuer, err := keys.Keys(ctx)
		if err != nil {
			return false, fmt.Errorf("read the API server's issuer: %w", err)
		}
		return ownaudience.Holds(own, issuer.URL, audience), nil
	}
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

// toolProxyRootsEvery is how often the tool proxy's roots are read. It publishes a new root long before it
// serves it, interface 7's TrustOverlap and ten minutes.
const toolProxyRootsEvery = time.Minute

// copyToolProxyRoots keeps the tool proxy's roots in each gateway's copy of the trust bundle until ctx ends.
// It does nothing where bodies are off: only a body's token is put in at a gateway that calls the tool proxy.
func copyToolProxyRoots(
	ctx context.Context, o workspaceOptions, gateway botkube.GatewayTrust, kube kubernetes.Interface,
	every time.Duration, log *slog.Logger,
) error {
	on, err := o.bodies.on()
	if err != nil || !on || len(gateway.Namespaces) == 0 {
		return err
	}
	namespace, name, ok := strings.Cut(o.podToolTrust, "/")
	if !ok {
		return errors.New("--bodies-namespace needs --pod-tool-proxy-trust-configmap, as <namespace>/<name>")
	}
	source := workspacekube.PublishedRoots{Kube: kube, Namespace: namespace, Name: name, Key: servingkube.TrustKey}
	return botkube.CopyRoots(ctx, source.Roots, gateway.ToolProxyStores(kube), every, log)
}
