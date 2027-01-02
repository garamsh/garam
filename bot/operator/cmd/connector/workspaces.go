package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	interface8 "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/harnesscontext"
	"github.com/garamsh/garam/bot/operator/internal/keypins"
	"github.com/garamsh/garam/bot/operator/internal/modelprovider"
	"github.com/garamsh/garam/bot/operator/internal/ownaudience"
	servingkube "github.com/garamsh/garam/bot/operator/internal/replicaserving/kube"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	workspacekube "github.com/garamsh/garam/bot/operator/internal/workspaceaccess/kube"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess/proxyissuer"
	"github.com/garamsh/garam/bot/pkg/podworkspace"
	"github.com/garamsh/garam/bot/pkg/sandboxworkspace"
)

// workspaceOptions configure interface 7 and the providers it runs (ADR 0099). With namespace empty it
// is off, and every other option must be too.
type workspaceOptions struct {
	// bodies turn bots on Adam on.
	bodies    bodiesOptions
	namespace string
	// provider is the provider new workspaces are made at, and defaultCPU, defaultMemory and
	// defaultDisk what each is given of a resource its Bot asks none of (garam ADR 0442 decision 13).
	provider          string
	defaultCPU        string
	defaultMemory     string
	defaultDisk       string
	audience          string
	agentImages       stringList
	helperImage       string
	podEnforcesEgress bool
	podGrowDisk       bool
	podEgressLLMURL   string
	podToolProxyURL   string
	podEgress         string
	maxDials          int
	// harnessContext is what every place's workspaces are told of how much their harness sends its
	// model (bot ADR 0111).
	harnessContext string
	// sandboxNamespace is the agent-sandbox place's one namespace, apart from namespace, its Sandboxes
	// running under sandboxRuntimeClass and ending with sandboxStopGrace; sandboxEgressLLMURL and
	// sandboxToolProxyURL are its workspaces' model gateway and tool proxy (bot ADR 0095). With
	// sandboxNamespace empty the place is off, and its other options must be too.
	sandboxNamespace    string
	sandboxRuntimeClass string
	sandboxStopGrace    time.Duration
	sandboxDataVolume   string
	sandboxStorageClass string
	sandboxEgressLLMURL string
	sandboxToolProxyURL string
	// sandboxEgressProxyURL is the egress gateway's forward proxy a Sandbox reaches the tool proxy
	// through, which a mvmd microVM cannot reach by its ClusterIP (operator ADR 0123). Empty, its
	// workspaces are given no proxy and no gateway host.
	sandboxEgressProxyURL string
	// sandboxNodeCredentialFile is the connector's projected ServiceAccount token for mvmd's node API,
	// and sandboxNodeCAFile the roots its node agents are verified against: given together, the live
	// channel is served on the place's workspaces (operator ADR 0117).
	sandboxNodeCredentialFile string
	sandboxNodeCAFile         string
	// sandboxNodeAudience is that token's audience, which no Bot's service may name.
	sandboxNodeAudience string
	// toolCredentialFile is the Pod place's tool issuer's credential, podToolIssueURL the base URL of
	// its tool proxy's issue surface, podToolTrust the trust ConfigMap that proxy publishes its roots to,
	// as <namespace>/<name>, and podToolCatalogs the namespace of the Bots' tool catalogs
	// (garam-bot-operator ADR 0103). apiAudiences are the other audiences the API server accepts.
	toolCredentialFile string
	podToolIssueURL    string
	podToolTrust       string
	podToolCatalogs    string
	apiAudiences       stringList
	// given are the workspace flags the command line sets, --workspace-namespace aside, read by visit.
	given []string
}

// stringList is a flag given once per value.
type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

func (o *workspaceOptions) register(fs *flag.FlagSet) {
	o.bodies.register(fs)
	fs.StringVar(&o.namespace, "workspace-namespace", "",
		"The one namespace every Pod workspace lives in, never a watched one. Empty, interface 7 is off.")
	fs.StringVar(&o.provider, "workspace-provider", "",
		"The provider new workspaces are made at, "+podPlaceName+" or "+sandboxworkspace.Name+". One that exists "+
			"stays at the provider it is at. Empty, it is "+podPlaceName+", and it is required where "+
			"--agent-sandbox-namespace is set.")
	fs.StringVar(&o.defaultCPU, "workspace-default-cpu", "1",
		"The CPUs of a workspace whose Bot asks none, rounded up to whole ones.")
	fs.StringVar(&o.defaultMemory, "workspace-default-memory", "2Gi", "The memory of a workspace whose Bot asks none.")
	fs.StringVar(&o.defaultDisk, "workspace-default-disk", "2Gi",
		"The disk of a new workspace whose Bot asks none. One that exists keeps the disk it has.")
	fs.StringVar(&o.audience, "workspace-audience", workspaceaccess.DefaultAudience,
		"The audience a Bot's projected ServiceAccount token names for interface 7.")
	fs.Var(&o.agentImages, "agent-image",
		"A harness's workspace image, <harness>=<repository>@sha256:<digest>, once per harness.")
	fs.StringVar(&o.helperImage, "workspace-helper-image", "",
		"The Pod provider's file helper image, <repository>@sha256:<digest>.")
	fs.BoolVar(&o.podEnforcesEgress, "pod-workspace-enforces-egress", true,
		"Whether the cluster's network plugin enforces NetworkPolicy egress. "+
			"False, a Pod workspace with egress rules is refused.")
	fs.BoolVar(&o.podGrowDisk, "pod-workspace-grow-disk", false,
		"Whether a Pod workspace's claim grows in place where its storage class allows it, which the connector "+
			"needs get and list on StorageClasses for. False, it reads none and a larger disk is refused.")
	fs.StringVar(&o.podEgressLLMURL, "pod-egress-llm-url", "",
		"The LLM listener of the egress gateway a Pod workspace reaches its model at (bot ADR 0096).")
	fs.StringVar(&o.podToolProxyURL, "pod-tool-proxy-url", "", "The tool proxy a Pod workspace reaches.")
	fs.StringVar(&o.podEgress, "pod-workspace-egress", "",
		"Comma-separated egress rules of every Pod workspace, each <cidr>/<protocol>/<port>[-<port>].")
	fs.StringVar(&o.sandboxNamespace, "agent-sandbox-namespace", "",
		"The one namespace every workspace of the agent-sandbox place lives in, as a Sandbox on "+
			"--agent-sandbox-runtime-class, apart from --workspace-namespace and never a watched one. Empty, the place is off.")
	fs.StringVar(&o.sandboxRuntimeClass, "agent-sandbox-runtime-class", "",
		"The RuntimeClass every Sandbox's Pod names. Required where --agent-sandbox-namespace is set: "+
			"garam names none.")
	fs.DurationVar(&o.sandboxStopGrace, "agent-sandbox-stop-grace", 30*time.Second,
		"The termination grace of a Sandbox's Pod, which a stop ends it with.")
	fs.StringVar(&o.sandboxDataVolume, "agent-sandbox-data-volume", string(sandboxworkspace.DataVolumeClaim),
		"Whether a Sandbox's /workspace is a PersistentVolumeClaim of its own, claim, or the root disk its "+
			"executor gives it, none (bot ADR 0103).")
	fs.StringVar(&o.sandboxStorageClass, "agent-sandbox-storage-class", "",
		"The StorageClass of the claim under a Sandbox's /workspace. Empty, the cluster's default. Refused with "+
			"--agent-sandbox-data-volume=none. A Sandbox keeps the class it was made with.")
	fs.StringVar(&o.sandboxEgressLLMURL, "agent-sandbox-egress-llm-url", "",
		"The LLM listener of the egress gateway an agent-sandbox workspace reaches its model at (bot ADR 0096).")
	fs.StringVar(&o.sandboxToolProxyURL, "agent-sandbox-tool-proxy-url", "",
		"The tool proxy an agent-sandbox workspace reaches.")
	fs.StringVar(&o.sandboxEgressProxyURL, "agent-sandbox-egress-proxy-url", "",
		"The egress gateway's forward proxy an agent-sandbox workspace reaches its tool proxy through, as its "+
			"HTTPS_PROXY, with the tool proxy's host:port in its Sandbox's EgressPolicy. Empty, it is given neither.")
	fs.StringVar(&o.sandboxNodeCredentialFile, "agent-sandbox-node-api-credential-file", "",
		"File of the connector's projected ServiceAccount token of the audience mvmd's node API accepts, which the "+
			"live channel calls each workspace's node API with. Set with --agent-sandbox-node-api-ca-file and garam on; "+
			"empty, the live channel is off.")
	fs.StringVar(&o.sandboxNodeAudience, "agent-sandbox-node-api-audience", "",
		"The audience of that token, which no service a Bot declares may name. Set with "+
			"--agent-sandbox-node-api-credential-file.")
	fs.StringVar(&o.sandboxNodeCAFile, "agent-sandbox-node-api-ca-file", "",
		"PEM file of the roots the node agents' serving certificates chain to. Set with "+
			"--agent-sandbox-node-api-credential-file.")
	fs.IntVar(&o.maxDials, "max-dials", workspaceaccess.DefaultMaxDials, "The most dials open in all (DIAL-3).")
	fs.StringVar(&o.harnessContext, "bot-harness-context", harnesscontext.Search,
		"How much a Claude Code Bot's workspace has its harness send its model (bot ADR 0111): search, its short "+
			"prompt with tool search; upfront, its short prompt with every tool in every request, for a model route "+
			"that refuses tool search; full, the harness as it is by itself.")
	fs.StringVar(&o.toolCredentialFile, "tool-proxy-credential-file", "",
		"File of the connector's projected ServiceAccount token of the audience "+interface8.Audience+", with which "+
			"the Pod place's tool issuer obtains its Bots' tool tokens from the chart's tool proxy. Set with "+
			"--pod-tool-proxy-issue-url, --pod-tool-proxy-trust-configmap and --pod-tool-catalog-namespace. Empty, "+
			"no place has a tool issuer, and a Bot that declares a tool is answered waiting_for_gateway.")
	fs.StringVar(&o.podToolIssueURL, "pod-tool-proxy-issue-url", "",
		"The base URL of the Pod workspaces' tool proxy's issue surface, apart from --pod-tool-proxy-url so the "+
			"workspaces cannot reach it. Set with --tool-proxy-credential-file.")
	fs.StringVar(&o.podToolTrust, "pod-tool-proxy-trust-configmap", "",
		"The ConfigMap, as <namespace>/<name>, the Pod workspaces' tool proxy publishes its roots to, under "+
			servingkube.TrustKey+": the proxy is verified against them alone, and they are answered as each tool's "+
			"trust. Set with --tool-proxy-credential-file.")
	fs.StringVar(&o.podToolCatalogs, "pod-tool-catalog-namespace", "",
		"The namespace of the Bots' tool catalogs, which name the tools the place holds available for each. Set "+
			"with --tool-proxy-credential-file.")
	fs.Var(&o.apiAudiences, "api-audience",
		"An audience the API server's tokens are accepted for beside the service account issuer its discovery "+
			"answers, once per audience: each other --api-audiences, and each extra --service-account-issuer. A "+
			"federated tool of one is held unavailable (TOK-1).")
}

// visit records the workspace flags fs's command line set, after fs is parsed, so a flag given its
// default value is seen as given too.
func (o *workspaceOptions) visit(fs *flag.FlagSet) {
	workspaceFlags := flag.NewFlagSet("workspaces", flag.ContinueOnError)
	(&workspaceOptions{}).register(workspaceFlags)
	fs.Visit(func(f *flag.Flag) {
		if f.Name != "workspace-namespace" && workspaceFlags.Lookup(f.Name) != nil {
			o.given = append(o.given, "--"+f.Name)
		}
	})
}

// workspaceEnv is what interface 7 is built from beside its options.
type workspaceEnv struct {
	rest       *rest.Config
	kube       kubernetes.Interface
	release    workspaceaccess.Release
	namespaces []string
	keys       workspaceaccess.Keys
	bots       workspaceaccess.Bots
	liveBots   workspaceaccess.LiveBots
	pods       workspaceaccess.Pods
	pins       keypins.Stores
	// hosts reads and writes the Bots' availability, and hostingPins keeps interface 9's key pins (bot ADR
	// 0143).
	hosts       workspaceaccess.Hosts
	hostingPins keypins.Stores
	// pluginStatus writes the Bots' plugin states (bot ADR 0098).
	pluginStatus workspaceaccess.PluginStatusWriter
	// providers reads the cluster's model providers, which the agent-sandbox place binds (operator ADR 0120).
	providers modelprovider.Lister
	// service and address are the bot token server's Service and listen address, whose names and port
	// are the origins a proof names.
	service string
	address string
	// botTokenAudience is the audience the bot token server takes, one of the place's own.
	botTokenAudience string
	// serviceAudiences are the audiences no service a Bot declares may name (serviceAudiences).
	serviceAudiences []string
	// principal answers whom a Bot's workspaces act for (garam root ADR-0344).
	principal func(workspaceaccess.Bot) string
	// identity answers what garam calls a Bot and its owner.
	identity func(workspaceaccess.Bot) *access.Identity
	// announced answers whether the cluster announces a capability, which the agent-sandbox place's plugins
	// and model routes need (ADR 0356).
	announced func(capability string) bool
	// announcedInternet answers whether the cluster announces internet-egress, and whether that was read.
	announcedInternet func() (announced, read bool)
	log               *slog.Logger
	// controllers serves the tools the places' tool proxy relays to the connector, nil where it serves none.
	controllers workspaceaccess.ControllerIssuer
	// reads is rest with a timeout, and tasks the task tools, which the bodies' tokens are of.
	reads *rest.Config
	tasks *taskTools
	// bodyStatus writes the Bots' body conditions.
	bodyStatus workspaceaccess.BodyStatusWriter
	// bodies takes the bodies' place once it is built.
	bodies **bodies
}

// workspaceAccess builds interface 7 from o, or answers nil where it is off. A partial configuration
// is refused, so the connector does not start on one.
func workspaceAccess(ctx context.Context, o workspaceOptions, env workspaceEnv) (workspaceaccess.Service, error) {
	if o.namespace == "" {
		if len(o.given) > 0 {
			return nil, fmt.Errorf("%s is set without --workspace-namespace", strings.Join(o.given, ", "))
		}
		return nil, nil
	}
	if slices.Contains(append([]string{env.release.Namespace}, env.namespaces...), o.namespace) {
		return nil, fmt.Errorf("--workspace-namespace %s is the release namespace or a watched one", o.namespace)
	}
	if o.helperImage == "" || o.podEgressLLMURL == "" || o.podToolProxyURL == "" {
		return nil, errors.New("with --workspace-namespace, --workspace-helper-image, --pod-egress-llm-url and " +
			"--pod-tool-proxy-url are all required")
	}
	switch o.harnessContext {
	case "", harnesscontext.Search, harnesscontext.Upfront, harnesscontext.Full:
	default:
		return nil, fmt.Errorf("--bot-harness-context %q is none of search, upfront and full", o.harnessContext)
	}
	images, err := agentImages(o.agentImages)
	if err != nil {
		return nil, err
	}
	provider, err := o.madeAt()
	if err != nil {
		return nil, err
	}
	defaults, err := o.defaultResources()
	if err != nil {
		return nil, err
	}
	podEgress, err := egressRules(o.podEgress)
	if err != nil {
		return nil, fmt.Errorf("--pod-workspace-egress: %w", err)
	}
	pod, err := podworkspace.New(podworkspace.Config{
		Rest: env.rest, Namespace: o.namespace, HelperImage: o.helperImage, Egress: o.podEnforcesEgress,
		KeepDisks: !o.podGrowDisk,
	})
	if err != nil {
		return nil, fmt.Errorf("build the Pod provider: %w", err)
	}
	sandboxes, err := sandboxProvider(o, env)
	if err != nil {
		return nil, err
	}
	places, err := placesOf(o, env, pod, podEgress, sandboxes)
	if err != nil {
		return nil, err
	}
	on, err := bodiesOf(o, env, places[sandboxworkspace.Name], sandboxes)
	if err != nil {
		return nil, err
	}
	origins, err := originsOf(env.service, env.release.Namespace, env.address)
	if err != nil {
		return nil, err
	}
	if err := unmountDefaultToken(ctx, env.kube, o.namespace); err != nil {
		return nil, err
	}
	config := accessConfig(o, env)
	config.Origins, config.Images = origins, images
	config.Places, config.Provider, config.DefaultResources = places, provider, defaults
	if on != nil {
		places[bodiesPlaceName] = on.place
		config.Engines = &workspaceaccess.Engines{
			Change: on.change, Bodies: bodiesPlaceName, Computers: sandboxworkspace.Name, Status: env.bodyStatus,
		}
	}
	service, err := workspaceaccess.NewService(config)
	if err == nil && on != nil {
		on.service = service
		if env.bodies != nil {
			*env.bodies = on
		}
	}
	return service, err
}

// accessConfig is interface 7's configuration as far as o and env name it.
func accessConfig(o workspaceOptions, env workspaceEnv) workspaceaccess.Config {
	return workspaceaccess.Config{
		Release: env.release, Namespaces: env.namespaces, Audience: o.audience,
		PlaceAudiences: placeAudiences(o, env), ServiceAudiences: env.serviceAudiences,
		Keys: env.keys, Pods: env.pods, Bots: env.bots, LiveBots: env.liveBots, Pins: env.pins,
		Hosts: env.hosts, HostingPins: env.hostingPins,
		MaxDials: o.maxDials, Log: env.log, PluginStatus: env.pluginStatus, Principal: env.principal,
		Identity: env.identity,
	}
}

// podPlaceName is the name of the Pod provider's place.
const podPlaceName = "pod"

// madeAt is the provider new workspaces are made at: the Pod provider where it is the only one, and the
// one named where the agent-sandbox place is on too.
func (o workspaceOptions) madeAt() (string, error) {
	switch {
	case o.provider == "" && o.sandboxNamespace == "", o.provider == podPlaceName:
		return podPlaceName, nil
	case o.provider == "":
		return "", errors.New("--workspace-provider is required where --agent-sandbox-namespace is set")
	case o.provider != sandboxworkspace.Name:
		return "", fmt.Errorf("--workspace-provider %q is neither %s nor %s", o.provider, podPlaceName, sandboxworkspace.Name)
	case o.sandboxNamespace == "":
		return "", fmt.Errorf("--workspace-provider is %s without --agent-sandbox-namespace", sandboxworkspace.Name)
	}
	return o.provider, nil
}

// defaultResources reads what a workspace is given of each resource its Bot asks none of.
func (o workspaceOptions) defaultResources() (workspace.Resources, error) {
	read := func(name, value string) (resource.Quantity, error) {
		quantity, err := resource.ParseQuantity(value)
		if err != nil || quantity.Sign() <= 0 {
			return resource.Quantity{}, fmt.Errorf("--workspace-default-%s %q is not a quantity more than zero", name, value)
		}
		return quantity, nil
	}
	cpu, errCPU := read("cpu", o.defaultCPU)
	memory, errMemory := read("memory", o.defaultMemory)
	disk, errDisk := read("disk", o.defaultDisk)
	if err := errors.Join(errCPU, errMemory, errDisk); err != nil {
		return workspace.Resources{}, err
	}
	return workspace.Resources{
		CPU:         uint32(workspacekube.WholeCPUs(cpu)),
		MemoryBytes: workspacekube.Bytes(memory),
		DiskBytes:   workspacekube.Bytes(disk),
	}, nil
}

// announcedRuntimeClass is the RuntimeClass whose capabilities the connector reports (REP-16): the one
// the agent-sandbox place runs on, and none where the place is off.
func (o workspaceOptions) announcedRuntimeClass() string {
	if o.sandboxNamespace == "" {
		return ""
	}
	return o.sandboxRuntimeClass
}

// sandboxProvider builds the agent-sandbox place's provider from o, or answers nil where the place is
// off. Its namespace is its own, so a Sandbox's Pod never meets a Pod workspace of the same name.
func sandboxProvider(o workspaceOptions, env workspaceEnv) (workspace.Provider, error) {
	if o.sandboxNamespace == "" {
		for _, given := range o.given {
			if strings.HasPrefix(given, "--agent-sandbox-") {
				return nil, fmt.Errorf("%s is set without --agent-sandbox-namespace", given)
			}
		}
		return nil, nil
	}
	if slices.Contains(append([]string{env.release.Namespace, o.namespace}, env.namespaces...), o.sandboxNamespace) {
		return nil, fmt.Errorf("--agent-sandbox-namespace %s is the release namespace, a watched one or "+
			"--workspace-namespace", o.sandboxNamespace)
	}
	provider, err := sandboxworkspace.New(sandboxworkspace.Config{
		Rest: env.rest, Namespace: o.sandboxNamespace, HelperImage: o.helperImage,
		RuntimeClass: o.sandboxRuntimeClass, StopGrace: o.sandboxStopGrace,
		DataVolume: sandboxworkspace.DataVolume(o.sandboxDataVolume), StorageClass: o.sandboxStorageClass,
		Log: env.log,
	})
	if err != nil {
		return nil, fmt.Errorf("build the agent-sandbox provider: %w", err)
	}
	return provider, nil
}

// placesOf are the places the connector serves workspaces at: the Pod place, and the agent-sandbox
// place where its provider runs (bot ADR 0095). garam runs no model gateway, and a workspace reaches its
// model at the egress gateway's LLM listener with the placeholder of the model route its place binds by
// name (bot ADR 0096): the agent-sandbox place binds the cluster's ModelProviders its Bots name (operator
// ADR 0120), and the Pod place, whose workspaces leave by no egress gateway, binds none, so a Bot there
// that reaches its model with an API key waits for one. The Pod place's tool issuer is
// the chart's tool proxy's, verified against the roots it publishes (ADR 0103); the agent-sandbox place
// has none in v1, since a credential of the chart's services' audiences is not sent to a service the
// chart does not run for it (ADR 0100 decision 7). The agent-sandbox place is given no egress rule,
// which its provider refuses: its workspaces leave by their EgressPolicy alone.
func placesOf(
	o workspaceOptions, env workspaceEnv, pod workspace.Provider, podEgress []workspace.EgressRule,
	sandboxes workspace.Provider,
) (map[string]workspaceaccess.Place, error) {
	podPlace := workspaceaccess.Place{
		Provider: pod, ModelURL: o.podEgressLLMURL, ToolProxyURL: o.podToolProxyURL, Egress: podEgress,
	}
	if stubModelIssuer != nil {
		podPlace.Model = stubModelIssuer()
	}
	tools, err := toolIssuerOf(o, env)
	if err != nil {
		return nil, err
	}
	if tools != nil {
		podPlace.Tools, podPlace.Controllers = tools, env.controllers
	}
	harnessContext := o.harnessContext
	if harnessContext == harnesscontext.Full {
		harnessContext = ""
	}
	podPlace.HarnessContext = harnessContext
	places := map[string]workspaceaccess.Place{podPlaceName: podPlace}
	if sandboxes == nil {
		if o.sandboxEgressLLMURL != "" || o.sandboxToolProxyURL != "" {
			return nil, errors.New("an --agent-sandbox-*-url option is set without --agent-sandbox-namespace")
		}
		return places, nil
	}
	if o.sandboxEgressLLMURL == "" || o.sandboxToolProxyURL == "" {
		return nil, errors.New("with --agent-sandbox-namespace, --agent-sandbox-egress-llm-url and " +
			"--agent-sandbox-tool-proxy-url are required")
	}
	issuer := modelprovider.Issuer{Providers: env.providers}
	sandboxPlace := workspaceaccess.Place{
		Provider: sandboxes, ModelURL: o.sandboxEgressLLMURL, ToolProxyURL: o.sandboxToolProxyURL,
		Model: issuer, Providers: issuer, Announced: env.announced, AnnouncedInternet: env.announcedInternet,
		HarnessContext: harnessContext,
	}
	// The chart's tool proxy issues for the place only where it is the place's own tool proxy: a credential
	// of its audience is not sent to a proxy the chart does not run (ADR 0125).
	if tools != nil && o.sandboxToolProxyURL == o.podToolProxyURL {
		sandboxPlace.Tools, sandboxPlace.Controllers = tools, env.controllers
	} else if tools != nil && env.log != nil {
		env.log.Warn("the agent-sandbox place's tool proxy is not the chart's, so its Bots are given neither " +
			"the tools they declare nor garam's")
	}
	if o.sandboxEgressProxyURL != "" {
		host, err := gatewayHostOf(o.sandboxToolProxyURL)
		if err != nil {
			return nil, err
		}
		if err := checkProxyURL(o.sandboxEgressProxyURL); err != nil {
			return nil, err
		}
		sandboxPlace.GatewayProxyURL, sandboxPlace.GatewayHosts = o.sandboxEgressProxyURL, []string{host}
	}
	// The place's egress gateway reads what each workspace may reach from its EgressPolicy.
	if host, ok := sandboxes.(workspaceaccess.EgressHost); ok {
		sandboxPlace.EgressHost = host
	}
	// mvmd carries a Bot's plugins on its Sandboxes (bot ADR 0098).
	if host, ok := sandboxes.(workspaceaccess.PluginHost); ok {
		sandboxPlace.Plugins = host
	}
	// mvmd's egress gateway asks garam's token broker for a Sandbox that names whom it acts for (garam
	// root ADR-0344).
	if host, ok := sandboxes.(workspaceaccess.PrincipalHost); ok {
		sandboxPlace.Principals = host
	}
	places[sandboxworkspace.Name] = sandboxPlace
	return places, nil
}

// placeAudiences are the audiences the place's own services accept, as the manager reads them too:
// interface 7's, the bot token server's, the model gateway's, the tool proxy's, and the API server's
// --api-audiences. A federated tool of one is held unavailable (TOK-1).
func placeAudiences(o workspaceOptions, env workspaceEnv) []string {
	return ownaudience.Of(o.audience, env.botTokenAudience, o.apiAudiences)
}

// toolIssuerOf is the Pod place's tool issuer, over the chart's tool proxy, or nil where it has none.
func toolIssuerOf(o workspaceOptions, env workspaceEnv) (*proxyissuer.Issuer, error) {
	set := []bool{o.toolCredentialFile != "", o.podToolIssueURL != "", o.podToolTrust != "", o.podToolCatalogs != ""}
	if !slices.Contains(set, true) {
		return nil, nil
	}
	if slices.Contains(set, false) {
		return nil, errors.New("--tool-proxy-credential-file, --pod-tool-proxy-issue-url, " +
			"--pod-tool-proxy-trust-configmap and --pod-tool-catalog-namespace are set together")
	}
	namespace, name, ok := strings.Cut(o.podToolTrust, "/")
	if !ok || namespace == "" || name == "" || strings.Contains(name, "/") {
		return nil, errors.New("--pod-tool-proxy-trust-configmap is <namespace>/<name>")
	}
	issuer, err := proxyissuer.New(proxyissuer.Config{
		BaseURL: o.podToolIssueURL, CredentialFile: o.toolCredentialFile, Log: env.log,
		Roots:    workspacekube.PublishedRoots{Kube: env.kube, Namespace: namespace, Name: name, Key: servingkube.TrustKey},
		Catalogs: workspacekube.ToolCatalogs{Kube: env.kube, Namespace: o.podToolCatalogs, Log: env.log},
	})
	if err != nil {
		return nil, fmt.Errorf("the Pod place's tool issuer: %w", err)
	}
	return issuer, nil
}

// The API server budget of interface 7's clients. Its rechecks read every open dial's Pod and
// workspace every 2 seconds, which client-go's default of 5 a second would queue behind; and a read
// stuck on a half-open connection ends at readTimeout rather than holding its caller.
const (
	workspaceQPS   = 50
	workspaceBurst = 100
	readTimeout    = 10 * time.Second
)

// workspaceClients are interface 7's rest config for the providers, whose dials stream and so take no
// request timeout; one whose every request ends at readTimeout, for the sweep's live Bots; and a
// clientset of that one, for the Pods and the workspace namespace's ServiceAccount.
func workspaceClients(base *rest.Config) (*rest.Config, *rest.Config, kubernetes.Interface, error) {
	streaming := rest.CopyConfig(base)
	streaming.QPS, streaming.Burst = workspaceQPS, workspaceBurst
	reads := rest.CopyConfig(streaming)
	reads.Timeout = readTimeout
	kube, err := kubernetes.NewForConfig(reads)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("build interface 7's Kubernetes client: %w", err)
	}
	return streaming, reads, kube, nil
}

// unmountBackoff is how unmountDefaultToken waits for the default ServiceAccount, which the
// ServiceAccount controller creates after the Namespace, and through a conflicting update.
var unmountBackoff = wait.Backoff{
	Duration: 100 * time.Millisecond, Factor: 2, Cap: 5 * time.Second, Steps: math.MaxInt32,
}

// unmountDefaultToken sets automountServiceAccountToken false on the workspace namespace's default
// ServiceAccount, before any workspace is served (ADR 0099 decision 4). It waits, until ctx ends,
// while that ServiceAccount is not made yet or another update conflicts with its own.
func unmountDefaultToken(ctx context.Context, kube kubernetes.Interface, namespace string) error {
	accounts := kube.CoreV1().ServiceAccounts(namespace)
	var last error
	err := wait.ExponentialBackoffWithContext(ctx, unmountBackoff, func(ctx context.Context) (bool, error) {
		account, err := accounts.Get(ctx, "default", metav1.GetOptions{})
		if err == nil {
			if account.AutomountServiceAccountToken != nil && !*account.AutomountServiceAccountToken {
				return true, nil
			}
			off := false
			account.AutomountServiceAccountToken = &off
			_, err = accounts.Update(ctx, account, metav1.UpdateOptions{})
		}
		switch {
		case err == nil:
			return true, nil
		case apierrors.IsNotFound(err), apierrors.IsConflict(err):
			last = err
			return false, nil
		}
		return false, err
	})
	if err != nil {
		if last != nil && ctx.Err() != nil {
			err = last
		}
		return fmt.Errorf("stop the default ServiceAccount of %s mounting its token: %w", namespace, err)
	}
	return nil
}

// agentImages reads --agent-image: each harness once, each image by digest.
func agentImages(values []string) (map[string]string, error) {
	images := make(map[string]string, len(values))
	for _, value := range values {
		harness, image, ok := strings.Cut(value, "=")
		_, digest, byDigest := strings.Cut(image, "@sha256:")
		if !ok || harness == "" || !byDigest || len(digest) != 64 {
			return nil, fmt.Errorf("--agent-image %q is not <harness>=<repository>@sha256:<digest>", value)
		}
		if _, held := images[harness]; held {
			return nil, fmt.Errorf("--agent-image names the harness %q twice", harness)
		}
		images[harness] = image
	}
	return images, nil
}

// egressRules reads a comma-separated list of <cidr>/<protocol>/<port>[-<port>].
func egressRules(value string) ([]workspace.EgressRule, error) {
	var rules []workspace.EgressRule
	for item := range strings.SplitSeq(value, ",") {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		parts := strings.Split(item, "/")
		if len(parts) != 4 {
			return nil, fmt.Errorf("the rule %q is not <cidr>/<protocol>/<port>", item)
		}
		prefix, err := netip.ParsePrefix(parts[0] + "/" + parts[1])
		if err != nil || prefix != prefix.Masked() {
			return nil, fmt.Errorf("the rule %q names no canonical prefix", item)
		}
		protocol := workspace.Protocol(parts[2])
		if protocol != workspace.ProtocolTCP && protocol != workspace.ProtocolUDP {
			return nil, fmt.Errorf("the rule %q names no protocol of tcp or udp", item)
		}
		first, last, ranged := strings.Cut(parts[3], "-")
		if !ranged {
			last = first
		}
		from, errFirst := strconv.ParseUint(first, 10, 16)
		to, errLast := strconv.ParseUint(last, 10, 16)
		if errFirst != nil || errLast != nil || from == 0 || to < from {
			return nil, fmt.Errorf("the rule %q names no port or port range", item)
		}
		rules = append(rules, workspace.EgressRule{
			Prefix: prefix, Protocol: protocol, Ports: []workspace.PortRange{{First: uint16(from), Last: uint16(to)}},
		})
	}
	return rules, nil
}

// originsOf are the https origins a process reaches the server at: the Service's names, at the port
// the server listens on.
func originsOf(service, namespace, address string) ([]string, error) {
	_, port, err := net.SplitHostPort(address)
	if err != nil || port == "" {
		return nil, fmt.Errorf("--bot-token-address %q names no port", address)
	}
	var origins []string
	for _, name := range serviceNames(service, namespace) {
		origins = append(origins, "https://"+net.JoinHostPort(name, port))
		if port == "443" {
			origins = append(origins, "https://"+name)
		}
	}
	return origins, nil
}

// gatewayHostOf is the host:port the egress gateway lets a Sandbox CONNECT to for the tool proxy at
// toolURL: its lower-case DNS name and its port, 443 where the URL names none. A tool proxy a workspace
// reaches through the gateway is an https URL, which the gateway tunnels.
func gatewayHostOf(toolURL string) (string, error) {
	u, err := url.Parse(toolURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return "", fmt.Errorf("--agent-sandbox-tool-proxy-url is an https URL where --agent-sandbox-egress-proxy-url is set")
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	name := u.Hostname()
	if name != strings.ToLower(name) || net.ParseIP(name) != nil || !strings.Contains(name, ".") {
		return "", errors.New("--agent-sandbox-tool-proxy-url names a lower-case DNS name, as the egress gateway lets " +
			"a workspace reach one, where --agent-sandbox-egress-proxy-url is set")
	}

	return net.JoinHostPort(name, port), nil
}

// checkProxyURL refuses a forward proxy that is not an http URL of a host and port, which holds no
// credential, since every workspace's environment would carry it.
func checkProxyURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Hostname() == "" || u.Port() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" {
		return errors.New("--agent-sandbox-egress-proxy-url is http://<host>:<port>, with no credential, path or query")
	}

	return nil
}
