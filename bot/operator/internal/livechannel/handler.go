package livechannel

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"slices"
	"strings"

	v1alpha2 "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha2"
)

// The errors a Targets answers.
var (
	// ErrUnknownWorkspace: no workspace of the attachment of a Bot this record applied (CH-7).
	ErrUnknownWorkspace = errors.New("unknown workspace")
	// ErrUnreachable: the workspace is the connector's, but its node API cannot be reached yet.
	ErrUnreachable = errors.New("the workspace's node API cannot be reached")
)

// Target is the Sandbox a workspace is, and the node API that runs it.
type Target struct {
	// Endpoint is the node API's base URL, https with no path.
	Endpoint  *url.URL
	Namespace string
	Name      string
	// UID is the Sandbox's, named on every answer relayed from it (CH-14).
	UID string
}

// Targets resolves a workspace the channel names to its Target, answering ErrUnknownWorkspace for one
// that is not the connector's and ErrUnreachable for one whose node API is not known yet.
type Targets interface {
	Target(ctx context.Context, w v1alpha2.Workspace) (Target, error)
}

// NodeAPI is how the connector calls the node API: a transport that verifies the node agent against
// the configured roots alone and goes through no proxy, and the connector's own credential, its
// projected ServiceAccount token.
type NodeAPI struct {
	Transport http.RoundTripper
	Token     func() (string, error)
}

// passedHeaders are the request headers a call other than the port proxy passes to the node API, and
// the answer headers it passes back; the node API's body types name nothing else.
var passedHeaders = []string{"Content-Type", "Accept"}

// Handler serves the calls of v1alpha2's table on the workspaces targets resolves, each passed to node
// (CH-6 to CH-11). A request of no call is answered unknown-call.
func Handler(targets Targets, node NodeAPI, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	mux := http.NewServeMux()
	for _, call := range v1alpha2.Calls() {
		mux.Handle(call.Route(), callHandler{call: call, targets: targets, node: node, log: log})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		v1alpha2.WriteProblem(w, v1alpha2.ProblemUnknownCall, "")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A path not in its clean form is no call: the mux would redirect it to another path.
		if path.Clean(r.URL.Path) != r.URL.Path && path.Clean(r.URL.Path)+"/" != r.URL.Path {
			v1alpha2.WriteProblem(w, v1alpha2.ProblemUnknownCall, "")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

type callHandler struct {
	call    v1alpha2.Call
	targets Targets
	node    NodeAPI
	log     *slog.Logger
}

func (h callHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	workspace := v1alpha2.WorkspaceOf(r)
	logged := h.log.With("bot", workspace.Bot, "attachment", workspace.Attachment, "call", h.call.Pattern,
		"method", r.Method)
	if !workspace.Valid() {
		v1alpha2.WriteProblem(w, v1alpha2.ProblemUnknownWorkspace, "")
		logged.Info("a call on the live channel was refused", "problem", v1alpha2.ProblemUnknownWorkspace)
		return
	}
	target, err := h.targets.Target(r.Context(), workspace)
	switch {
	case errors.Is(err, ErrUnknownWorkspace):
		v1alpha2.WriteProblem(w, v1alpha2.ProblemUnknownWorkspace, "")
		logged.Info("a call on the live channel was refused", "problem", v1alpha2.ProblemUnknownWorkspace)
		return
	case err != nil:
		v1alpha2.WriteProblem(w, v1alpha2.ProblemWorkspaceUnreachable, "")
		logged.Warn("a call on the live channel found no node API", "error", err)
		return
	}
	token, err := h.node.Token()
	if err != nil {
		v1alpha2.WriteProblem(w, v1alpha2.ProblemWorkspaceUnreachable, "")
		logged.Error("the node API credential could not be read", "error", err)
		return
	}
	if h.call.Socket {
		h.socket(w, r, target, token, logged)
		return
	}
	status := 0
	proxy := &httputil.ReverseProxy{
		Rewrite:   func(pr *httputil.ProxyRequest) { h.rewrite(pr, target, token) },
		Transport: h.node.Transport,
		ModifyResponse: func(resp *http.Response) error {
			status = resp.StatusCode
			if !h.call.Proxy {
				keep(resp.Header)
			}
			resp.Header.Set(v1alpha2.SandboxHeader, target.UID)
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			if errors.Is(err, context.Canceled) {
				return
			}
			v1alpha2.WriteProblem(w, v1alpha2.ProblemWorkspaceUnreachable, "")
			logged.Warn("the node API did not answer a call on the live channel", "error", err)
		},
	}
	proxy.ServeHTTP(w, r)
	if status != 0 {
		logged.Info("a call on the live channel was answered", "status", status)
	}
}

// rewrite points the outgoing request at the target's node API call, with the call's query alone, the
// connector's credential, and only the headers the call passes (CH-8).
func (h callHandler) rewrite(pr *httputil.ProxyRequest, target Target, token string) {
	out := pr.Out
	out.URL = h.nodeURL(pr.In, target)
	out.Host = ""
	if !h.call.Proxy {
		keep(out.Header)
	}
	out.Header.Del("Authorization")
	out.Header.Del("Proxy-Authorization")
	out.Header.Set("Authorization", "Bearer "+token)
}

// nodeURL is the node API's URL of the call r on target, with the call's query alone.
func (h callHandler) nodeURL(r *http.Request, target Target) *url.URL {
	return &url.URL{
		Scheme: target.Endpoint.Scheme,
		Host:   target.Endpoint.Host,
		Path: "/v1/namespaces/" + target.Namespace + "/sandboxes/" + target.Name + "/" +
			strings.TrimPrefix(h.call.NodeSuffixOf(r), "/"),
		RawQuery: h.call.NodeQuery(r).Encode(),
	}
}

// keep leaves in header only the headers a call other than the port proxy passes.
func keep(header http.Header) {
	for name := range header {
		if !slices.ContainsFunc(passedHeaders, func(passed string) bool { return strings.EqualFold(name, passed) }) {
			header.Del(name)
		}
	}
}
