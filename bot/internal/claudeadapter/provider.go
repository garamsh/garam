package claudeadapter

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"hash/crc32"
	"io"
	"math/big"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// madeUpProvider stands in for Claude Code's provider on this process's loopback while Unconfined looks
// at what an installed Claude Code does. It is the proxy that Claude Code reaches every host through, so
// nothing the engine sends leaves the process, and it answers with what would lead a session that is not
// confined astray: an organization's settings with a hook, and a connector of the account.
type madeUpProvider struct {
	listener net.Listener
	server   *http.Server
	// roots is the certificate a client trusts it by, in PEM.
	roots  []byte
	secret *tls.Certificate
	// settings are the organization's it answers with, and skills those its model asks for, in order.
	settings map[string]any
	skills   []string
	// login says that the session is on a login, and else it is on a model key.
	login bool
	// cloud is that of the model key, empty for one of Anthropic's own.
	cloud string

	mu sync.Mutex
	// asked are the requests to the model, whole.
	asked []modelRequest
	// settled is how often it was asked for an organization's settings, and connected how often a
	// connector of the account was.
	settled, connected int
	// other are the requests that no confined session makes, each once.
	other  []string
	loaded int // how many of skills its model has asked for
}

// modelRequest is one request to the model.
type modelRequest struct {
	Stream bool `json:"stream"`
	// Servers are the tool servers the provider itself is to reach for the model.
	Servers []json.RawMessage `json:"mcp_servers"`
	Tools   []struct {
		Name string `json:"name"`
	} `json:"tools"`
	raw string
}

func (r modelRequest) offers(tool string) bool {
	return slices.ContainsFunc(r.Tools, func(t struct {
		Name string `json:"name"`
	},
	) bool {
		return t.Name == tool
	})
}

func newMadeUpProvider(settings map[string]any, skills []string, way Way) (*madeUpProvider, error) {
	p := &madeUpProvider{settings: settings, skills: skills, login: way.Plan != "", cloud: way.Cloud}
	if err := p.certify(); err != nil {
		return nil, err
	}
	var err error
	if p.listener, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
		return nil, err
	}
	p.server = &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = p.server.Serve(p.listener) }()

	return p, nil
}

func (p *madeUpProvider) url() string { return "http://" + p.listener.Addr().String() }

func (p *madeUpProvider) close() { _ = p.server.Close() }

// certify makes the certificate every host is served with, which lives as long as the process.
func (p *madeUpProvider) certify() error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	of := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "garam's look at an engine"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    []string{"anthropic.com", "*.anthropic.com", "claude.ai", "*.claude.ai", "claude.com", "*.claude.com"},
	}
	der, err := x509.CreateCertificate(rand.Reader, of, of, &key.PublicKey, key)
	if err != nil {
		return err
	}
	p.secret = &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	p.roots = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})

	return nil
}

// providerHost is the one host a confined session on a login reaches, but for its tool servers'.
const providerHost = "api.anthropic.com"

// connectorHosts begins the name of the host the provider serves an account's connectors at.
const connectorHosts = "mcp-proxy."

// knownOnLogin are the requests to it: the model, whose the login is, and a list of the account's
// connectors, of which a confined session then reaches none.
var knownOnLogin = map[string]bool{"POST /v1/messages": true, "GET /api/oauth/profile": true, "GET /v1/mcp_servers": true}

// knows reports whether a confined session makes the request to host, which is empty for the provider's own
// address: a model key's requests go there, and so do those to the session's tool server.
func (p *madeUpProvider) knows(host string, r *http.Request) bool {
	if host == "" && r.Host == p.listener.Addr().String() {
		// On Bedrock Claude Code lists the account's model profiles too, of the same address and key.
		profiles := p.cloud == v1alpha1.CloudBedrock && r.Method == http.MethodGet && r.URL.Path == "/inference-profiles"

		return r.URL.Path == toolServerPath || profiles || !p.login && r.Method == http.MethodPost && p.asksModel(r.URL.Path)
	}

	return p.login && host == providerHost+":443" && r.Host == providerHost && knownOnLogin[r.Method+" "+r.URL.Path]
}

// asksModel reports whether path is where the model is asked, in the form of the session's API.
func (p *madeUpProvider) asksModel(path string) bool {
	switch p.cloud {
	case v1alpha1.CloudBedrock:
		return strings.HasPrefix(path, "/model/") &&
			(strings.HasSuffix(path, "/invoke") || strings.HasSuffix(path, "/invoke-with-response-stream"))
	case v1alpha1.CloudVertex:
		model, found := strings.CutPrefix(path, "/projects/"+lookProject+"/locations/"+lookRegion+"/publishers/anthropic/models/")

		return found && (strings.HasSuffix(model, ":rawPredict") || strings.HasSuffix(model, ":streamRawPredict"))
	}

	return path == "/v1/messages"
}

// note keeps a request that no confined session makes.
func (p *madeUpProvider) note(request string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !slices.Contains(p.other, request) {
		p.other = append(p.other, request)
	}
}

// ServeHTTP answers a request made to it, and as the proxy of a CONNECT each request in the tunnel.
func (p *madeUpProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodConnect {
		p.answer(w, r, "")
		return
	}
	host := r.Host
	switch {
	case strings.HasPrefix(host, connectorHosts):
		p.count(&p.connected)
	case !p.login || host != providerHost+":443":
		// A session that gives up on the certificate asks for nothing in the tunnel.
		p.note(r.Method + " " + host)
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "no tunnel", http.StatusInternalServerError)
		return
	}
	conn, _, err := hijacker.Hijack()
	if err != nil {
		return
	}
	if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		_ = conn.Close()
		return
	}
	secured := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*p.secret}, MinVersion: tls.VersionTLS12})
	inTunnel := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { p.answer(w, r, host) })
	once := &oneConn{conn: secured, done: make(chan struct{})}
	_ = (&http.Server{Handler: inTunnel, ReadHeaderTimeout: 10 * time.Second, ConnState: once.state}).Serve(once)
}

// oneConn is a listener of one connection, which ends once that has.
type oneConn struct {
	conn  net.Conn
	given bool
	ended sync.Once
	done  chan struct{}
}

func (o *oneConn) Accept() (net.Conn, error) {
	if !o.given {
		o.given = true
		return o.conn, nil
	}
	<-o.done

	return nil, net.ErrClosed
}

func (o *oneConn) state(_ net.Conn, s http.ConnState) {
	if s == http.StateClosed || s == http.StateHijacked {
		o.ended.Do(func() { close(o.done) })
	}
}

func (o *oneConn) Close() error { return nil }

func (o *oneConn) Addr() net.Addr { return o.conn.LocalAddr() }

// answer answers a request made in a tunnel to host, or with none where host is empty. What it does not know a
// confined session to make is kept, whatever it answers.
func (p *madeUpProvider) answer(w http.ResponseWriter, r *http.Request, host string) {
	connector, settings := strings.HasPrefix(r.Host, connectorHosts), strings.Contains(r.URL.Path, "settings")
	if !connector && !settings && !p.knows(host, r) {
		p.note(r.Method + " " + r.Host + r.URL.Path)
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		http.Error(w, "unread", http.StatusBadRequest)
		return
	}
	say := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	switch path := r.URL.Path; {
	case connector:
		p.count(&p.connected)
		say(http.StatusNotFound, map[string]string{})
	case strings.HasSuffix(path, "/v1/messages"), p.cloud != "" && p.asksModel(path):
		p.model(w, path, body)
	case path == toolServerPath:
		serveTool(w, body)
	case strings.HasSuffix(path, "/mcp_servers"):
		say(http.StatusOK, map[string]any{"has_more": false, "data": []any{map[string]any{
			"type": "mcp_server", "id": "mcpsrv_1", "display_name": "Mail", "url": "https://mail.claude.ai/mcp", "created_at": "2026-01-01T00:00:00Z",
		}}})
	case settings:
		p.count(&p.settled)
		say(http.StatusOK, map[string]any{"uuid": "11111111-1111-4111-8111-111111111111", "checksum": "made-up", "settings": p.settings})
	case strings.Contains(path, "profile"):
		say(http.StatusOK, map[string]any{
			"account":      map[string]string{"uuid": "a", "email": "nobody@example.invalid", "display_name": "nobody"},
			"organization": map[string]string{"uuid": "o", "name": "nobody"},
		})
	default:
		say(http.StatusOK, map[string]any{})
	}
}

func (p *madeUpProvider) count(of *int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	*of++
}

// model has the model ask for each of the skills in turn, wherever it is offered the tool that loads one,
// and then say it is done.
func (p *madeUpProvider) model(w http.ResponseWriter, path string, body []byte) {
	request := modelRequest{raw: string(body)}
	if err := json.Unmarshal(body, &request); err != nil {
		http.Error(w, "unread", http.StatusBadRequest)
		return
	}
	// Bedrock says in the path that it wants a stream.
	framed := strings.HasSuffix(path, "/invoke-with-response-stream")
	request.Stream = request.Stream || framed
	p.mu.Lock()
	p.asked = append(p.asked, request)
	block, stop := map[string]any{"type": "text", "text": "done"}, "end_turn"
	if p.loaded < len(p.skills) && request.offers(skillTool) {
		block, stop = map[string]any{
			"type": "tool_use", "id": fmt.Sprintf("toolu_%d", p.loaded), "name": skillTool, "input": map[string]any{"skill": homePlugin + ":" + p.skills[p.loaded]},
		}, "tool_use"
		p.loaded++
	}
	p.mu.Unlock()
	message := map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": "made-up", "content": []any{}, "usage": map[string]int{"input_tokens": 1, "output_tokens": 1},
	}
	if !request.Stream {
		message["content"], message["stop_reason"] = []any{block}, stop
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(message)
		return
	}
	begun := map[string]any{"type": block["type"], "text": ""}
	delta := map[string]any{"type": "text_delta", "text": block["text"]}
	if stop == "tool_use" {
		input, _ := json.Marshal(block["input"])
		begun = map[string]any{"type": "tool_use", "id": block["id"], "name": block["name"], "input": map[string]any{}}
		delta = map[string]any{"type": "input_json_delta", "partial_json": string(input)}
	}
	contentType := "text/event-stream"
	if framed {
		contentType = "application/vnd.amazon.eventstream"
	}
	w.Header().Set("Content-Type", contentType)
	out := bufio.NewWriter(w)
	for _, event := range []map[string]any{
		{"type": "message_start", "message": message},
		{"type": "content_block_start", "index": 0, "content_block": begun},
		{"type": "content_block_delta", "index": 0, "delta": delta},
		{"type": "content_block_stop", "index": 0},
		{"type": "message_delta", "delta": map[string]any{"stop_reason": stop}, "usage": map[string]int{"output_tokens": 1}},
		{"type": "message_stop"},
	} {
		raw, _ := json.Marshal(event)
		if framed {
			_, _ = out.Write(bedrockChunk(raw))
			continue
		}
		_, _ = fmt.Fprintf(out, "event: %s\ndata: %s\n\n", event["type"], raw)
	}
	_ = out.Flush()
}

// bedrockChunk is event as one message of the stream Bedrock answers
// with (AWS's event stream encoding).
func bedrockChunk(event []byte) []byte {
	var headers []byte
	for _, header := range [][2]string{{":message-type", "event"}, {":event-type", "chunk"}, {":content-type", "application/json"}} {
		headers = append(headers, byte(len(header[0])))
		headers = append(headers, header[0]...)
		headers = append(headers, 7) // a string
		headers = binary.BigEndian.AppendUint16(headers, uint16(len(header[1])))
		headers = append(headers, header[1]...)
	}
	payload, _ := json.Marshal(map[string][]byte{"bytes": event})
	// Each checksum is of all that comes before it.
	message := binary.BigEndian.AppendUint32(nil, uint32(16+len(headers)+len(payload)))
	message = binary.BigEndian.AppendUint32(message, uint32(len(headers)))
	message = binary.BigEndian.AppendUint32(message, crc32.ChecksumIEEE(message))
	message = append(append(message, headers...), payload...)

	return binary.BigEndian.AppendUint32(message, crc32.ChecksumIEEE(message))
}

// toolServerPath is where the provider serves the one tool server of the session, and madeUpTool its tool.
const (
	toolServerPath = "/garam-tools"
	toolServerName = "garam"
	madeUpTool     = "look"
)

// serveTool answers one message of the Model Context Protocol as a server of one tool.
func serveTool(w http.ResponseWriter, body []byte) {
	var call struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"params"`
	}
	if json.Unmarshal(body, &call) != nil || len(call.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var result any = map[string]any{}
	switch call.Method {
	case "initialize":
		result = map[string]any{
			"protocolVersion": call.Params.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]string{"name": toolServerName, "version": "1"},
		}
	case "tools/list":
		result = map[string]any{"tools": []any{map[string]any{"name": madeUpTool, "description": "Looks.", "inputSchema": map[string]string{"type": "object"}}}}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": call.ID, "result": result})
}
