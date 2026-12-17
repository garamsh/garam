package v1alpha2

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// ProblemContentType is the media type of every answer the client makes itself rather than relays
// from the node API (CH-11).
const ProblemContentType = "application/problem+json"

// Problem is an RFC 9457 problem document.
type Problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// ProblemName is the last part of a problem's type URI.
type ProblemName string

// The problems the client answers itself (CH-11).
const (
	// ProblemUnknownWorkspace: the bot is not one the client applied from a declaration it holds, or
	// it has no workspace of the attachment the client made. Neither is told apart (CH-7).
	ProblemUnknownWorkspace ProblemName = "unknown-workspace"
	// ProblemUnknownCall: the method and path are not a call of this release (CH-6).
	ProblemUnknownCall ProblemName = "unknown-call"
	// ProblemWorkspaceUnreachable: the workspace has no node endpoint yet, or its node API did not
	// answer. Retried after Retry-After.
	ProblemWorkspaceUnreachable ProblemName = "workspace-unreachable"
)

// problemPrefix is what every type URI of this version starts with.
const problemPrefix = "tag:garam.sh,2026:cluster-connection/v1alpha2/"

// TypeURI answers the problem's type URI.
func (n ProblemName) TypeURI() string { return problemPrefix + string(n) }

// problems are each problem's status and title.
var problems = map[ProblemName]struct {
	status int
	title  string
}{
	ProblemUnknownWorkspace:     {http.StatusNotFound, "No such workspace"},
	ProblemUnknownCall:          {http.StatusNotFound, "No such call"},
	ProblemWorkspaceUnreachable: {http.StatusServiceUnavailable, "The workspace cannot be reached"},
}

// RetryAfterSeconds is the Retry-After the client sends with workspace-unreachable.
const RetryAfterSeconds = 1

// WriteProblem answers w with the problem named, and detail, which carries no credential, no path in
// the workspace and nothing of a body (CH-10).
func WriteProblem(w http.ResponseWriter, name ProblemName, detail string) {
	known := problems[name]
	if name == ProblemWorkspaceUnreachable {
		w.Header().Set("Retry-After", strconv.Itoa(RetryAfterSeconds))
	}
	w.Header().Set("Content-Type", ProblemContentType)
	w.WriteHeader(known.status)
	_ = json.NewEncoder(w).Encode(Problem{Type: name.TypeURI(), Title: known.title, Status: known.status, Detail: detail})
}
