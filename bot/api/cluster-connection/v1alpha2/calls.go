package v1alpha2

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// ChannelPath is where the client opens the channel, relative to the base URL it is configured with
// (CH-1).
const ChannelPath = "/cluster-connection/v1alpha2/clusters/self/channel"

// Subprotocol is the WebSocket subprotocol that names what the channel carries: HTTP/2 with prior
// knowledge, the client in the server's role (CH-1, CH-2).
const Subprotocol = "h2.cluster-connection.garam.sh"

// Host is the authority every request on the channel names. It addresses nothing: the channel reaches
// one client alone.
const Host = "connector"

// workspacePrefix is the path every call on the channel starts with, a bot's attachment's workspace.
const workspacePrefix = "/v1alpha2/bots/{bot}/workspaces/{attachment}/"

// Call is one call the channel carries (CH-6): a method and path on a workspace, and the node API call
// the client passes it to.
type Call struct {
	// Method is the HTTP method; empty is every method, which only the port proxy takes.
	Method string
	// Pattern is the path, in net/http's pattern form, below a workspace.
	Pattern string
	// NodeSuffix is the node API's path below its Sandbox, with the same wildcards.
	NodeSuffix string
	// Query names the query parameters passed to the node API; the rest are dropped. The port proxy
	// passes its whole query.
	Query []string
	// Proxy marks the port proxy, which passes the request's end-to-end headers to the guest.
	Proxy bool
	// Socket marks the guest port's WebSocket (CH-13): the client opens the WebSocket at the node API's
	// port proxy over HTTP/1.1 and carries its bytes in the call's request and answer bodies.
	Socket bool
}

// The node API's query parameters a call names (garamsh/sandbox-capabilities).
const (
	queryPath    = "path"
	queryPattern = "pattern"
	queryOwner   = "owner"
	// queryContainer names the container of the workspace Pod a call acts in (CH-15); absent is its main
	// container.
	queryContainer = "container"
)

// The calls of this release, each workspace node API v1 call of the same name (CH-6). Exec and restart
// are not among them.
var (
	CallWake      = Call{Method: http.MethodPost, Pattern: "wake", NodeSuffix: "wake"}
	CallPause     = Call{Method: http.MethodPost, Pattern: "pause", NodeSuffix: "pause"}
	CallTerminal  = Call{Method: http.MethodPost, Pattern: "terminal", NodeSuffix: "terminal", Query: []string{queryContainer}}
	CallFileRead  = Call{Method: http.MethodGet, Pattern: "file", NodeSuffix: "file", Query: []string{queryPath, queryContainer}}
	CallFileWrite = Call{Method: http.MethodPut, Pattern: "file", NodeSuffix: "file",
		Query: []string{queryPath, queryOwner, queryContainer}}
	CallFilePatch = Call{Method: http.MethodPatch, Pattern: "file", NodeSuffix: "file",
		Query: []string{queryPath, queryOwner, queryContainer}}
	CallFileRemove = Call{Method: http.MethodDelete, Pattern: "file", NodeSuffix: "file",
		Query: []string{queryPath, queryContainer}}
	CallFileList = Call{Method: http.MethodGet, Pattern: "files", NodeSuffix: "files",
		Query: []string{queryPath, queryContainer}}
	CallFileSearch = Call{Method: http.MethodGet, Pattern: "files/search", NodeSuffix: "files/search",
		Query: []string{queryPath, queryPattern, queryContainer}}
	CallPortList   = Call{Method: http.MethodGet, Pattern: "ports", NodeSuffix: "ports"}
	CallPortExpose = Call{Method: http.MethodPut, Pattern: "ports/{port}", NodeSuffix: "ports/{port}"}
	CallPortClose  = Call{Method: http.MethodDelete, Pattern: "ports/{port}", NodeSuffix: "ports/{port}"}
	CallPortProxy  = Call{Pattern: "ports/{port}/proxy/{path...}", NodeSuffix: "ports/{port}/proxy/{path...}",
		Proxy: true}
	CallPortSocket = Call{Method: http.MethodPost, Pattern: "ports/{port}/socket/{path...}",
		NodeSuffix: "ports/{port}/proxy/{path...}", Proxy: true, Socket: true}
)

// Calls answers every call of this release.
func Calls() []Call {
	return []Call{CallWake, CallPause, CallTerminal, CallFileRead, CallFileWrite, CallFilePatch, CallFileRemove,
		CallFileList, CallFileSearch, CallPortList, CallPortExpose, CallPortClose, CallPortProxy, CallPortSocket}
}

// SandboxHeader names, on every answer the client relays from the node API, the UID of the Sandbox the
// workspace is (CH-14). garam builds a guest port's preview address from it.
const SandboxHeader = "Garam-Sandbox-Uid"

// SocketRequestHeaders are the opening handshake's headers a socket call carries to the guest (CH-13),
// and SocketAnswerHeaders the ones of the guest's handshake answer its 200 carries back.
var (
	SocketRequestHeaders = []string{"Sec-Websocket-Key", "Sec-Websocket-Version", "Sec-Websocket-Protocol",
		"Sec-Websocket-Extensions"}
	SocketAnswerHeaders = []string{"Sec-Websocket-Accept", "Sec-Websocket-Protocol", "Sec-Websocket-Extensions"}
)

// Route is the call's pattern on the channel, as net/http's ServeMux takes it.
func (c Call) Route() string {
	route := workspacePrefix + c.Pattern
	if c.Method == "" {
		return route
	}
	return c.Method + " " + route
}

// Workspace names the workspace a call acts on: a bot by its declaration identifier, and the name of
// one of its workspace attachments.
type Workspace struct {
	Bot        string
	Attachment string
}

// identifier is a declaration identifier or an attachment name as a path segment takes it: a DNS-1123
// label's characters and length, which every bot GRN's identifier and every attachment name has.
var identifier = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

// Valid answers whether both names are identifiers a path may carry.
func (w Workspace) Valid() bool {
	return identifier.MatchString(w.Bot) && identifier.MatchString(w.Attachment)
}

// URL answers the URL of the call on w, with suffix the call's path below the workspace, wildcards
// filled (such as "ports/8080"), and query the call's query. The server sends it on the channel.
func (w Workspace) URL(suffix string, query url.Values) *url.URL {
	return &url.URL{
		Scheme:   "https",
		Host:     Host,
		Path:     "/v1alpha2/bots/" + w.Bot + "/workspaces/" + w.Attachment + "/" + strings.TrimPrefix(suffix, "/"),
		RawQuery: query.Encode(),
	}
}

// WorkspaceOf answers the workspace a request routed by a Call's Route names.
func WorkspaceOf(r *http.Request) Workspace {
	return Workspace{Bot: r.PathValue("bot"), Attachment: r.PathValue("attachment")}
}

// NodeSuffixOf answers the node API path below the Sandbox for r, routed by c: c's NodeSuffix with the
// request's wildcards filled.
func (c Call) NodeSuffixOf(r *http.Request) string {
	suffix := c.NodeSuffix
	for _, name := range []string{"port", "path"} {
		suffix = strings.Replace(suffix, "{"+name+"}", r.PathValue(name), 1)
		suffix = strings.Replace(suffix, "{"+name+"...}", r.PathValue(name), 1)
	}
	return suffix
}

// NodeQuery answers the query passed to the node API for r: the parameters c names, or the whole query
// for the port proxy.
func (c Call) NodeQuery(r *http.Request) url.Values {
	query := r.URL.Query()
	if c.Proxy {
		return query
	}
	passed := url.Values{}
	for _, name := range c.Query {
		if values, ok := query[name]; ok {
			passed[name] = values
		}
	}
	return passed
}
