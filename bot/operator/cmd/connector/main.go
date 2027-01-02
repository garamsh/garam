// Command connector connects a user's cluster to garam: it registers the cluster once with a registration
// token, keeps the key it generated in one Secret, and rotates that key itself (ADR 0088, ADR 0090). It
// applies garam's declarations to the namespaces it watches, one owner per object, and reports what they
// hold (ADR 0089). It gives each garam-owned Bot's process the bot's garam token, bound to the key the
// process holds (ADR 0097). Where the workspaces are on, it serves interface 7 over its places' workspace
// providers: Pods, and Sandboxes of agent-sandbox on a RuntimeClass the place names (ADR 0099, bot ADR 0095).
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/tracing"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"golang.org/x/sync/errgroup"

	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/garamsh/garam/bot/operator/internal/bottasks"
	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	botkube "github.com/garamsh/garam/bot/operator/internal/bottoken/kube"
	"github.com/garamsh/garam/bot/operator/internal/capgate"
	"github.com/garamsh/garam/bot/operator/internal/clusteridentity"
	"github.com/garamsh/garam/bot/operator/internal/clusteridentity/secret"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	kubeobjects "github.com/garamsh/garam/bot/operator/internal/declaration/kube"
	credentialkube "github.com/garamsh/garam/bot/operator/internal/issuercredential/kube"
	pinskube "github.com/garamsh/garam/bot/operator/internal/keypins/kube"
	"github.com/garamsh/garam/bot/operator/internal/livechannel"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/operator/internal/runstate"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
	"github.com/garamsh/garam/bot/operator/internal/usage"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	workspacekube "github.com/garamsh/garam/bot/operator/internal/workspaceaccess/kube"
)

// version is the connector's version, sent at registration; a release build sets it with -ldflags -X.
var version = "dev"

// requestTimeout bounds each request to garam: the client's Timeout each exchange, and clusteridentity's
// RequestTimeout each registration and rotation, the exchange it carries included.
const requestTimeout = 30 * time.Second

// flushTimeout bounds sending the spans held at exit.
const flushTimeout = 5 * time.Second

type options struct {
	garamURL         string
	rootFile         string
	tokenFile        string
	releaseNamespace string
	releaseName      string
	identitySecret   string
	watchNamespaces  string
	reportOnly       bool
	trustPolicy      string
	rotationPeriod   time.Duration
	botTokenAddress  string
	botTokenService  string
	botTokenAudience string
	// garamAudience is garam's issuer identifier, the audience of the token a bot's process presents to
	// garam's own routes (bot ADR 0108).
	garamAudience     string
	trustConfigMap    string
	certificateSecret string
	// keyPinsSecrets are the Secrets the key pins are kept in, separated by commas.
	keyPinsSecrets string
	// toolRelayAddress is where the task tools are served to the tool proxy, empty where they are not.
	toolRelayAddress string
	usageSenders     string
	usageAudience    string
	// tokenBrokerSenders and tokenBrokerAudience admit the egress gateways to the token broker (garam
	// root ADR-0344).
	tokenBrokerSenders  string
	tokenBrokerAudience string
	// tokenBrokerCANamespaces and tokenBrokerCAConfigMap name the trust bundle's copies in the gateways'
	// namespaces (garam#3131).
	tokenBrokerCANamespaces string
	tokenBrokerCAConfigMap  string
	// workloadProof and workloadProofFile are how the connector proves its workload to garam at the
	// delegation exchange (bot ADR 0107).
	workloadProof     string
	workloadProofFile string
	// workloadJWKSFile holds a spiffe trust domain's JWK Set, which cluster-connection WID-1 asks of the
	// registration; a kubernetes identity reads the API server's keys itself.
	workloadJWKSFile string
	workspaces       workspaceOptions
}

// registerDelegation registers the flags of garam's delegation exchange on fs.
func (o *options) registerDelegation(fs *flag.FlagSet) {
	fs.StringVar(&o.workloadProof, "workload-proof", workloadProofKubernetes,
		"How the connector proves its workload to garam at the delegation exchange: "+workloadProofKubernetes+
			" (a projected ServiceAccount token) or "+workloadProofSPIFFE+" (a JWT-SVID).")
	fs.StringVar(&o.workloadJWKSFile, "workload-jwks-file", "",
		"The JWK Set of the SPIFFE trust domain's public keys, which the connector registers as its workload's "+
			"keys. Required with --workload-proof "+workloadProofSPIFFE+"; a "+workloadProofKubernetes+
			" proof's keys are the API server's.")
	fs.StringVar(&o.workloadProofFile, "workload-proof-file", defaultWorkloadProofFile,
		"The file holding the workload proof the cluster keeps fresh: the projected ServiceAccount token volume "+
			"with the garam token URL as its audience, or the JWT-SVID a SPIFFE helper writes.")
}

// tokenPinsKey, workspacePinsKey and hostingPinsKey are the keys of the key pins' Secrets that interface
// 6's, interface 7's and interface 9's are kept under.
const (
	tokenPinsKey     = "bot-token"
	workspacePinsKey = "workspace-access"
	hostingPinsKey   = "hosting"
)

// trustKey is the key of the trust ConfigMap the serving certificates are published under.
const trustKey = "ca.crt"

func main() {
	var o options
	flag.StringVar(&o.garamURL, "garam-url", "",
		"The cluster-connection base URL garam serves, without /cluster-connection/v1alpha1. Unset with "+
			"--garam-root-file and --registration-token-file, garam is off: nothing is registered, declared or "+
			"reported, and interface 6 answers every call 403 unknown_bot.")
	flag.StringVar(&o.rootFile, "garam-root-file", "",
		"PEM file holding the root garam's certificate chains to. Nothing an answer carries is trusted (T-2).")
	flag.StringVar(&o.tokenFile, "registration-token-file", "",
		"File holding the registration token, read only while the cluster is not registered. It is never logged.")
	flag.StringVar(&o.releaseNamespace, "release-namespace", "", "The namespace this release is installed in.")
	flag.StringVar(&o.releaseName, "release-name", "",
		"This release's name. A watched namespace is acted in only while its claim names <release-namespace>/<release-name>.")
	flag.StringVar(&o.watchNamespaces, "watch-namespaces", "",
		"Comma-separated namespaces the connector watches, applies declarations to, and caches. Nothing else is read.")
	flag.BoolVar(&o.reportOnly, "report-only", false, "Apply and delete nothing, and still report (DECL-15).")
	flag.StringVar(&o.trustPolicy, "trust-policy-access", connection.TrustPolicyAccessNone,
		"The right the chart gave the connector on the cluster's TrustPolicy: none, read or write. It is reported "+
			"to garam, and only write lets the connector write the organization's trusted signers (REP-13, DECL-17).")
	flag.DurationVar(&o.rotationPeriod, "rotation-period", 30*24*time.Hour,
		"How long the cluster's key signs before the connector rotates it, more than 0 (ADR 0094).")
	flag.StringVar(&o.identitySecret, "identity-secret", "garam-connector-identity",
		"The Secret in the release namespace that holds the cluster's key and record. The chart creates it empty.")
	flag.StringVar(&o.botTokenAddress, "bot-token-address", ":8443",
		"The address the bot token server listens on, for the bots' processes of the watched namespaces (interface 6).")
	flag.StringVar(&o.botTokenService, "bot-token-service", "garam-connector",
		"The Service in the release namespace the bots' processes reach the bot token server by. "+
			"The serving certificate names it.")
	flag.StringVar(&o.garamAudience, "garam-audience", "",
		"Garam's issuer identifier (GARAM_IDENTITY_ISSUER), the audience of the token a bot's process presents to "+
			"garam. Required where garam is on.")
	flag.StringVar(&o.botTokenAudience, "bot-token-audience", bottoken.DefaultAudience,
		"The audience a Bot's projected ServiceAccount token names for the bot token server.")
	flag.StringVar(&o.toolRelayAddress, "tool-relay-address", "",
		"The address the declared bots' task tools are served on to the tool proxy, which relays them (interface 8's "+
			"CTRL-4), under the serving certificate of --bot-token-address. Empty, or with garam off, they are not served.")
	flag.StringVar(&o.keyPinsSecrets, "key-pins-secrets", "",
		"Comma-separated Secrets in the release namespace the keys that credentials and workload instances are "+
			"pinned to are kept in, divided by Bot, so a restart takes the credentials issued before it. Each must "+
			"exist, and the connector never creates one. Required.")
	flag.StringVar(&o.certificateSecret, "bot-token-certificate-secret", "",
		"The Secret in the release namespace the serving certificate and its key are kept in, so a restart serves "+
			"the certificate it had (ADR 0124). Empty, a restart makes a new certificate.")
	flag.StringVar(&o.trustConfigMap, "trust-configmap", "garam-connector-trust",
		"The ConfigMap in the release namespace the serving certificates are published to, under "+trustKey+
			". The chart creates it empty.")
	flag.StringVar(&o.usageSenders, "usage-senders", "",
		"Comma-separated <namespace>/<name> ServiceAccounts of the egress gateways whose LLM usage and limit "+
			"events the connector takes and reports (operator ADR 0119). Empty, it takes none.")
	flag.StringVar(&o.usageAudience, "usage-audience", usage.DefaultAudience,
		"The audience a usage sender's projected ServiceAccount token names.")
	flag.StringVar(&o.tokenBrokerSenders, "token-broker-senders", "",
		"Comma-separated <namespace>/<name> ServiceAccounts of the egress gateways the app connection token "+
			"broker admits, by a TokenReview (garam root ADR-0344). Empty, it serves no one.")
	flag.StringVar(&o.tokenBrokerAudience, "token-broker-audience", tokenbroker.DefaultAudience,
		"The audience a token broker sender's projected ServiceAccount token names.")
	flag.StringVar(&o.tokenBrokerCANamespaces, "token-broker-ca-namespaces", "",
		"Comma-separated namespaces of --token-broker-senders gateways the serving certificates are also "+
			"published to, as --token-broker-ca-configmap under "+trustKey+", which a gateway there mounts. "+
			"Empty, they are published to --trust-configmap alone.")
	flag.StringVar(&o.tokenBrokerCAConfigMap, "token-broker-ca-configmap", "",
		"The ConfigMap in each --token-broker-ca-namespaces namespace the serving certificates are published "+
			"to. The chart creates it.")
	o.registerDelegation(flag.CommandLine)
	o.workspaces.register(flag.CommandLine)
	flag.Parse()
	o.workspaces.visit(flag.CommandLine)

	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Each application's span goes where the standard OTEL_* variables name, and nowhere where they name no
	// endpoint (garam#2961, garam#3102).
	stopTracing, err := tracing.Start(ctx, "garam-connector")
	if err != nil {
		log.Error("tracing not started", "error", err)
		os.Exit(1)
	}
	err = run(ctx, o, log)
	flushTraces(ctx, stopTracing, log)
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Error("connector stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, o options, log *slog.Logger) error {
	namespaces, err := watchedNamespaces(o)
	if err != nil {
		return err
	}
	garamOn, err := garamGiven(o)
	if err != nil {
		return err
	}
	dnsNames := serviceNames(o.botTokenService, o.releaseNamespace)
	if o.trustPolicy, err = trustPolicyAccess(o.trustPolicy); err != nil {
		return err
	}
	if _, err := serviceAccounts("usage-senders", o.usageSenders); err != nil {
		return err
	}
	gatewayTrust, err := tokenBrokerCA(o, garamOn)
	if err != nil {
		return err
	}
	if _, err := workloadProof(o); err != nil {
		return err
	}
	if o.rotationPeriod <= 0 {
		return fmt.Errorf("--rotation-period is %v, and must be more than 0", o.rotationPeriod)
	}
	pinSecrets := commaList(o.keyPinsSecrets)
	if len(pinSecrets) == 0 {
		return errors.New("--key-pins-secrets is required")
	}
	var garam *garamLink
	if garamOn {
		if garam, err = garamClient(o.rootFile); err != nil {
			return err
		}
	}
	restConfig, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(), &clientcmd.ConfigOverrides{}).ClientConfig()
	if err != nil {
		return fmt.Errorf("load the Kubernetes client configuration: %w", err)
	}
	kube, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return fmt.Errorf("build the Kubernetes client: %w", err)
	}
	objects, err := kubeobjects.New(restConfig, namespaces)
	if err != nil {
		return err
	}
	release := workspaceaccess.Release{Namespace: o.releaseNamespace, Name: o.releaseName}
	workspaceRest, workspaceReads, workspaceKube, err := workspaceClients(restConfig)
	if err != nil {
		return err
	}
	tokenKube, err := tokenClient(restConfig)
	if err != nil {
		return err
	}
	liveBots, err := workspacekube.NewLiveBots(workspaceReads)
	if err != nil {
		return err
	}
	pluginStatus, err := workspacekube.NewPluginStatus(workspaceReads)
	if err != nil {
		return err
	}
	hosts, err := workspacekube.NewHosts(workspaceReads, workspaceKube, objects.Reader())
	if err != nil {
		return err
	}
	// Whom a Bot's workspaces act for is known once garam is connected, before anything is served.
	principals := &botPrincipals{}
	announced := &announcedCapabilities{}
	gate := capgate.New(announced.read, log)
	bots := workspacekube.Bots{
		Reader: objects.Reader(), Claims: objects.CachedClaims(), Release: o.releaseNamespace + "/" + o.releaseName,
	}
	if garamOn {
		bots.Record = func() string { return principals.record }
	}
	hosts.Record = bots.Record
	env := workspaceEnv{
		rest: workspaceRest, kube: workspaceKube, release: release, namespaces: namespaces,
		keys: workspaceKeys{credentialkube.Keys{Kube: kube}}, pods: workspacekube.Pods{Kube: workspaceKube},
		bots:  bots,
		pins:  pinskube.NewStores(workspaceKube, o.releaseNamespace, pinSecrets, workspacePinsKey),
		hosts: hosts, hostingPins: pinskube.NewStores(workspaceKube, o.releaseNamespace, pinSecrets, hostingPinsKey),
		liveBots: liveBots, pluginStatus: pluginStatus, providers: objects,
		service: o.botTokenService, address: o.botTokenAddress, botTokenAudience: o.botTokenAudience,
		serviceAudiences: serviceAudiences(o), principal: principals.of, identity: principals.identity,
		announced: gate.On, log: log,
		announcedInternet: func() (bool, bool) { return gate.Announced(workspaceaccess.CapabilityInternetEgress) },
	}
	var onBodies *bodies
	env.reads, env.bodies = workspaceReads, &onBodies
	tasks := newTaskTools(o.toolRelayAddress, &env)
	env.tasks, env.bodyStatus = tasks, pluginStatus
	workspaces, err := workspaceAccess(ctx, o.workspaces, env)
	if err != nil {
		return err
	}
	var beside http.Handler
	if workspaces != nil {
		beside = workspaces.Handler()
		log.Info("interface 7 is served, and interface 9's report of availability",
			"workspaceNamespace", o.workspaces.namespace)
	}
	// The serving certificates are published to the trust ConfigMap and its copy in each gateway's namespace.
	trust := gatewayTrust.Stores(
		botkube.TrustStore{Kube: kube, Namespace: o.releaseNamespace, Name: o.trustConfigMap, Key: trustKey})
	var certificates bottoken.Certificates
	if o.certificateSecret != "" {
		certificates = botkube.Certificates{Kube: kube, Namespace: o.releaseNamespace, Name: o.certificateSecret}
	}
	tokenConfig := bottoken.Config{
		Namespaces:   namespaces,
		Audience:     o.botTokenAudience,
		Keys:         botkube.Keys{Kube: kube},
		Pods:         botkube.Pods{Kube: tokenKube},
		Pins:         pinskube.NewStores(tokenKube, o.releaseNamespace, pinSecrets, tokenPinsKey),
		Trust:        trust,
		DNSNames:     dnsNames,
		Certificates: certificates,
		Beside:       beside,
		Log:          log,
	}
	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error {
		return copyToolProxyRoots(ctx, o.workspaces, gatewayTrust, kube, toolProxyRootsEvery, log)
	})
	if garam != nil {
		env := garamEnv{link: garam, kube: kube, objects: objects, namespaces: namespaces, rest: restConfig,
			release: release, log: log, keys: botkube.Keys{Kube: kube}, principals: principals, announced: announced, gate: gate,
			serviceAudiences: env.serviceAudiences, bots: env.bots, tasks: tasks, bodies: onBodies,
			stopRuns: stopRuns(workspaces)}
		if err := connectGaram(ctx, o, env, &tokenConfig, group); err != nil {
			return err
		}
	} else {
		log.Info("garam is off: nothing is registered, declared or reported")
	}
	if err := tasks.relayOn(o.toolRelayAddress, &tokenConfig); err != nil {
		return err
	}
	tokens := bottoken.NewService(tokenConfig)
	listener, err := net.Listen("tcp", o.botTokenAddress)
	if err != nil {
		return fmt.Errorf("listen for the bots' processes: %w", err)
	}
	group.Go(func() error { return objects.Start(ctx) })
	group.Go(func() error {
		if !objects.WaitForCacheSync(ctx) {
			_ = listener.Close()
			return ctx.Err()
		}
		return tokens.Serve(ctx, listener)
	})
	if workspaces != nil {
		group.Go(func() error {
			if !objects.WaitForCacheSync(ctx) {
				return ctx.Err()
			}
			return workspaces.Run(ctx)
		})
	}
	return group.Wait()
}

// watchedNamespaces are --watch-namespaces, given with the release and never holding its namespace.
func watchedNamespaces(o options) ([]string, error) {
	namespaces := commaList(o.watchNamespaces)
	if o.releaseNamespace == "" || o.releaseName == "" || len(namespaces) == 0 {
		return nil, errors.New("--release-namespace, --release-name and --watch-namespaces are all required")
	}
	if slices.Contains(namespaces, o.releaseNamespace) {
		return nil, fmt.Errorf("--watch-namespaces holds the release namespace %s: the manager's rights there would "+
			"let it run a Pod as the connector and take its credential (operator ADR 0114)", o.releaseNamespace)
	}
	return namespaces, nil
}

// trustPolicyAccess reads --trust-policy-access, none where it is empty.
func trustPolicyAccess(value string) (string, error) {
	switch value {
	case "":
		return connection.TrustPolicyAccessNone, nil
	case connection.TrustPolicyAccessNone, connection.TrustPolicyAccessRead, connection.TrustPolicyAccessWrite:
		return value, nil
	default:
		return "", fmt.Errorf("--trust-policy-access is %q, and must be none, read or write", value)
	}
}

// The budget of interface 6's client. Each call reads the Bot's Pod, its StatefulSet and its pins, and after
// a restart the bots call at once, which client-go's default of 5 a second would queue for minutes.
const (
	tokenQPS   = 100
	tokenBurst = 200
)

// tokenClient is interface 6's client for the Pods and the key pins, whose every request ends at readTimeout.
func tokenClient(base *rest.Config) (kubernetes.Interface, error) {
	budgeted := rest.CopyConfig(base)
	budgeted.QPS, budgeted.Burst, budgeted.Timeout = tokenQPS, tokenBurst, readTimeout
	client, err := kubernetes.NewForConfig(budgeted)
	if err != nil {
		return nil, fmt.Errorf("build interface 6's Kubernetes client: %w", err)
	}
	return client, nil
}

// garamGiven answers whether garam is on: --garam-url, --garam-root-file and --registration-token-file
// are given together, or none of them is and garam is off (ADR 0099 decision 3).
func garamGiven(o options) (bool, error) {
	given := 0
	for _, value := range []string{o.garamURL, o.rootFile, o.tokenFile} {
		if value != "" {
			given++
		}
	}
	switch given {
	case 0:
		return false, nil
	case 3:
		return true, nil
	default:
		return false, errors.New("--garam-url, --garam-root-file and --registration-token-file are given together " +
			"or not at all")
	}
}

// garamEnv is what the garam side of the connector is built from.
type garamEnv struct {
	// link reaches garam, trusting the configured root alone.
	link       *garamLink
	kube       kubernetes.Interface
	objects    *kubeobjects.Objects
	namespaces []string
	// rest and release build the live channel's Sandbox reads and name the workspaces it serves.
	rest    *rest.Config
	release workspaceaccess.Release
	log     *slog.Logger
	// keys verify the usage senders' tokens.
	keys bottoken.Keys
	// principals is bound to the declarations domain once it is built.
	principals *botPrincipals
	// announced is bound to the declarations domain once it is built, and gate answers by it which of the
	// connector's functions the cluster's announced capabilities turn on (REP-16, ADR 0356).
	announced *announcedCapabilities
	gate      *capgate.Gate
	// serviceAudiences are the audiences no Bot's service may name.
	serviceAudiences []string
	// bots reads the cluster's Bots, and tasks is bound to them and garam where the tools are served.
	bots  workspaceaccess.Bots
	tasks *taskTools
	// stopRuns stops every process a Bot's run has in its workspaces.
	stopRuns func(ctx context.Context, bot runstate.Bot, still func() bool) error
	// bodies are the bodies' place, nil where bodies are off.
	bodies *bodies
}

// connectGaram establishes the cluster's identity, builds the declarations domain, points interface 6
// at garam through tokens, and starts both in group.
func connectGaram(ctx context.Context, o options, env garamEnv, tokens *bottoken.Config, group *errgroup.Group) error {
	workload, err := workloadIdentity(o, env.kube)
	if err != nil {
		return err
	}
	identity := clusteridentity.NewService(clusteridentity.Config{
		Workload:       workload,
		BaseURL:        o.garamURL,
		HTTP:           env.link.Client,
		TokenFile:      o.tokenFile,
		Version:        version,
		Store:          secret.New(env.kube, o.releaseNamespace, o.identitySecret),
		Log:            env.log,
		RequestTimeout: requestTimeout,
		RotationPeriod: o.rotationPeriod,
	})
	link, err := identity.Establish(ctx)
	if err != nil {
		return err
	}
	env.log.Info("connected", "cluster", link.Cluster())
	// The manager runs the Bots of this record alone (garam ADR 0442 decision 14).
	published := botkube.TrustStore{
		Kube: env.kube, Namespace: o.releaseNamespace, Name: o.trustConfigMap, Key: declaration.RecordKey,
	}
	if err := published.Publish(ctx, []byte(link.Cluster())); err != nil {
		return fmt.Errorf("publish the cluster's record: %w", err)
	}
	senders, err := serviceAccounts("usage-senders", o.usageSenders)
	if err != nil {
		return err
	}
	var buffer *usage.Buffer
	var reported declaration.Usage
	if len(senders) > 0 {
		buffer = usage.NewBuffer()
		reported = buffer
	}
	declarations := declaration.NewService(declaration.Config{
		BaseURL:           o.garamURL,
		HTTP:              link.Client(),
		Record:            string(link.Cluster()),
		Release:           o.releaseNamespace + "/" + o.releaseName,
		Namespaces:        env.namespaces,
		ReportOnly:        o.reportOnly,
		TrustPolicyAccess: o.trustPolicy,
		ServesHub:         o.toolRelayAddress != "",
		RuntimeClass:      o.workspaces.announcedRuntimeClass(),
		Version:           version,
		Objects:           env.objects,
		Usage:             reported,
		Log:               env.log,
	})
	tokens.Record = string(link.Cluster())
	tokens.Bots = appliedBots{declarations}
	env.principals.record, env.principals.declarations = string(link.Cluster()), declarations
	env.announced.declarations = declarations
	if o.garamAudience == "" {
		return errors.New("--garam-audience is empty while garam is on: a bot's token names garam's issuer identifier")
	}
	// The process's token is garam's delegation for the bot, bound to the key of its proof (bot ADR 0108).
	processWorkload, err := workloadProof(o)
	if err != nil {
		return err
	}
	delegation := machinetoken.NewDelegation(machinetoken.DelegationConfig{
		Endpoint: link.TokenURL(), Identity: link, Token: link.Token, Invalidate: link.Invalidate,
		Workload: processWorkload, HTTP: env.link.Client, Log: env.log,
	})
	tokens.Delegation, tokens.GaramAudience = delegation, o.garamAudience
	if o.toolRelayAddress != "" {
		client, err := taskClient(o.rootFile)
		if err != nil {
			return err
		}
		err = env.tasks.bind(bottasks.Config{
			Bots:       hubBots{record: string(link.Cluster()), declarations: declarations, bots: env.bots},
			Delegation: delegation, Garam: o.garamAudience, HTTP: client, Log: env.log,
		}, runstate.Config{
			Garam: runstate.HTTPGaram{BaseURL: o.garamURL, Client: link.Client()}, Stop: env.stopRuns,
		}, env.log)
		if err != nil {
			return fmt.Errorf("build the task tools: %w", err)
		}
		group.Go(func() error { return env.tasks.runs.Run(ctx) })
	}
	brokerSenders, err := tokenBrokerSenders(o, true)
	if err != nil {
		return err
	}
	var dynamicClient dynamic.Interface
	if buffer != nil || len(brokerSenders) > 0 {
		if dynamicClient, err = dynamic.NewForConfig(env.rest); err != nil {
			return fmt.Errorf("build the workspaces' client: %w", err)
		}
	}
	if buffer != nil {
		receiver, pods := usageReceiver(o, o.workspaces, usageEnv{
			kube: env.kube, dynamic: dynamicClient, keys: env.keys, release: env.release,
			declarations: declarations, buffer: buffer, log: env.log,
		}, senders)
		tokens.Beside = besideWith(tokens.Beside, usage.Path, receiver)
		group.Go(func() error { return pods.Run(ctx) })
		env.log.Info("the egress gateways' usage is taken", "senders", senders)
	}
	if env.bodies != nil {
		if len(brokerSenders) == 0 {
			return errors.New("--bodies-namespace needs --token-broker-senders: a body's tokens are asked of the broker")
		}
		env.bodies.bot = brokerBots(declarations, string(link.Cluster()))
	}
	if len(brokerSenders) > 0 {
		broker := tokenBroker(o, o.workspaces, brokerEnv{
			kube: env.kube, dynamic: dynamicClient, release: env.release, declarations: declarations,
			garamURL: o.garamURL, garam: link.Client(), log: env.log, record: string(link.Cluster()),
			delegation: delegation,
			run:        env.tasks.RunOf, stands: env.tasks.Stands, held: env.tasks.Held,
			ownAudience: ownAudiences(env.serviceAudiences, env.keys), bodies: env.bodies,
		}, brokerSenders)
		tokens.Beside = besideWith(tokens.Beside, tokenbroker.PathPrefix, broker)
		env.tasks.gateways = broker
		// The server's shutdown waits for every request, and a gateway's stream ends by itself never.
		group.Go(func() error {
			<-ctx.Done()
			broker.Close()
			return nil
		})
		env.log.Info("the app connection token broker is served", "senders", brokerSenders)
	}
	channel, err := liveChannel(o.workspaces, liveChannelEnv{
		rest: env.rest, release: env.release, declarations: declarations, baseURL: o.garamURL, garam: env.link,
		token: link.Token, invalidate: link.Invalidate, announced: env.gate.On,
	})
	if err != nil {
		return err
	}
	group.Go(func() error { return link.Run(ctx) })
	group.Go(func() error { return link.SyncWorkload(ctx) })
	group.Go(func() error {
		if !env.objects.WaitForCacheSync(ctx) {
			return ctx.Err()
		}
		return declarations.Run(ctx)
	})
	if channel == nil {
		env.log.Info("the live channel is off: the agent-sandbox place has no node API credential")
		return nil
	}
	channel.Log = env.log
	group.Go(func() error {
		if !env.objects.WaitForCacheSync(ctx) {
			return ctx.Err()
		}
		// The channel ends only with ctx: its failures are logged and it opens again (CH-12).
		return livechannel.Run(ctx, *channel)
	})
	return nil
}

// appliedBots answers the bot token domain from the Bots the declarations domain applied (ADR 0097).
type appliedBots struct {
	declarations declaration.Service
}

func (a appliedBots) Applied(bot bottoken.Bot) (bottoken.Applied, bool) {
	applied, ok := a.declarations.Bot(bot.Namespace, bot.Name)
	return bottoken.Applied{DeclarationID: applied.DeclarationID, UID: applied.UID, GRN: applied.GRN}, ok
}

// botPrincipals answers whom a Bot's workspaces act for: the bot's GRN, where this record applied the Bot
// from a declaration it holds, and no one for any other Bot or while garam is off (garam root ADR-0344).
// connectGaram binds it before any workspace is served.
type botPrincipals struct {
	record       string
	declarations declaration.Service
}

func (p *botPrincipals) of(bot workspaceaccess.Bot) string {
	if p.declarations == nil {
		return ""
	}
	applied, ok := p.declarations.Bot(bot.Namespace, bot.Name)
	if !ok {
		return ""
	}
	if applied.GRN != "" {
		return applied.GRN
	}
	grn, err := bottoken.BotGRN(p.record, applied.DeclarationID)
	if err != nil {
		return ""
	}
	return string(grn)
}

// identity is what garam calls a Bot this record applied, and its organization, which owns it (garam root
// ADR-0374): the names the Bot's tool server tells its harness, for one that takes no server's instructions.
func (p *botPrincipals) identity(bot workspaceaccess.Bot) *access.Identity {
	if p.declarations == nil {
		return nil
	}
	if _, ok := p.declarations.Bot(bot.Namespace, bot.Name); !ok {
		return nil
	}
	return &access.Identity{Name: bot.Name, Owner: p.declarations.Names().Organization}
}

// announcedCapabilities answers what the declarations domain's last pass read of the cluster's RuntimeClass
// (REP-16), and that it read nothing while garam is off or before the first pass. connectGaram binds it.
type announcedCapabilities struct {
	declarations declaration.Service
}

func (a *announcedCapabilities) read() ([]string, bool) {
	if a.declarations == nil {
		return nil, false
	}
	status, ok := a.declarations.Status()
	if !ok || status.Capabilities == nil {
		return nil, false
	}
	return status.Capabilities, true
}

// workspaceKeys are the API server's keys for interface 7.
type workspaceKeys struct {
	keys credentialkube.Keys
}

func (k workspaceKeys) Keys(ctx context.Context) (workspaceaccess.Issuer, error) {
	read, err := k.keys.Keys(ctx)
	return workspaceaccess.Issuer{URL: read.URL, Keys: read.Keys}, err
}

// serviceNames are the DNS names a Service is reached by from another namespace.
func serviceNames(service, namespace string) []string {
	return []string{service + "." + namespace + ".svc", service + "." + namespace + ".svc.cluster.local"}
}

// commaList reads a comma-separated flag: each name once, without blanks.
func commaList(flagValue string) []string {
	var out []string
	for name := range strings.SplitSeq(flagValue, ",") {
		if name = strings.TrimSpace(name); name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// garamLink is what reaches garam: the client, and the TLS configuration and proxy its transport was built
// from, which the live channel's dial takes from here since the client's transport is wrapped for tracing
// and so is not an *http.Transport.
type garamLink struct {
	*http.Client
	tls   *tls.Config
	proxy func(*http.Request) (*url.URL, error)
}

// garamClient verifies garam against the configured root alone, and presents nothing (T-2). It keeps
// the default transport's proxy and timeouts, and follows no redirect: a redirect would carry the
// registration token, or the bearer token, to wherever it pointed. Its calls are traced with otelhttp
// except the declarations long poll, a process waiting every 30 to 50 seconds (ADR-0339 decision 4).
func garamClient(rootFile string) (*garamLink, error) {
	root, err := os.ReadFile(rootFile)
	if err != nil {
		return nil, fmt.Errorf("read the garam root file: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(root) {
		return nil, fmt.Errorf("%s holds no PEM certificate", rootFile)
	}
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, errors.New("the default HTTP transport is not an *http.Transport")
	}
	transport := base.Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}
	traced := otelhttp.NewTransport(transport,
		otelhttp.WithFilter(func(r *http.Request) bool { return !strings.HasSuffix(r.URL.Path, "/declarations") }),
		// A span is named by its method alone: the path holds identifiers a trace has no use for.
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return "garam " + r.Method }))
	return &garamLink{
		Client: &http.Client{
			Timeout:   requestTimeout,
			Transport: traced,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		tls:   transport.TLSClientConfig,
		proxy: transport.Proxy,
	}, nil
}

// flushTraces sends the spans held, within a bound, after ctx has ended.
func flushTraces(ctx context.Context, stop func(context.Context) error, log *slog.Logger) {
	flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
	defer cancel()
	if err := stop(flush); err != nil {
		log.Warn("traces not flushed", "error", err)
	}
}
