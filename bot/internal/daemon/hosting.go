package daemon

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"golang.org/x/time/rate"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

// HostingAudience is the audience a place credential names for interface 9's server.
const HostingAudience = hosting.ClusterAudience

// The limit of a host instance (LIMIT-1): a burst, and the time it takes to give back one call. Each
// Bot assigned to the instance has one of its own, so the instance's room grows with its Bots, and the
// instance's requests about no assigned Bot share one more.
const (
	HostingBurst = 60
	HostingEvery = 200 * time.Millisecond
)

const (
	// maxReportBytes bounds a report's body: a message of 1 KiB and the members around it.
	maxReportBytes = 4 << 10
	// maxTaskBytes bounds a task's body: its links, their titles and the summary.
	maxTaskBytes = 64 << 10
	// maxProofBytes bounds a DPoP proof.
	maxProofBytes = 4 << 10
)

// ErrNotAHost is a workload instance that runs and hosts no Bot (HOST-1).
var ErrNotAHost = errors.New("no host of Bots")

// HostingPlaces is what interface 9's server asks of the places it serves.
type HostingPlaces interface {
	// Trust is the issuer of the place's credentials and the keys they verify with (CRED-1, CRED-4).
	Trust() (issuer string, keys jose.JSONWebKeySet)
	// Resolve answers the running host instance a credential's subject names. It refuses one that does
	// not run with ErrNoHost, and one that is no host with ErrNotAHost.
	Resolve(subject string) (HostingSession, error)
}

// HostingSession is one running host instance.
type HostingSession struct {
	// Pin names the process whose key is pinned (PIN-1).
	Pin string
	// Instance is the host child's instance as Place knows it.
	Instance string
	Place    Service
}

// HostChild is the places of one daemon: its own, whose one host is the host child (CRED-4).
func HostChild(svc Service) HostingPlaces { return hostChild{svc} }

type hostChild struct{ svc Service }

func (h hostChild) Trust() (string, jose.JSONWebKeySet) {
	return v1alpha1.IssuerPrefix + h.svc.Place().ID, h.svc.JWKS()
}

func (h hostChild) Resolve(subject string) (HostingSession, error) {
	host := h.svc.Place().Host
	if host.State != v1alpha1.HostRunning || host.Instance != subject {
		return HostingSession{}, ErrNoHost
	}
	return HostingSession{Pin: subject, Instance: subject, Place: h.svc}, nil
}

// HostingOptions configure interface 9's server.
type HostingOptions struct {
	Places HostingPlaces
	// Origin is the URL the server is reached at, which a proof's htu names (PROOF-1).
	Origin string
	// Logger receives each call; slog.Default() where nil.
	Logger *slog.Logger
	// Now is the clock; time.Now where nil.
	Now func() time.Time
	// Attachments puts a message's files in its Bot's workspace (FILES-1). Nil, a message with files
	// is refused no_home.
	Attachments Attachments
	// Turns keeps a Bot's tasks from GitHub, or that they reached it (MSG-20). Nil keeps neither.
	Turns Turns
}

// hostingServer answers interface 9.
type hostingServer struct {
	places HostingPlaces
	log    *slog.Logger
	now    func() time.Time
	auth   *placeAuth
	files  Attachments
	turns  Turns
}

// NewHostingHandler serves interface 9. A credential issued before this call is refused (CRED-2).
func NewHostingHandler(opts HostingOptions) (http.Handler, error) {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	auth, err := newPlaceAuth(opts.Origin, HostingAudience, opts.Places.Trust, rate.Every(HostingEvery), HostingBurst, opts.Now)
	if err != nil {
		return nil, err
	}
	s := &hostingServer{places: opts.Places, log: opts.Logger, now: opts.Now, auth: auth, files: opts.Attachments, turns: opts.Turns}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+hosting.AssignmentPath, s.authenticated(s.assignment))
	mux.HandleFunc("PUT "+hosting.BotsPath+"{name}"+hosting.AvailabilitySuffix, s.authenticated(s.report))
	mux.HandleFunc("PUT "+hosting.BotsPath+"{name}"+hosting.TasksSegment+"{task}", s.authenticated(s.task))
	mux.HandleFunc("PUT "+hosting.BotsPath+"{name}"+hosting.TasksSegment+"{task}"+hosting.ItemsSegment+"{item}",
		s.authenticated(s.item))
	mux.HandleFunc("PUT "+hosting.BotsPath+"{name}"+hosting.TasksSegment+"{task}"+hosting.UsageSuffix,
		s.authenticated(s.usage))
	mux.HandleFunc("PUT "+hosting.BotsPath+"{name}"+hosting.TasksSegment+"{task}"+hosting.StepsSuffix,
		s.authenticated(s.steps))
	mux.HandleFunc("GET "+hosting.BotsPath+"{name}"+hosting.MessagesSegment+"{message}"+hosting.EnvironmentSuffix,
		s.authenticated(s.environment))
	mux.HandleFunc("PUT "+hosting.BotsPath+"{name}"+hosting.MessagesSegment+"{message}"+hosting.FilesSuffix,
		s.authenticated(s.messageFiles))
	mux.HandleFunc("PUT "+hosting.BotsPath+"{name}"+hosting.MessagesSegment+"{message}"+hosting.SuggestionSuffix,
		s.authenticated(s.suggestion))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		refuseHost(w, http.StatusNotFound, hosting.CodeNotFound, "no such call")
	})
	return s.recovering(mux), nil
}

// recovering answers a handler's panic with 503 temporarily_unavailable where nothing is answered yet
// (T-3).
func (s *hostingServer) recovering(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &recorder{ResponseWriter: w}
		defer func() {
			v := recover()
			switch {
			case v == nil:
			case v == http.ErrAbortHandler:
				panic(v)
			case rec.status != 0:
				s.log.Error("the hosting server failed while it answered", "panic", fmt.Sprint(v), "stack", string(debug.Stack()))
				panic(http.ErrAbortHandler)
			default:
				s.log.Error("the hosting server failed", "panic", fmt.Sprint(v), "stack", string(debug.Stack()))
				refuseHost(rec, http.StatusServiceUnavailable, hosting.CodeTemporarilyUnavailable, "the server failed")
			}
		}()
		next.ServeHTTP(rec, r)
	})
}

// authenticated runs next for a request whose credential, proof and key hold, from a host instance
// (CRED-2, LIMIT-1, HOST-1, PROOF-1, PIN-1).
func (s *hostingServer) authenticated(next func(http.ResponseWriter, *http.Request, HostingSession)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rec := &recorder{ResponseWriter: w}
		var instance string
		// SEC-1: the instance, the call and its outcome, and nothing more.
		defer func() {
			s.log.Debug("hosting request", "instance", instance, "route", r.Pattern, "status", rec.status)
		}()
		w = rec
		credential, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !bearer {
			credential = ""
		}
		subject, err := s.auth.verify(credential)
		if err != nil {
			challenge(w, hosting.CodeInvalidCredential, "the place's credential does not hold")
			return
		}
		if !s.auth.limiter(s.limitKey(subject, r.PathValue("name"))).AllowN(s.now(), 1) {
			w.Header().Set(hosting.HeaderRetryAfter, "1")
			refuseHost(w, http.StatusTooManyRequests, hosting.CodeTemporarilyUnavailable, "the request limit")
			return
		}
		instance = subject
		session, err := s.places.Resolve(subject)
		switch {
		case errors.Is(err, ErrNotAHost):
			refuseHost(w, http.StatusForbidden, hosting.CodeUnknownHost, "the instance is no host of Bots")
			return
		case err != nil:
			challenge(w, hosting.CodeInvalidCredential, "the credential's instance does not run")
			return
		}
		thumbprint, err := s.auth.proofKey(r, credential)
		if err != nil {
			challenge(w, hosting.CodeInvalidDPoPProof, err.Error())
			return
		}
		if !s.auth.pin(session.Pin, thumbprint) {
			challenge(w, hosting.CodeInvalidKey, "another key is pinned to the instance")
			return
		}
		next(w, r, session)
	}
}

// limitKey names the limit a request about the Bot name takes from: the Bot's own where it is assigned
// to the instance, and otherwise the instance's, so a made-up name makes no limit.
func (s *hostingServer) limitKey(subject, name string) string {
	if name == "" {
		return subject
	}
	session, err := s.places.Resolve(subject)
	if err != nil || !assignedTo(session, name) {
		return subject
	}
	return subject + "/" + name
}

// assignment answers at once where the cursor asked after is not the current one, and otherwise holds
// the request up to its wait, answering on a change (ASSIGN-1, ASSIGN-2).
func (s *hostingServer) assignment(w http.ResponseWriter, r *http.Request, session HostingSession) {
	if !noBody(w, r) {
		return
	}
	query := r.URL.Query()
	wait := hosting.DefaultWait
	for name, values := range query {
		switch {
		case len(values) != 1:
			refuseHost(w, http.StatusBadRequest, hosting.CodeInvalid, "a query parameter is given more than once")
			return
		case name == hosting.QueryAfter:
		case name == hosting.QueryWait:
			seconds, err := strconv.Atoi(values[0])
			if err != nil || seconds < 0 || seconds > int(hosting.MaxWait/time.Second) {
				refuseHost(w, http.StatusBadRequest, hosting.CodeInvalid, "wait is not a whole number of seconds from 0 to 50")
				return
			}
			wait = time.Duration(seconds) * time.Second
		default:
			refuseHost(w, http.StatusBadRequest, hosting.CodeInvalid, "no such query parameter: "+name)
			return
		}
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	answered, changed := session.Place.Assignment()
	for query.Has(hosting.QueryAfter) && query.Get(hosting.QueryAfter) == answered.Cursor {
		select {
		case <-changed:
			answered, changed = session.Place.Assignment()
			continue
		case <-timer.C:
		case <-r.Context().Done():
			return
		}
		break
	}
	answer(w, http.StatusOK, answered)
}

// report takes one Bot's report (REP-1).
func (s *hostingServer) report(w http.ResponseWriter, r *http.Request, session HostingSession) {
	name := r.PathValue("name")
	var body hosting.Report
	if !assignedBody(w, r, session, name, maxReportBytes, &body, func() error { return hosting.CheckReport(body) }) {
		return
	}
	taken(w, session.Place.ReportAvailability(session.Instance, name, body))
}

// task takes one report of a Bot's task (TASK-1).
func (s *hostingServer) task(w http.ResponseWriter, r *http.Request, session HostingSession) {
	name, id := r.PathValue("name"), r.PathValue("task")
	var body hosting.Task
	if !assignedBody(w, r, session, name, maxTaskBytes, &body, func() error { return hosting.CheckTask(id, body) }) {
		return
	}
	err := session.Place.ReportTask(session.Instance, name, id, body)
	if err == nil && s.turns != nil && body.Outcome != "" && body.Message != "" {
		if ended := s.turns.End(r.Context(), session.Place, name, body.Message); ended != nil {
			s.log.Warn("an ended task's turn is not closed", "bot", name, "message", body.Message, "error", ended)
		}
	}
	taken(w, err)
}

// item takes one report of an item of a Bot's task (ITEM-1).
func (s *hostingServer) item(w http.ResponseWriter, r *http.Request, session HostingSession) {
	name, task, id := r.PathValue("name"), r.PathValue("task"), r.PathValue("item")
	var body hosting.Item
	if !assignedBody(w, r, session, name, maxTaskBytes, &body, func() error { return hosting.CheckItem(task, id, body) }) {
		return
	}
	taken(w, session.Place.ReportItem(session.Instance, name, task, id, body))
}

// usage takes what the harness of a Bot's task said of its account's usage limits (USAGE-1).
func (s *hostingServer) usage(w http.ResponseWriter, r *http.Request, session HostingSession) {
	name, task := r.PathValue("name"), r.PathValue("task")
	var body hosting.Usage
	if !assignedBody(w, r, session, name, maxTaskBytes, &body, func() error { return hosting.CheckUsage(task, body) }) {
		return
	}
	taken(w, session.Place.ReportUsage(session.Instance, name, task, body))
}

// steps takes what a task's steps became and answers whether somebody reads them (STEPS-1, STEPS-3).
// Nothing of a step reaches a log line or a refusal.
func (s *hostingServer) steps(w http.ResponseWriter, r *http.Request, session HostingSession) {
	name, task := r.PathValue("name"), r.PathValue("task")
	var body hosting.StepsReport
	if !assignedBody(w, r, session, name, hosting.MaxStepsBody, &body, func() error { return hosting.CheckSteps(task, body) }) {
		return
	}
	watched, err := session.Place.ReportSteps(session.Instance, name, task, body)
	if err != nil {
		taken(w, err)
		return
	}
	answer(w, http.StatusOK, hosting.StepsAnswer{Watched: watched})
}

// suggestion takes what an assigned Bot's harness suggests the person says after one of its messages
// (SUGGEST-1).
func (s *hostingServer) suggestion(w http.ResponseWriter, r *http.Request, session HostingSession) {
	name, message := r.PathValue("name"), r.PathValue("message")
	var body hosting.Suggestion
	if !assignedBody(w, r, session, name, maxTaskBytes, &body, func() error { return hosting.CheckSuggestion(message, body) }) {
		return
	}
	taken(w, session.Place.TakeSuggestion(session.Instance, name, message, body))
}

// environment answers the variables the place holds for one message of an assigned Bot, {} where it
// holds none (ENV-1). Nothing of them reaches a log line or a refusal (ENV-2).
func (s *hostingServer) environment(w http.ResponseWriter, r *http.Request, session HostingSession) {
	if !noBody(w, r) {
		return
	}
	if len(r.URL.Query()) > 0 {
		refuseHost(w, http.StatusBadRequest, hosting.CodeInvalid, "the call takes no query parameter")
		return
	}
	name, message := r.PathValue("name"), r.PathValue("message")
	if !assignedTo(session, name) {
		refuseHost(w, http.StatusForbidden, hosting.CodeUnknownBot, "the place assigned the instance no such bot")
		return
	}
	if !hosting.ValidMessageID(message) {
		refuseHost(w, http.StatusBadRequest, hosting.CodeInvalid, "the message's identifier is not of MSG-1's form")
		return
	}
	// The last call before the message's task starts, so the login is looked at here. A message whose
	// task ended is refused whatever the login is, since it never starts again.
	env, err := session.Place.MessageEnvironment(name, message)
	if err == nil && s.turns != nil {
		if err = s.turns.Begin(r.Context(), session.Place, name, message); err != nil && !errors.Is(err, ErrMessageDone) {
			s.log.Warn("a message's task does not begin: its turn cannot be kept", "bot", name, "message", message, "error", err)
			w.Header().Set("Retry-After", "1")
			refuseHost(w, http.StatusServiceUnavailable, hosting.CodeTemporarilyUnavailable, "the task's turn is not kept now")
			return
		}
	}
	if errors.Is(err, ErrMessageDone) {
		refuseHost(w, http.StatusConflict, hosting.CodeMessageDone, "the message's task ended")
		return
	}
	if err != nil {
		w.Header().Set("Retry-After", "1")
		refuseHost(w, http.StatusServiceUnavailable, hosting.CodeTemporarilyUnavailable, "the message's record cannot be read")
		return
	}
	if why := session.Place.LoginWaits(r.Context(), name); why != "" {
		w.Header().Set("Retry-After", "1")
		refuseHost(w, http.StatusServiceUnavailable, hosting.CodeTemporarilyUnavailable, why)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	answer(w, http.StatusOK, hosting.MessageEnvironment{Environment: env})
}

// messageFiles puts the files the place keeps for one message of an assigned Bot in the Bot's
// workspace and answers where each is (FILES-1). Nothing of a file but its name and size reaches a
// log line or a refusal (FILES-4).
func (s *hostingServer) messageFiles(w http.ResponseWriter, r *http.Request, session HostingSession) {
	if !noBody(w, r) {
		return
	}
	if len(r.URL.Query()) > 0 {
		refuseHost(w, http.StatusBadRequest, hosting.CodeInvalid, "the call takes no query parameter")
		return
	}
	name, message := r.PathValue("name"), r.PathValue("message")
	if !assignedTo(session, name) {
		refuseHost(w, http.StatusForbidden, hosting.CodeUnknownBot, "the place assigned the instance no such bot")
		return
	}
	if !hosting.ValidMessageID(message) {
		refuseHost(w, http.StatusBadRequest, hosting.CodeInvalid, "the message's identifier is not of MSG-1's form")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	files, err := session.Place.MessageFiles(name, message)
	if err != nil {
		s.log.Warn("a message's files are not read", "bot", name, "message", message, "error", err)
		refuseHost(w, http.StatusServiceUnavailable, hosting.CodeTemporarilyUnavailable, "the message's files are not read")
		return
	}
	put := hosting.MessageFiles{Files: []hosting.MessageFile{}}
	if len(files) > 0 {
		if s.files == nil {
			refuseHost(w, http.StatusConflict, hosting.CodeNoHome, "the daemon puts no file in a workspace")
			return
		}
		if put.Files, err = s.files.Deliver(r.Context(), name, message, files); errors.Is(err, ErrNoHome) {
			refuseHost(w, http.StatusConflict, hosting.CodeNoHome, "the bot has no workspace to put the files in")
			return
		} else if err != nil {
			s.log.Warn("a message's files are not put in the workspace", "bot", name, "message", message, "error", err)
			refuseHost(w, http.StatusServiceUnavailable, hosting.CodeTemporarilyUnavailable, "the files are not put in the workspace now")
			return
		}
	}
	answer(w, http.StatusOK, put)
}

// assignedTo says whether the place assigned the Bot name to the session's instance.
func assignedTo(session HostingSession, name string) bool {
	assignment, _ := session.Place.Assignment()
	for _, b := range assignment.Bots {
		var head struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		}
		if json.Unmarshal(b.Bot, &head) == nil && head.Metadata.Name == name {
			return true
		}
	}
	return false
}

// assignedBody reads the body of a call about the Bot name into body, refusing a Bot the instance is
// not assigned before reading anything of it, and a body check refuses.
func assignedBody(w http.ResponseWriter, r *http.Request, session HostingSession, name string, limit int64, body any, check func() error) bool {
	if !assignedTo(session, name) {
		refuseHost(w, http.StatusForbidden, hosting.CodeUnknownBot, "the place assigned the instance no such bot")
		return false
	}
	// The decoder's own words name a member the call does not take, which may be anything the body
	// holds, so they are not repeated.
	if err := decodeWhole(http.MaxBytesReader(w, r.Body, limit), body); err != nil {
		refuseHost(w, http.StatusBadRequest, hosting.CodeInvalid, "the body is not what the call takes")
		return false
	}
	if err := check(); err != nil {
		refuseHost(w, http.StatusBadRequest, hosting.CodeInvalid, "the body is not what the call takes: "+err.Error())
		return false
	}
	return true
}

// taken answers a report the place took. The Bot may have left the assignment, or the instance ended,
// while the body was read.
func taken(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNoHost):
		challenge(w, hosting.CodeInvalidCredential, "the credential's instance does not run")
	case errors.Is(err, ErrNotFound):
		refuseHost(w, http.StatusForbidden, hosting.CodeUnknownBot, "the place assigned the instance no such bot")
	case err != nil:
		refuseHost(w, http.StatusServiceUnavailable, hosting.CodeTemporarilyUnavailable, "the place did not take the report")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// noBody refuses a request whose body is not empty or {} (T-2).
func noBody(w http.ResponseWriter, r *http.Request) bool {
	read, err := io.ReadAll(io.LimitReader(r.Body, maxReportBytes))
	if err == nil && len(bytes.TrimSpace(read)) > 0 {
		err = decodeWhole(bytes.NewReader(read), &struct{}{})
	}
	if err != nil {
		refuseHost(w, http.StatusBadRequest, hosting.CodeInvalid, "the call takes no body")
		return false
	}
	return true
}

// decodeWhole decodes one JSON value into into, refusing a member it does not name and anything after
// the value (T-2).
func decodeWhole(r io.Reader, into any) error {
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.Join(errors.New("data after the body"), err)
	}
	return nil
}

// challenge refuses with 401 and the DPoP challenge (PROOF-1).
func challenge(w http.ResponseWriter, code hosting.Code, description string) {
	w.Header().Set(hosting.HeaderAuthenticate, fmt.Sprintf(`DPoP error=%q, algs="ES256"`, code))
	refuseHost(w, http.StatusUnauthorized, code, description)
}

func refuseHost(w http.ResponseWriter, status int, code hosting.Code, description string) {
	w.Header().Set("Cache-Control", "no-store")
	answer(w, status, hosting.ErrorBody{Error: code, Description: description})
}

// ListenHosting listens for the host child on a loopback port, over TLS 1.3 with a certificate made
// now and held in memory (T-1). It answers the URL the child dials and the PEM it trusts.
func ListenHosting(now time.Time) (listener net.Listener, origin string, trust []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", nil, fmt.Errorf("make the hosting key: %w", err)
	}
	// The certificate lasts as long as the process that holds its key, so its end is set past any.
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "garam-bot daemon hosting"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(10, 0, 0),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, "", nil, fmt.Errorf("make the hosting certificate: %w", err)
	}
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", nil, fmt.Errorf("listen for the host child: %w", err)
	}
	listener = tls.NewListener(tcp, &tls.Config{
		MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"},
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	})
	return listener, "https://" + tcp.Addr().String(), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}
