package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1/reference"
	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
	"github.com/garamsh/garam/bot/operator/internal/usage"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

const (
	gatewayNamespace = "egress-gateway"
	gatewayAccount   = "sluice"
	garamIssuer      = "https://garam.example/api"
	// hubBot is the Bot whose service is no audience of the cluster's own.
	hubBot = "hub"
	// gatewayKey is the public key an egress gateway sends for a token to be bound to.
	gatewayKey = `{"kty":"EC","crv":"P-256","x":"f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU",` +
		`"y":"x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0"}`
)

// referenceGaram is the cluster connection's reference server, and the audiences a token was asked of it for.
type referenceGaram struct {
	server  *httptest.Server
	fixture http.Handler

	mu    sync.Mutex
	asked []string
}

func startGaram(t *testing.T) *referenceGaram {
	t.Helper()
	g := &referenceGaram{}
	var handler http.Handler
	g.server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/token" {
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
			if form, err := url.ParseQuery(string(body)); err == nil && form.Has("actor_token") {
				g.mu.Lock()
				g.asked = append(g.asked, form.Get("audience"))
				g.mu.Unlock()
			}
		}
		handler.ServeHTTP(w, r)
	}))
	g.server.StartTLS()
	t.Cleanup(g.server.Close)
	built := reference.New(reference.Config{BaseURL: g.server.URL, PageSize: 100, Now: time.Now, Random: rand.Reader})
	handler, g.fixture = built.Handler(), built.Fixture()
	return g
}

func (g *referenceGaram) fix(t *testing.T, action string, q reference.FixtureRequest) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(q)
	require.NoError(t, err)
	answer := httptest.NewRecorder()
	g.fixture.ServeHTTP(answer, httptest.NewRequest(http.MethodPost, "/"+action, bytes.NewReader(encoded)))
	require.Equal(t, http.StatusOK, answer.Code, answer.Body.String())
	var out map[string]any
	require.NoError(t, json.Unmarshal(answer.Body.Bytes(), &out))
	return out
}

func (g *referenceGaram) audiences() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.asked)
}

// lockedLog is what the connector logged.
type lockedLog struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

// refused answers whether a token was refused for audience as one of the cluster's own.
func (l *lockedLog) refused(audience string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for line := range strings.Lines(l.text.String()) {
		if strings.Contains(line, "is one of the cluster's own") &&
			slices.Contains(strings.Fields(line), "audience="+audience) {
			return true
		}
	}
	return false
}

// written is content in a file of the test's own.
func written(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, content, 0o600))
	return path
}

// accountToken is a token of the ServiceAccount namespace/name, which it makes, for audience.
func accountToken(t *testing.T, kube kubernetes.Interface, namespace, name, audience string) string {
	t.Helper()
	accounts := kube.CoreV1().ServiceAccounts(namespace)
	_, err := accounts.Create(t.Context(), &corev1.ServiceAccount{Name: name}, metav1.CreateOptions{})
	require.NoError(t, err)
	token, err := accounts.CreateToken(t.Context(), name, &authenticationv1.TokenRequest{
		Spec: authenticationv1.TokenRequestSpec{Audiences: []string{audience}},
	}, metav1.CreateOptions{})
	require.NoError(t, err)
	return token.Status.Token
}

// serveSandboxes has the API server serve agent-sandbox's Sandbox, and answers a client of it.
func serveSandboxes(t *testing.T) dynamic.Interface {
	t.Helper()
	config, err := clientcmd.BuildConfigFromFlags("", os.Getenv("KUBECONFIG"))
	require.NoError(t, err)
	_, err = envtest.InstallCRDs(config, envtest.CRDInstallOptions{CRDs: []*apiextensionsv1.CustomResourceDefinition{{
		Name: sandboxResource.Resource + "." + sandboxResource.Group,
		Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group: sandboxResource.Group, Scope: apiextensionsv1.NamespaceScoped,
			Names: apiextensionsv1.CustomResourceDefinitionNames{Plural: sandboxResource.Resource, Kind: "Sandbox"},
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{{
				Name: sandboxResource.Version, Served: true, Storage: true,
				Schema: &apiextensionsv1.CustomResourceValidation{OpenAPIV3Schema: &apiextensionsv1.JSONSchemaProps{
					Type: "object", XPreserveUnknownFields: ptr.To(true),
				}},
			}},
		},
	}}})
	require.NoError(t, err)
	client, err := dynamic.NewForConfig(config)
	require.NoError(t, err)
	return client
}

func TestRun_TheTokenBrokerAsksGaramForNoAudienceOfTheClustersOwn(t *testing.T) {
	kube := startAPIServer(t)
	for _, name := range []string{brokerSandboxNamespace, gatewayNamespace} {
		_, err := kube.CoreV1().Namespaces().Create(t.Context(),
			&corev1.Namespace{Name: name}, metav1.CreateOptions{})
		require.NoError(t, err)
	}
	const identitySecret = "garam-connector-identity"
	_, err := kube.CoreV1().Secrets(offRelease).Create(t.Context(),
		&corev1.Secret{Name: identitySecret}, metav1.CreateOptions{})
	require.NoError(t, err)
	client := serveSandboxes(t)
	garam := startGaram(t)
	root := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: garam.server.Certificate().Raw})
	minted := garam.fix(t, "mint-token", reference.FixtureRequest{})
	registration, cluster := minted["registrationToken"].(string), reference.GRN(minted["cluster"].(string))
	proof := accountToken(t, kube, offRelease, "garam-connector", garam.server.URL+"/oauth/token")
	gateway := accountToken(t, kube, gatewayNamespace, gatewayAccount, tokenbroker.DefaultAudience)

	const llmURL, toolsURL = "https://gateway.invalid", "https://tools.invalid"
	address := freeAddress(t)
	o := options{
		releaseNamespace: offRelease, releaseName: offReleaseName, watchNamespaces: offWatched,
		rotationPeriod: time.Hour, identitySecret: identitySecret,
		botTokenAddress: address, botTokenService: offService, botTokenAudience: bottoken.DefaultAudience,
		trustConfigMap: trustName, keyPinsSecrets: pinsSecretOne + "," + pinsSecretTwo,
		garamURL: garam.server.URL, rootFile: written(t, "root", root),
		tokenFile:     written(t, "registration", []byte(registration)),
		garamAudience: garamIssuer, workloadProofFile: written(t, "proof", []byte(proof)),
		usageAudience: usage.DefaultAudience, tokenBrokerAudience: tokenbroker.DefaultAudience,
		tokenBrokerSenders: gatewayNamespace + "/" + gatewayAccount,
		workspaces: workspaceOptions{
			defaultCPU: "1", defaultMemory: defaultSize, defaultDisk: defaultSize, provider: podPlaceName,
			namespace: offWorkspaces, audience: workspaceAudience,
			helperImage:       "registry.invalid/helper:1@sha256:" + sixtyFourZeros,
			podEnforcesEgress: true, podEgressLLMURL: llmURL, podToolProxyURL: toolsURL,
			sandboxNamespace: brokerSandboxNamespace, sandboxRuntimeClass: testRuntimeClass, sandboxStopGrace: time.Second,
			sandboxDataVolume: "claim", sandboxEgressLLMURL: llmURL, sandboxToolProxyURL: toolsURL,
			sandboxNodeAudience: nodeAudience, maxDials: 8,
		},
	}
	o.workspaces.sandboxNodeCredentialFile = written(t, "node", []byte("token"))
	o.workspaces.sandboxNodeCAFile = o.rootFile
	ctx, cancel := context.WithCancel(context.Background())
	done, log := make(chan error, 1), &lockedLog{}
	go func() { done <- run(ctx, o, slog.New(slog.NewTextHandler(log, nil))) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("run = %v", err)
		}
	})

	audiences := map[string]string{
		"own-garam": garamIssuer, "own-broker": tokenbroker.DefaultAudience, "own-usage": usage.DefaultAudience,
		"own-node": nodeAudience, "own-tokens": bottoken.DefaultAudience, "own-workspaces": workspaceAudience,
		hubBot: hubAudience,
	}
	trust := published(t, kube).Transport.(*http.Transport).TLSClientConfig
	conn, err := grpc.NewClient("passthrough:///"+address,
		grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
			RootCAs: trust.RootCAs, ServerName: trust.ServerName, MinVersion: tls.VersionTLS13,
		})))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	broker := tokenv1.NewTokenBrokerClient(conn)
	principals := map[string]string{}
	for name, audience := range audiences {
		object, err := json.Marshal(botv1.Bot{
			APIVersion: botv1.GroupVersion.String(), Kind: "Bot", Namespace: offWatched, Name: name,
			Spec: botv1.BotSpec{
				Persona: botv1.Persona{Role: "Game Lead"}, Agent: botv1.Agent{Harness: "claude-code"},
				Permissions: botv1.Permissions{Services: []botv1.ServicePermission{{
					Name: botv1.ServiceCodehub, Server: hubAudience, Audience: audience, Scope: []string{repoRead},
				}}},
			},
		})
		require.NoError(t, err)
		declared := garam.fix(t, "declare", reference.FixtureRequest{Cluster: cluster, ID: "bot-" + name, Object: object})
		principals[name] = declared["grn"].(string)
	}
	bots := client.Resource(botv1.GroupVersion.WithResource("bots")).Namespace(offWatched)
	sandboxes := client.Resource(sandboxResource).Namespace(brokerSandboxNamespace)
	release := workspaceaccess.Release{Namespace: offRelease, Name: offReleaseName}
	for name, audience := range audiences {
		var uid string
		require.Eventually(t, func() bool {
			bot, err := bots.Get(t.Context(), name, metav1.GetOptions{})
			if err == nil {
				uid = string(bot.GetUID())
			}
			return err == nil
		}, 30*time.Second, 50*time.Millisecond, "the Bot %s is applied", name)
		sandbox := brokerSandbox(brokerSandboxNamespace, name, release)
		labels := sandbox.GetLabels()
		labels[workspaceaccess.LabelBotNamespace], labels[workspaceaccess.LabelBotName] = offWatched, name
		labels[workspaceaccess.LabelBotUID] = uid
		sandbox.SetLabels(labels)
		sandbox.SetUID("")
		made, err := sandboxes.Create(t.Context(), sandbox, metav1.CreateOptions{})
		require.NoError(t, err)

		before := len(garam.audiences())
		require.Eventually(t, func() bool {
			_, err = broker.IssueToken(metadata.AppendToOutgoingContext(t.Context(), "authorization", "Bearer "+gateway),
				&tokenv1.IssueTokenRequest{
					Connection: botv1.ServiceCodehub, Principal: principals[name], ProofJwk: gatewayKey,
					Workspace: &tokenv1.Workspace{Sandbox: &tokenv1.Sandbox{
						Namespace: brokerSandboxNamespace, Name: name, Uid: string(made.GetUID()),
					}},
				})
			// Until the pass that applied the Bot has ended the broker refuses it as one it does not know.
			if name == hubBot {
				return len(garam.audiences()) > before
			}
			return log.refused(audience)
		}, 30*time.Second, 50*time.Millisecond, "%s: %v", name, err)
		if name == hubBot {
			assert.Equal(t, hubAudience, garam.audiences()[before], "control: a service of another audience is asked for")
			continue
		}
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
		assert.Len(t, garam.audiences(), before, "%s is asked of garam", audience)
	}
}
