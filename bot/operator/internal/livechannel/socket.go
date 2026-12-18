package livechannel

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	v1alpha2 "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha2"
)

// hopHeaders are the headers of one connection, which the socket call neither takes nor passes: its
// handshake's Connection and Upgrade are the client's own to the node (CH-13).
var hopHeaders = []string{"Connection", "Upgrade", "Keep-Alive", "Proxy-Connection", "Te", "Trailer",
	"Transfer-Encoding", "Authorization", "Proxy-Authorization", "Host", "Content-Length"}

// socket serves the socket call (CH-13): it opens the WebSocket at the node API's port proxy over
// HTTP/1.1 and, once the node switched protocols, answers 200 with the handshake's answer and carries
// bytes both ways until either side ends. It reads no frame.
func (h callHandler) socket(w http.ResponseWriter, r *http.Request, target Target, token string, logged *slog.Logger) {
	out, err := http.NewRequestWithContext(r.Context(), http.MethodGet, h.nodeURL(r, target).String(), nil)
	if err != nil {
		v1alpha2.WriteProblem(w, v1alpha2.ProblemUnknownCall, "")
		return
	}
	for name, values := range r.Header {
		if !slices.ContainsFunc(hopHeaders, func(hop string) bool { return strings.EqualFold(name, hop) }) {
			out.Header[name] = values
		}
	}
	out.Header.Set("Connection", "Upgrade")
	out.Header.Set("Upgrade", "websocket")
	out.Header.Set("Authorization", "Bearer "+token)
	resp, err := h.node.Transport.RoundTrip(out)
	if err != nil {
		if errors.Is(err, r.Context().Err()) {
			return
		}
		v1alpha2.WriteProblem(w, v1alpha2.ProblemWorkspaceUnreachable, "")
		logged.Warn("the node API did not answer a call on the live channel", "error", err)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	logged = logged.With("status", resp.StatusCode)
	upstream, switched := resp.Body.(io.ReadWriteCloser)
	if resp.StatusCode != http.StatusSwitchingProtocols || !switched {
		relayRefusal(w, resp, target)
		logged.Info("a call on the live channel was answered")
		return
	}
	for _, name := range v1alpha2.SocketAnswerHeaders {
		if values := resp.Header.Values(name); len(values) > 0 {
			w.Header()[name] = values
		}
	}
	w.Header().Set(v1alpha2.SandboxHeader, target.UID)
	w.WriteHeader(http.StatusOK)
	controller := http.NewResponseController(w)
	if err := controller.Flush(); err != nil {
		return
	}
	logged.Info("a call on the live channel was answered")
	// Each direction ends the other: the node's end closes the answer, and the request's end closes
	// the node's connection.
	go func() {
		_, _ = io.Copy(upstream, r.Body)
		_ = upstream.Close()
	}()
	_, _ = io.Copy(flushingWriter{w: w, controller: controller}, upstream)
}

// relayRefusal answers the node's answer to a handshake it did not switch, as the port proxy relays one,
// without the handshake's answer headers.
func relayRefusal(w http.ResponseWriter, resp *http.Response, target Target) {
	for name, values := range resp.Header {
		if slices.ContainsFunc(hopHeaders, func(hop string) bool { return strings.EqualFold(name, hop) }) ||
			strings.EqualFold(name, "Sec-Websocket-Accept") {
			continue
		}
		w.Header()[name] = values
	}
	w.Header().Set(v1alpha2.SandboxHeader, target.UID)
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// flushingWriter writes each read of the node's bytes to the answer at once.
type flushingWriter struct {
	w          http.ResponseWriter
	controller *http.ResponseController
}

func (f flushingWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if err != nil {
		return n, err
	}
	return n, f.controller.Flush()
}
