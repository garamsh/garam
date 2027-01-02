package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	"sigs.k8s.io/controller-runtime/pkg/client"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/bodyplace"
	"github.com/garamsh/garam/bot/operator/internal/bodytoken"
	"github.com/garamsh/garam/bot/operator/internal/enginechange"
	enginekube "github.com/garamsh/garam/bot/operator/internal/enginechange/kube"
	"github.com/garamsh/garam/bot/operator/internal/livechannel"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"
	"github.com/garamsh/garam/bot/pkg/sandboxworkspace"
)

// bodiesPlaceName is the name of the place of the Bots whose engine is Adam's body. No workspace is made at
// it by its name: it holds the agent-sandbox place's, with a body beside each.
const bodiesPlaceName = "bodies"

// bodiesOptions turn bots on Adam on (bot ADR 0153). All are given together or none is, but for where a
// body lies: nodeSelector, tolerations and storageClass are each optional.
type bodiesOptions struct {
	namespace    string
	adamImage    string
	adapterImage string
	routes       string
	policyHash   string

	nodeSelector string
	tolerations  string
	storageClass string
}

func (o *bodiesOptions) register(fs *flag.FlagSet) {
	fs.StringVar(&o.namespace, "bodies-namespace", "",
		"The one namespace of the bodies that bots whose harness is adam run on (bot ADR 0153), which holds the "+
			"model keys' Secrets. Empty, no bot runs on Adam. Set with the other --bodies- options.")
	fs.StringVar(&o.adamImage, "bodies-adam-image", "",
		"The image of Adam's programs, <repository>@sha256:<digest>.")
	fs.StringVar(&o.adapterImage, "bodies-adapter-image", "",
		"The image of the body's adapter, <repository>@sha256:<digest>.")
	fs.StringVar(&o.routes, "bodies-routes", "",
		"The model routes of the bodies, as a JSON list of {modelProvider, secret, egressPolicy, host, models, "+
			"maxTaskMicroUSD}.")
	fs.StringVar(&o.policyHash, "bodies-policy-hash", "",
		"The SHA-256 of the text of the bodies' admission policy, which the connector finds the policy by.")
	fs.StringVar(&o.nodeSelector, "bodies-node-selector", "",
		"The node labels a body's Pod is kept to, as a JSON object. Empty, every node.")
	fs.StringVar(&o.tolerations, "bodies-tolerations", "",
		"The tolerations of a body's Pod, as a JSON list of Kubernetes tolerations.")
	fs.StringVar(&o.storageClass, "bodies-storage-class", "",
		"The storage class of a new body's volume. Empty, the cluster's default. A volume that exists keeps its own.")
}

// placement is the node selector and the tolerations of a body's Pod, each nil where its option is empty.
func (o bodiesOptions) placement() (map[string]string, []corev1.Toleration, error) {
	var selector map[string]string
	if err := strictJSON(o.nodeSelector, &selector); err != nil {
		return nil, nil, fmt.Errorf("--bodies-node-selector: %w", err)
	}
	var tolerations []corev1.Toleration
	if err := strictJSON(o.tolerations, &tolerations); err != nil {
		return nil, nil, fmt.Errorf("--bodies-tolerations: %w", err)
	}

	return selector, tolerations, nil
}

// strictJSON decodes the one JSON value of text into into, refusing an unknown field, and leaves into as
// it is where text is empty.
func strictJSON(text string, into any) error {
	if text == "" {
		return nil
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("holds more than one JSON value")
	}

	return nil
}

// on is whether the options turn bodies on.
func (o bodiesOptions) on() (bool, error) {
	given := []string{o.namespace, o.adamImage, o.adapterImage, o.routes, o.policyHash}
	set := 0
	for _, value := range given {
		if value != "" {
			set++
		}
	}
	if set != 0 && set != len(given) {
		return false, errors.New("--bodies-namespace, --bodies-adam-image, --bodies-adapter-image, --bodies-routes " +
			"and --bodies-policy-hash are given together or not at all")
	}
	return set != 0, nil
}

// bodies are what the bodies' place is made of. The connector makes the workspace access after the place,
// and reads the declarations after both, so each of these is given what it asks of the later one by field.
type bodies struct {
	place  workspaceaccess.Place
	tokens *bodytoken.Service
	change *enginechange.Service
	// engine answers adam's entry of a report, and false where no body can be made.
	engine func(context.Context) (connection.Engine, bool, error)

	// service is the workspace access, once it is made.
	service workspaceaccess.Service
	// bot answers the Bots this record applied, once the declarations are read.
	bot func(namespace, name string) (tokenbroker.Bot, bool)
}

// bodiesOf builds the bodies' place beside sandboxes, whose place at sandbox it follows in all but the
// workspace's provider and its tokens: the computer is given no model route, and its tokens stay at the
// gateway (bot ADR 0153 decisions 4 and 11). It answers nil where bodies are off.
func bodiesOf(
	o workspaceOptions, env workspaceEnv, sandbox workspaceaccess.Place, sandboxes workspace.Provider,
) (*bodies, error) {
	on, err := o.bodies.on()
	if err != nil || !on {
		return nil, err
	}
	switch {
	case sandboxes == nil || o.sandboxNodeAudience == "":
		return nil, errors.New("--bodies-namespace needs the agent-sandbox place and its node API")
	case env.tasks == nil || env.controllers == nil || sandbox.Tools == nil:
		return nil, errors.New("--bodies-namespace needs the tool relay and the agent-sandbox place at the chart's " +
			"tool proxy")
	}
	routes, err := bodyplace.ParseRoutes(o.bodies.routes)
	if err != nil {
		return nil, fmt.Errorf("--bodies-routes: %w", err)
	}
	nodeSelector, tolerations, err := o.bodies.placement()
	if err != nil {
		return nil, err
	}
	computers, ok := sandboxes.(bodyworkspace.Workspaces)
	runs, keeps := sandboxes.(enginekube.Runs)
	if !ok || !keeps {
		return nil, errors.New("the agent-sandbox provider holds no bodies")
	}
	objects, err := dynamic.NewForConfig(env.rest)
	if err != nil {
		return nil, fmt.Errorf("build the bodies' client: %w", err)
	}
	scheme := runtime.NewScheme()
	if err := botv1.AddToScheme(scheme); err != nil {
		return nil, err
	}
	live, err := client.New(env.reads, client.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("build the bodies' Bot client: %w", err)
	}

	b := &bodies{}
	what, err := bodyplace.New(bodyplace.Config{
		Release: env.release, Computers: computers, Bots: env.bots, Providers: env.providers, Routes: routes,
		Endpoint: nodeEndpointOf(objects, o.sandboxNamespace), ComputerNamespace: o.sandboxNamespace,
		Tools: func(ctx context.Context, bot workspaceaccess.Bot, uid string) ([]access.Tool, error) {
			return b.service.Endpoints(ctx, bot, uid, bodiesPlaceName)
		},
	})
	if err != nil {
		return nil, err
	}
	provider, err := bodyworkspace.New(bodyworkspace.Config{
		Rest: env.rest, Computers: computers, Bodies: what,
		Namespace: o.bodies.namespace, ComputerNamespace: o.sandboxNamespace,
		AdamImage: o.bodies.adamImage, AdapterImage: o.bodies.adapterImage, Routes: routes.Places(),
		Policy: env.release.Namespace + "." + env.release.Name + "-bodies", PolicyHash: o.bodies.policyHash,
		NodeSelector: nodeSelector, Tolerations: tolerations, StorageClass: o.bodies.storageClass,
		Log: env.log,
	})
	if err != nil {
		return nil, fmt.Errorf("build the bodies' provider: %w", err)
	}
	b.tokens, err = bodytoken.New(bodytoken.Config{
		Kube: env.kube, Namespace: o.bodies.namespace, ComputerNamespace: o.sandboxNamespace,
		Audience: o.sandboxNodeAudience, Place: bodiesPlaceName, Tools: lateTools{b}, Issuer: sandbox.Tools,
		Ways: env.tasks, Workspace: brokerWorkspace(objects, o.sandboxNamespace, env.release),
		Bot: func(namespace, name string) (tokenbroker.Bot, bool) {
			if b.bot == nil {
				return tokenbroker.Bot{}, false
			}
			return b.bot(namespace, name)
		},
	})
	if err != nil {
		return nil, err
	}
	b.change, err = enginechange.New(enginechange.Config{
		Records: enginekube.Records{Runs: runs}, Words: enginekube.Words{Client: live},
		Bodies: engineBodies{provider}, Log: env.log,
	})
	if err != nil {
		return nil, err
	}
	b.engine = adamOf(what.Served, provider.Makes)
	b.place = sandbox
	b.place.Provider, b.place.Boxes = provider, b.tokens
	b.place.Model, b.place.Providers = nil, nil

	return b, nil
}

// lateTools are the workspace access's tools, which it answers once it is made.
type lateTools struct{ b *bodies }

// Tool implements bodytoken.Tools.
func (l lateTools) Tool(
	ctx context.Context, bot workspaceaccess.Bot, uid, provider, name string,
) (workspaceaccess.PlaceTool, bool, error) {
	return l.b.service.Tool(ctx, bot, uid, provider, name)
}

// engineBodies ends a body by its workspace's name.
type engineBodies struct{ provider *bodyworkspace.Provider }

// DeleteBody implements enginechange.Bodies.
func (e engineBodies) DeleteBody(ctx context.Context, name string) error {
	return e.provider.DeleteBody(ctx, workspace.Name(name))
}

// Renew implements enginechange.Bodies.
func (e engineBodies) Renew(ctx context.Context, name string) error {
	return e.provider.Renew(ctx, workspace.Name(name))
}

// Halt implements enginechange.Bodies.
func (e engineBodies) Halt(ctx context.Context, name string) (bool, error) {
	return e.provider.Halt(ctx, workspace.Name(name))
}

// nodeEndpointOf answers the base URL of the node API of the agent-sandbox place's Sandbox name, and false
// while the Sandbox names none.
func nodeEndpointOf(objects dynamic.Interface, namespace string) func(context.Context, string) (string, bool, error) {
	return func(ctx context.Context, name string) (string, bool, error) {
		sandbox, err := objects.Resource(sandboxResource).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		raw := sandbox.GetAnnotations()[livechannel.AnnotationNodeEndpoint]
		if raw == "" {
			return "", false, nil
		}
		url, err := livechannel.NodeEndpoint(raw)
		if err != nil {
			return "", false, err
		}
		return url.String(), true, nil
	}
}

var (
	_ bodytoken.Tools          = lateTools{}
	_ enginechange.Bodies      = engineBodies{}
	_ workspaceaccess.Boxes    = (*bodytoken.Service)(nil)
	_ bodyworkspace.Workspaces = (*sandboxworkspace.Provider)(nil)
)
