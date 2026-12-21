package reference

import (
	"encoding/json"
	"net/http"
	"slices"
	"time"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

// maxConnectionTokenBytes bounds a connection token request (CTOK-1): its members are each bounded.
const maxConnectionTokenBytes = 8 << 10

// The statuses of an app connection the fixture keeps (CTOK-3).
const (
	connectionConnected       = "connected"
	connectionReconnectNeeded = "reconnect_needed"
)

// appConnection is an app connection the organization keeps: the access token the reference server
// answers as it is, as a server that renews it would answer the token it renewed (CTOK-4).
type appConnection struct {
	status string
	token  connection.ConnectionToken
	// allowAll allows every bot of the organization, and allowed the bots named by declaration identifier.
	allowAll bool
	allowed  []string
}

// ConnectionFile is the file of the fixture's connection: the app connection the organization keeps.
type ConnectionFile struct {
	Name        string                           `json:"name"`
	Status      string                           `json:"status"`
	AccessToken string                           `json:"accessToken"`
	ExpiresAt   time.Time                        `json:"expiresAt"`
	Hosts       []string                         `json:"hosts"`
	Header      connection.ConnectionTokenHeader `json:"header"`
	AllowAll    bool                             `json:"allowAll"`
	Allowed     []string                         `json:"allowed"`
	// TokenType and UserAgentComment are what a server answers with a token bound to a request's proofJwk
	// (CTOK-7, CTOK-8): it answers neither to a request that carries none.
	TokenType        string `json:"tokenType,omitempty"`
	UserAgentComment string `json:"userAgentComment,omitempty"`
}

// ConnectionKept is the fixture's answer to connection.
type ConnectionKept struct {
	Cluster    GRN    `json:"cluster"`
	Connection string `json:"connection"`
}

// keepConnection has the organization of the record keep the app connection held, replacing one of the
// same name. The reference server keeps one organization, so every record of it reaches it.
func (s *Server) keepConnection(grn GRN, raw json.RawMessage) (ConnectionKept, error) {
	var held ConnectionFile
	if err := json.Unmarshal(raw, &held); err != nil {
		return ConnectionKept{}, refuse(http.StatusBadRequest, codeInvalidRequest, "the connection file does not read")
	}
	token := connection.ConnectionToken{AccessToken: held.AccessToken, ExpiresAt: held.ExpiresAt, Hosts: held.Hosts,
		Header: held.Header, TokenType: held.TokenType, UserAgentComment: held.UserAgentComment}
	if held.Name == "" || !slices.Contains([]string{connectionConnected, connectionReconnectNeeded}, held.Status) ||
		connection.CheckConnectionToken(token, s.cfg.Now()) != nil {
		return ConnectionKept{}, refuse(http.StatusBadRequest, codeInvalidRequest,
			"the connection needs a name, a status connected or reconnect_needed, and a token CTOK-4 admits")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.clusters[grn]; !ok {
		return ConnectionKept{}, errNoCluster
	}
	s.connections[held.Name] = &appConnection{
		status: held.Status, token: token, allowAll: held.AllowAll, allowed: slices.Clone(held.Allowed),
	}
	return ConnectionKept{Cluster: grn, Connection: held.Name}, nil
}

// issueConnectionToken answers CTOK-1 to CTOK-4: a token of the connection for a workspace of a Bot a
// live declaration places on the record, whose principal is that Bot's GRN and whom the connection
// allows.
func (s *Server) issueConnectionToken(w http.ResponseWriter, r *http.Request) error {
	if err := s.authenticateFirst(r); err != nil {
		return err
	}
	var q connection.ConnectionTokenRequest
	if err := decodeBody(w, r, maxConnectionTokenBytes, bodyTooLarge, &q); err != nil {
		return err
	}
	if err := connection.CheckConnectionTokenRequest(q); err != nil {
		return refuse(http.StatusBadRequest, codeInvalidRequest, "%v", err)
	}
	notAllowed := refuse(http.StatusForbidden, connection.CodeConnectionNotAllowed,
		"the workspace may not use the connection")

	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.authenticate(r)
	if err != nil {
		return err
	}
	// The Bot is named by its declaration identifier, and is known by the GRN its declaration's change carries
	// (DECL-19), which the principal must be (CTOK-3).
	grn := "grn:" + org + "/iam/bot/" + q.Bot
	if d, ok := s.declarations[q.Bot]; ok && d.grn != "" {
		grn = d.grn
	}
	if !s.places(c.grn, grn) || q.Principal != grn {
		return notAllowed
	}
	held, ok := s.connections[q.Connection]
	switch {
	case !ok:
		return refuse(http.StatusNotFound, connection.CodeConnectionNotFound, "no connection of the name")
	case !held.allowAll && !slices.Contains(held.allowed, q.Bot):
		return notAllowed
	case held.status != connectionConnected:
		return refuse(http.StatusConflict, connection.CodeConnectionUnusable, "the connection must be connected again")
	}
	// The token is bound where the request carries a key and the connection's token is one a server binds
	// (CTOK-7); the comment goes with a bound token alone, as the fixture's file names it.
	answer := held.token
	if q.ProofKey == nil {
		answer.TokenType, answer.UserAgentComment = "", ""
	}
	writeJSON(w, http.StatusOK, answer)
	return nil
}
