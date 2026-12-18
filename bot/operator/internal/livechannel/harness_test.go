package livechannel_test

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"

	v1alpha2 "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha2"
	"github.com/garamsh/garam/bot/operator/internal/livechannel"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

const (
	clusterToken = "cluster-token"
	nodeToken    = "node-token"
	sandboxNS    = "garam-sandboxes"
	botID        = "bot-mira"
	attachment   = "main"
	eventually   = 5 * time.Second
	tick         = 10 * time.Millisecond
)

var (
	release = workspaceaccess.Release{Namespace: "garam-system", Name: "garam"}
	mira    = livechannel.AppliedBot{Namespace: "game-team", Name: "mira", UID: "uid-mira"}
)

// harness is a fake garam that accepts the channel with v1alpha2's own server end, a fake node API,
// and a connector keeping the channel open between them.
type harness struct {
	t     *testing.T
	garam *httptest.Server
	node  *httptest.Server
	// peers are the channels garam accepted, in order; refuseNext answers the next opening 401.
	peers      chan *v1alpha2.Peer
	refuseNext atomic.Int32
	opened     atomic.Int32
	// nodeCalls are the requests the node API received; nodeHandler answers them.
	mu          sync.Mutex
	nodeCalls   []*http.Request
	nodeHandler http.HandlerFunc
	// sandboxes are the agent-sandbox namespace's Sandboxes by name; bots the Bots applied.
	sandboxes   map[string]*unstructured.Unstructured
	bots        map[string]livechannel.AppliedBot
	invalidated atomic.Int32
	// throttleNext answers the next opening 429 with a Retry-After of 7 seconds; waits are the waits
	// Run asked for between channels.
	throttleNext atomic.Int32
	waits        chan time.Duration
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, peers: make(chan *v1alpha2.Peer, 8), waits: make(chan time.Duration, 64), sandboxes: map[string]*unstructured.Unstructured{},
		bots: map[string]livechannel.AppliedBot{botID: mira}}
	// garam's machine listener offers HTTP/2 beside HTTP/1.1, as the fake does; the channel's
	// handshake is HTTP/1.1's alone (CH-1).
	h.garam = httptest.NewUnstartedServer(http.HandlerFunc(h.serveGaram))
	h.garam.EnableHTTP2 = true
	h.garam.TLS = &tls.Config{NextProtos: []string{"h2", "http/1.1"}}
	h.garam.StartTLS()
	t.Cleanup(h.garam.Close)
	h.node = httptest.NewUnstartedServer(http.HandlerFunc(h.serveNode))
	h.node.EnableHTTP2 = true
	h.node.StartTLS()
	t.Cleanup(h.node.Close)
	h.sandbox(mira, attachment, h.node.URL)
	return h
}

func (h *harness) serveGaram(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != v1alpha2.ChannelPath || r.Header.Get("Authorization") != "Bearer "+clusterToken {
		http.Error(w, "refused", http.StatusUnauthorized)
		return
	}
	if h.throttleNext.Load() > 0 {
		h.throttleNext.Add(-1)
		w.Header().Set("Retry-After", "7")
		http.Error(w, "throttled", http.StatusTooManyRequests)
		return
	}
	if h.refuseNext.Load() > 0 {
		h.refuseNext.Add(-1)
		http.Error(w, "refused", http.StatusUnauthorized)
		return
	}
	v1alpha2.Accept(w, r, func(peer *v1alpha2.Peer) {
		h.opened.Add(1)
		h.peers <- peer
		<-peer.Done()
	})
}

func (h *harness) serveNode(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	h.nodeCalls = append(h.nodeCalls, r)
	handler := h.nodeHandler
	h.mu.Unlock()
	if handler == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	handler(w, r)
}

// calls answers the requests the node API received.
func (h *harness) calls() []*http.Request {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]*http.Request(nil), h.nodeCalls...)
}

// sandbox puts the Sandbox this release makes for bot's attachment, naming endpoint.
func (h *harness) sandbox(bot livechannel.AppliedBot, attachment, endpoint string) *unstructured.Unstructured {
	name, labels := workspaceaccess.WorkspaceOf(release, workspaceaccess.Bot{Namespace: bot.Namespace, Name: bot.Name},
		bot.UID, attachment)
	s := &unstructured.Unstructured{}
	s.SetAPIVersion("agents.x-k8s.io/v1alpha1")
	s.SetKind("Sandbox")
	s.SetNamespace(sandboxNS)
	s.SetName(name)
	s.SetUID(types.UID("sandbox-uid-" + bot.Name + "-" + attachment))
	s.SetLabels(labels)
	if endpoint != "" {
		s.SetAnnotations(map[string]string{livechannel.AnnotationNodeEndpoint: endpoint})
	}
	h.mu.Lock()
	h.sandboxes[name] = s
	h.mu.Unlock()
	return s
}

func (h *harness) targets() livechannel.SandboxTargets {
	return livechannel.SandboxTargets{
		Bot: func(id string) (livechannel.AppliedBot, bool) {
			h.mu.Lock()
			defer h.mu.Unlock()
			bot, ok := h.bots[id]
			return bot, ok
		},
		Release:   release,
		Namespace: sandboxNS,
		Sandbox: func(_ context.Context, name string) (*unstructured.Unstructured, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			if s, ok := h.sandboxes[name]; ok {
				return s.DeepCopy(), nil
			}
			return nil, apierrors.NewNotFound(schema.GroupResource{Group: "agents.x-k8s.io", Resource: "sandboxes"}, name)
		},
	}
}

// run starts the connector's end of the channel and answers the first channel garam accepted.
func (h *harness) run() *v1alpha2.Peer {
	h.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	h.t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			require.ErrorIs(h.t, err, context.Canceled)
		case <-time.After(eventually):
			h.t.Error("Run did not return at its context's end")
		}
	})
	// The connector hands the dialer its garam transport's TLS, which net/http has given h2 by the
	// time the channel opens, since registration and the declarations went through it first.
	garamTLS := h.garam.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	garamTLS.NextProtos = []string{"h2", "http/1.1"}
	dialer := livechannel.Dialer{BaseURL: h.garam.URL, TLS: garamTLS}
	go func() {
		done <- livechannel.Run(ctx, livechannel.Config{
			Dial:       dialer.Dial,
			Token:      func(context.Context) (string, error) { return clusterToken, nil },
			Invalidate: func(string) { h.invalidated.Add(1) },
			Handler: livechannel.Handler(h.targets(), livechannel.NodeAPI{
				Transport: h.node.Client().Transport,
				Token:     func() (string, error) { return nodeToken, nil },
			}, nil),
			Sleep: func(ctx context.Context, d time.Duration) error {
				select {
				case h.waits <- d:
				default:
				}
				return ctx.Err()
			},
		})
	}()
	return h.peer()
}

// peer answers the next channel garam accepts.
func (h *harness) peer() *v1alpha2.Peer {
	h.t.Helper()
	select {
	case peer := <-h.peers:
		return peer
	case <-time.After(eventually):
		h.t.Fatal("no channel was opened")
		return nil
	}
}

// call sends a call on peer, as garam does, and answers the answer.
func call(t *testing.T, peer *v1alpha2.Peer, method string, w v1alpha2.Workspace, suffix string, query url.Values,
	body io.Reader,
) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, w.URL(suffix, query).String(), body)
	require.NoError(t, err)
	resp, err := peer.RoundTrip(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

var miraMain = v1alpha2.Workspace{Bot: botID, Attachment: attachment}

// sandboxNameOf answers the name of the Sandbox this release makes for bot's attachment, and its labels.
func (h *harness) sandboxNameOf(bot livechannel.AppliedBot, attachment string) (string, map[string]string) {
	return workspaceaccess.WorkspaceOf(release, workspaceaccess.Bot{Namespace: bot.Namespace, Name: bot.Name},
		bot.UID, attachment)
}

// sandboxName is mira's main workspace's Sandbox.
func (h *harness) sandboxName() string {
	name, _ := h.sandboxNameOf(mira, attachment)
	return name
}
