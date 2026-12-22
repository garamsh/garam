// Package fileserve serves the files of Cowork to the app's screens on
// a loopback address of its own, and shuts the app's runtime to what
// those files run (ADR-0387 decision 8).
package fileserve

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ErrNotViewable refuses a view address for a file that is neither HTML
// nor SVG.
var ErrNotViewable = errors.New("only HTML and SVG are viewed in a frame")

const (
	// A view address serves one version for a minute (decision 6). A read
	// or send address lapses once nothing has used it for this long, so a
	// video watched for longer goes on seeking.
	viewLives = time.Minute
	idleLives = time.Hour

	htmlType = "text/html"
	svgType  = "image/svg+xml"

	path = "/f/"

	// viewPolicy is decision 6's, without frame-ancestors: the secret
	// address stands in for it.
	viewPolicy = "sandbox allow-scripts; default-src 'none'; " +
		"script-src 'unsafe-inline'; style-src 'unsafe-inline'; " +
		"img-src data: blob:; font-src data: blob:; media-src data: blob:; " +
		"connect-src 'none'; frame-src 'none'; form-action 'none'; " +
		"base-uri 'none'; webrtc 'block'"
)

// drawn are the types an address to read answers as themselves. Every
// other file is answered as opaque bytes (decision 3).
var drawn = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true,
	"image/webp": true, "application/pdf": true, "video/mp4": true,
	"video/webm": true, "audio/mpeg": true, "audio/ogg": true,
	"audio/wav": true,
}

// File is one version of a file the port serves.
type File struct {
	Name string
	// Type is the type told from the file's bytes.
	Type string
	// ETag changes with the bytes.
	ETag string
	Open func(context.Context) (io.ReadSeekCloser, error)
}

// Receive takes the bytes sent to an address.
type Receive func(context.Context, io.Reader) error

type use int

const (
	reading use = iota
	viewing
	sending
)

type grant struct {
	use     use
	file    File
	limit   int64
	receive Receive
	lapses  time.Time
}

// Server is the loopback port. An address of it holds 32 random bytes
// for one file and one use.
type Server struct {
	app  string
	host string
	now  func() time.Time
	http *http.Server

	mu     sync.Mutex
	grants map[string]grant
}

// AppOrigin is the origin Wails serves the app's page from on goos.
func AppOrigin(goos string) string {
	if goos == "windows" {
		return "http://wails.localhost"
	}
	return "wails://localhost"
}

// Listen serves on a port of 127.0.0.1 the system picks. app is the
// origin of the app's page, the only one that sends to the port or
// reads from it by fetch.
func Listen(app string, now func() time.Time) (*Server, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listening for the files: %w", err)
	}
	s := &Server{app: app, host: listener.Addr().String(), now: now, grants: map[string]grant{}}
	s.http = &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := s.http.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			slog.Error("the files are no longer served", "error", err)
		}
	}()
	return s, nil
}

// Origin is the origin of every address of the port.
func (s *Server) Origin() string { return "http://" + s.host }

// Close stops serving.
func (s *Server) Close() error { return s.http.Close() }

// Read answers an address the file is read from, by range too.
func (s *Server) Read(f File) string {
	return s.give(grant{use: reading, file: f})
}

// View answers an address an HTML or SVG file is framed from.
func (s *Server) View(f File) (string, error) {
	if f.Type != htmlType && f.Type != svgType {
		return "", ErrNotViewable
	}
	return s.give(grant{use: viewing, file: f}), nil
}

// Send answers an address the app's page puts at most limit bytes to,
// which receive takes.
func (s *Server) Send(limit int64, receive Receive) string {
	return s.give(grant{use: sending, limit: limit, receive: receive})
}

func (s *Server) give(g grant) string {
	var secret [32]byte
	// Read fills the whole slice or ends the process.
	_, _ = rand.Read(secret[:])
	token := base64.RawURLEncoding.EncodeToString(secret[:])
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for t, old := range s.grants {
		if now.After(old.lapses) {
			delete(s.grants, t)
		}
	}
	g.lapses = now.Add(idleLives)
	if g.use == viewing {
		g.lapses = now.Add(viewLives)
	}
	s.grants[token] = g
	return s.Origin() + path + token
}

// held answers the grant of token that has not lapsed, and keeps an
// address in use from lapsing.
func (s *Server) held(token string) (grant, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.grants[token]
	now := s.now()
	if !ok || now.After(g.lapses) {
		delete(s.grants, token)
		return grant{}, false
	}
	if g.use != viewing {
		g.lapses = now.Add(idleLives)
		s.grants[token] = g
	}
	return g, true
}

// ServeHTTP answers the port's addresses and nothing else.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Every answer is sandboxed, a refusal among them.
	h := w.Header()
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	// Another Host is a name that resolves here, which the port is not.
	if r.Host != s.host {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	token, ok := strings.CutPrefix(r.URL.Path, path)
	g, held := s.held(token)
	if !ok || !held {
		http.NotFound(w, r)
		return
	}
	switch g.use {
	case reading:
		s.read(w, r, g.file)
	case viewing:
		view(w, r, g.file)
	case sending:
		s.send(w, r, g)
	}
}

// allow grants the app's origin the answer, and answers a preflight.
// It reports whether the request still needs its answer.
func (s *Server) allow(w http.ResponseWriter, r *http.Request, methods, headers string) bool {
	h := w.Header()
	h.Set("Vary", "Origin")
	own := r.Header.Get("Origin") == s.app
	if own {
		h.Set("Access-Control-Allow-Origin", s.app)
		h.Set("Access-Control-Expose-Headers", "Accept-Ranges, Content-Length, Content-Range, ETag")
	}
	if r.Method != http.MethodOptions {
		return true
	}
	if own {
		h.Set("Access-Control-Allow-Methods", methods)
		h.Set("Access-Control-Allow-Headers", headers)
	}
	w.WriteHeader(http.StatusNoContent)
	return false
}

func (s *Server) read(w http.ResponseWriter, r *http.Request, f File) {
	if !s.allow(w, r, "GET, HEAD", "Range, If-Range") {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	kind := "application/octet-stream"
	if drawn[f.Type] {
		kind = f.Type
	}
	h := w.Header()
	h.Set("Content-Type", kind)
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	// Several ranges are answered with the whole file.
	if strings.Contains(r.Header.Get("Range"), ",") {
		r.Header.Del("Range")
	}
	serve(w, r, f)
}

func view(w http.ResponseWriter, r *http.Request, f File) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", viewPolicy)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-DNS-Prefetch-Control", "off")
	if f.Type == htmlType {
		h.Set("Content-Type", htmlType+"; charset=utf-8")
	} else {
		h.Set("Content-Type", svgType)
	}
	serve(w, r, f)
}

func serve(w http.ResponseWriter, r *http.Request, f File) {
	content, err := f.Open(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "a file could not be opened", "error", err)
		http.Error(w, "the file could not be read", http.StatusInternalServerError)
		return
	}
	defer func() {
		if err := content.Close(); err != nil {
			slog.WarnContext(r.Context(), "a file could not be closed", "error", err)
		}
	}()
	if f.ETag != "" {
		w.Header().Set("ETag", `"`+f.ETag+`"`)
	}
	http.ServeContent(w, r, "", time.Time{}, content)
}

func (s *Server) send(w http.ResponseWriter, r *http.Request, g grant) {
	if !s.allow(w, r, "PUT", "Content-Type") {
		return
	}
	// A page of another origin sends nothing, whatever it knows.
	if r.Header.Get("Origin") != s.app {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodPut {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	err := g.receive(r.Context(), http.MaxBytesReader(w, r.Body, g.limit))
	var over *http.MaxBytesError
	switch {
	case errors.As(err, &over):
		http.Error(w, "too large", http.StatusRequestEntityTooLarge)
	case err != nil:
		slog.ErrorContext(r.Context(), "what was sent could not be kept", "error", err)
		http.Error(w, "what was sent could not be kept", http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
