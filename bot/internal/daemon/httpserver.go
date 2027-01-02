package daemon

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// NewHandler serves svc as interface 12 to the peers whose uids admitted lists at each request, read by
// v1alpha1.ConnContext (T-4). The login routes and the login data in state and changes are served to
// the uids owners names alone (T-5). It is the one place a refusal of svc becomes a status and a code
// (T-8). It logs each request's method, route and status, and never a body (DMN-6).
func NewHandler(svc Service, admitted func() []int, owners []int, logger *slog.Logger, options ...HandlerOption) http.Handler {
	h := &handler{svc: svc, owners: owners, log: logger}
	for _, option := range options {
		option(h)
	}
	mux := http.NewServeMux()
	route := func(pattern string, methods map[string]http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			serve, ok := methods[r.Method]
			if !ok {
				h.fail(w, r, fmt.Errorf("%w: %s is not a method of %s", ErrInvalidRequest, r.Method, r.URL.Path))
				return
			}
			serve(w, r)
		})
	}
	p := v1alpha1.Prefix
	route(v1alpha1.VersionsPath, map[string]http.HandlerFunc{http.MethodGet: h.versions})
	route(p+"/place", map[string]http.HandlerFunc{http.MethodGet: h.place})
	route(p+"/place/memory", map[string]http.HandlerFunc{http.MethodPut: h.ownerOnly(owners, h.putBotsMemory)})
	route(p+"/objects", map[string]http.HandlerFunc{http.MethodGet: h.listObjects})
	route(p+"/objects/{kind}", map[string]http.HandlerFunc{http.MethodGet: h.listObjects})
	route(p+"/objects/{kind}/{name}", map[string]http.HandlerFunc{
		http.MethodGet: h.getObject, http.MethodPut: h.putObject, http.MethodDelete: h.deleteObject,
	})
	route(p+"/objects/Bot/{name}/stop", map[string]http.HandlerFunc{http.MethodPost: h.stop})
	route(p+"/objects/Bot/{name}/start", map[string]http.HandlerFunc{http.MethodPost: h.start})
	route(p+"/objects/Bot/{name}/activity", map[string]http.HandlerFunc{http.MethodGet: h.activity})
	route(p+"/objects/Bot/{name}/messages/{id}", map[string]http.HandlerFunc{
		http.MethodGet: h.getMessage, http.MethodPut: h.putMessage, http.MethodDelete: h.deleteMessage,
	})
	route(p+"/objects/Bot/{name}/messages/{id}/steps", map[string]http.HandlerFunc{http.MethodGet: h.stepsOwnerOnly(h.messageSteps)})
	route(p+"/objects/Bot/{name}/messages/{id}/stop", map[string]http.HandlerFunc{http.MethodPost: h.stepsOwnerOnly(h.stopMessage)})
	route(p+"/objects/Bot/{name}/forget-messages", map[string]http.HandlerFunc{http.MethodPost: h.forgetMessages})
	route(p+"/objects/Bot/{name}/folders", map[string]http.HandlerFunc{http.MethodGet: h.folderOwner(owners, h.botFolderList)})
	route(p+"/objects/Bot/{name}/folders/check", map[string]http.HandlerFunc{http.MethodPost: h.folderOwner(owners, h.checkBotFolders)})
	route(p+"/folders/{uid}/size", map[string]http.HandlerFunc{http.MethodGet: h.folderOwner(owners, h.leftFolderSize)})
	route(p+"/objects/Bot/{name}/folders/remove", map[string]http.HandlerFunc{http.MethodPost: h.folderOwner(owners, h.removeBotFolders)})
	route(p+"/folders", map[string]http.HandlerFunc{http.MethodGet: h.folderOwner(owners, h.leftFolders)})
	route(p+"/folders/remove", map[string]http.HandlerFunc{http.MethodPost: h.folderOwner(owners, h.removeLeftFolders)})
	route(p+"/objects/Bot/{name}/clones", map[string]http.HandlerFunc{http.MethodPost: h.folderOwner(owners, serveWorkFiles(h, WorkFiles.Clone))})
	route(p+"/objects/Bot/{name}/take", map[string]http.HandlerFunc{http.MethodPost: h.folderOwner(owners, serveWorkFiles(h, WorkFiles.Take))})
	route(p+"/objects/Bot/{name}/unsaved", map[string]http.HandlerFunc{http.MethodGet: h.folderOwner(owners, h.unsaved)})
	route(p+"/objects/Bot/{name}/unsaved/remove", map[string]http.HandlerFunc{http.MethodPost: h.folderOwner(owners, h.removeChecked)})
	route(p+"/objects/Bot/{name}/github/fetch", map[string]http.HandlerFunc{http.MethodPost: h.gitHubOwner(owners, serveGitHub(h, GitHub.Fetch))})
	route(p+"/objects/Bot/{name}/github/push", map[string]http.HandlerFunc{http.MethodPost: h.gitHubOwner(owners, serveGitHub(h, GitHub.Push))})
	route(p+"/objects/Bot/{name}/memory", map[string]http.HandlerFunc{http.MethodGet: h.memoryOwner(owners, h.getMemory)})
	route(p+"/objects/Bot/{name}/memory/edit", map[string]http.HandlerFunc{http.MethodPost: h.memoryOwner(owners, h.editMemory)})
	route(p+"/objects/Bot/{name}/memory/forget", map[string]http.HandlerFunc{http.MethodPost: h.memoryOwner(owners, h.forgetMemory)})
	route(p+"/objects/Bot/{name}/screen", map[string]http.HandlerFunc{http.MethodGet: h.screenOwner(owners, h.listScreen)})
	route(p+"/objects/Bot/{name}/screen/{target}/frames", map[string]http.HandlerFunc{http.MethodGet: h.screenOwner(owners, h.framesScreen)})
	route(p+"/objects/Bot/{name}/screen/{target}/takeover", map[string]http.HandlerFunc{http.MethodPost: h.screenOwner(owners, h.holdScreen(true))})
	route(p+"/objects/Bot/{name}/screen/{target}/handback", map[string]http.HandlerFunc{http.MethodPost: h.screenOwner(owners, h.holdScreen(false))})
	route(p+"/objects/Bot/{name}/screen/{target}/input", map[string]http.HandlerFunc{http.MethodPost: h.screenOwner(owners, h.inputScreen)})
	route(p+"/objects/Bot/{name}/screen/confirm-task", map[string]http.HandlerFunc{http.MethodPost: h.screenOwner(owners, h.confirmScreen)})
	route(p+"/objects/Bot/{name}/screen/{target}/clear-profile", map[string]http.HandlerFunc{http.MethodPost: h.screenOwner(owners, h.clearScreen)})
	route(p+"/objects/Bot/{name}/memory/{topic}", map[string]http.HandlerFunc{http.MethodGet: h.memoryOwner(owners, h.getMemory)})
	route(p+"/objects/Bot/{name}/tools/{tool}", map[string]http.HandlerFunc{
		http.MethodPut: h.toolOwner(owners, h.putToolList), http.MethodGet: h.toolOwner(owners, h.getToolList),
		http.MethodDelete: h.toolOwner(owners, h.deleteToolList),
	})
	route(p+v1alpha1.ToolCallsPath, map[string]http.HandlerFunc{http.MethodGet: h.toolOwner(owners, h.takeToolCalls)})
	route(p+v1alpha1.ToolHandoverPath, map[string]http.HandlerFunc{http.MethodPost: h.toolOwner(owners, h.handOverTools)})
	route(p+v1alpha1.ToolCallsPath+"/{id}", map[string]http.HandlerFunc{http.MethodPut: h.toolOwner(owners, h.answerToolCall)})
	route(p+"/workspaces", map[string]http.HandlerFunc{http.MethodGet: h.listWorkspaces})
	route(p+"/workspaces/{name}", map[string]http.HandlerFunc{http.MethodGet: h.getWorkspace})
	route(p+"/bindings", map[string]http.HandlerFunc{http.MethodGet: h.listBindings})
	route(p+"/bindings/{name}", map[string]http.HandlerFunc{
		http.MethodGet: h.getBinding, http.MethodPut: h.putBinding, http.MethodDelete: h.deleteBinding,
	})
	route(p+"/registrations", map[string]http.HandlerFunc{http.MethodGet: h.listRegistrations, http.MethodPost: h.createRegistration})
	route(p+"/registrations/{id}", map[string]http.HandlerFunc{http.MethodGet: h.getRegistration})
	route(p+"/registrations/{id}/claim", map[string]http.HandlerFunc{http.MethodPost: h.claim})
	route(p+"/registrations/{id}/report", map[string]http.HandlerFunc{http.MethodPost: h.report})
	route(p+"/logins", map[string]http.HandlerFunc{http.MethodGet: h.ownerOnly(owners, h.listLogins)})
	route(p+"/logins/{harness}", map[string]http.HandlerFunc{http.MethodGet: h.ownerOnly(owners, h.getLogin)})
	route(p+"/logins/{harness}/session", map[string]http.HandlerFunc{
		http.MethodPost: h.ownerOnly(owners, h.startLogin), http.MethodDelete: h.ownerOnly(owners, h.cancelLogin),
	})
	route(p+"/logins/{harness}/session/code", map[string]http.HandlerFunc{http.MethodPost: h.ownerOnly(owners, h.answerLoginCode)})
	route(p+"/accounts/{harness}", map[string]http.HandlerFunc{http.MethodGet: h.ownerOnly(owners, h.listAccounts)})
	route(p+"/accounts/{harness}/changes", map[string]http.HandlerFunc{http.MethodGet: h.ownerOnly(owners, h.listLoginChanges)})
	route(p+"/accounts/{harness}/records", map[string]http.HandlerFunc{http.MethodGet: h.ownerOnly(owners, h.listLeftRecords)})
	route(p+"/accounts/{harness}/order", map[string]http.HandlerFunc{http.MethodPut: h.ownerOnly(owners, h.putAccountOrder)})
	route(p+"/accounts/{harness}/in-use", map[string]http.HandlerFunc{http.MethodPut: h.ownerOnly(owners, h.putAccountInUse)})
	route(p+"/account-switching", map[string]http.HandlerFunc{
		http.MethodGet: h.ownerOnly(owners, h.getAccountSwitching), http.MethodPut: h.ownerOnly(owners, h.putAccountSwitching),
	})
	route(p+"/accounts/{harness}/{id}", map[string]http.HandlerFunc{
		http.MethodPut: h.ownerOnly(owners, h.putAccountLabel), http.MethodDelete: h.ownerOnly(owners, h.deleteAccount),
	})
	// Only a place that fetches engines serves them; another answers 404, as for any path it has not.
	if h.engines != nil {
		route(p+"/engines", map[string]http.HandlerFunc{http.MethodGet: h.engineOwner(owners, h.listEngines)})
		route(p+"/engines/{harness}/download", map[string]http.HandlerFunc{http.MethodPost: h.engineOwner(owners, h.engine(Engines.Download))})
		route(p+"/engines/{harness}/cancel", map[string]http.HandlerFunc{http.MethodPost: h.engineOwner(owners, h.engine(Engines.Cancel))})
	}
	route(p+"/bot-changes", map[string]http.HandlerFunc{http.MethodGet: h.ownerOnly(owners, h.listBotChanges)})
	route(p+"/credentials/jwks", map[string]http.HandlerFunc{http.MethodGet: h.jwks})
	route(p+"/state", map[string]http.HandlerFunc{http.MethodGet: h.state})
	route(p+"/changes", map[string]http.HandlerFunc{http.MethodGet: h.changes})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		h.fail(w, r, fmt.Errorf("%w: no such path: %s", ErrNotFound, r.URL.Path))
	})
	large := make(chan struct{}, maxLargeBodies)
	return h.logged(h.recovering(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), admitted()) {
			w.Header().Set("Connection", "close")
			answer(w, http.StatusForbidden, v1alpha1.Error{Error: v1alpha1.ErrForbiddenPeer, Message: "the peer's uid is not admitted"})
			return
		}
		limit := v1alpha1.BodyLimit(r.Method, r.URL.Path)
		if limit > v1alpha1.MaxBody {
			// A body this large is held whole in memory, and again as decoded, so few are read at once.
			select {
			case large <- struct{}{}:
				defer func() { <-large }()
			default:
				w.Header().Set("Retry-After", "1")
				w.Header().Set("Connection", "close")
				answer(w, http.StatusServiceUnavailable, v1alpha1.Error{Error: v1alpha1.ErrTemporarilyUnavailable, Message: "the daemon is taking other large messages; repeat the request"})
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		mux.ServeHTTP(w, r)
	})))
}

// maxLargeBodies is the most requests the daemon reads at once whose body may pass MaxBody (MSG-10).
const maxLargeBodies = 2

// Serve serves h on listener, each request carrying its connection's peer (T-4), until ctx ends.
func Serve(ctx context.Context, listener net.Listener, h http.Handler) error {
	server := &http.Server{Handler: h, ConnContext: connContext, ReadHeaderTimeout: 10 * time.Second}
	stopped := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stopped()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

type handler struct {
	svc Service
	// owners are the uids the place names as its login's (T-5).
	owners []int
	log    *slog.Logger
	// memory serves the Bots' memory, nil where the daemon links no workspace provider.
	memory Memory
	turns  Turns
	// folders serves the Bots' folders, nil where there is no workspace.
	folders Folders
	// records removes what the Bots' workspaces keep of a task, nil where there is no workspace.
	records RunRecords
	// engines fetches engines, nil where the place fetches none.
	engines Engines
	// workFiles carries the workers' files, nil where there is no workspace.
	workFiles WorkFiles
	// gitHub reaches GitHub for the Bots' homes, nil where there is no workspace.
	gitHub GitHub
	// screens holds the Bots' screen targets, nil where the daemon runs none.
	screens *ScreenHub
}

// traceKey is the context key a request's trace_id is kept under.
type traceKey struct{}

// recorder keeps the status an answer began with.
type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// Flush sends what is written, which a stream does.
func (r *recorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack takes the connection over, which an upgrade does.
func (r *recorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("the connection cannot be taken over")
	}
	r.status = http.StatusSwitchingProtocols
	return hijacker.Hijack()
}

// logged logs each request at Debug, and one answered 5xx at Error, with a trace_id made for it.
func (h *handler) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		trace := newUUID()
		rec := &recorder{ResponseWriter: w}
		// The mux sets the route on the request it is handed, this copy.
		r = r.WithContext(context.WithValue(r.Context(), traceKey{}, trace))
		next.ServeHTTP(rec, r)
		level := slog.LevelDebug
		if rec.status >= http.StatusInternalServerError {
			level = slog.LevelError
		}
		h.log.Log(r.Context(), level, "daemon API request", "trace_id", trace, "method", r.Method,
			"route", r.Pattern, "status", rec.status)
	})
}

// recovering answers a failure of the daemon's own 500 temporarily_unavailable, the only code T-8 gives the server, and breaks off an
// answer already begun.
func (h *handler) recovering(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &recorder{ResponseWriter: w}
		defer func() {
			v := recover()
			switch {
			case v == nil:
			case v == http.ErrAbortHandler:
				panic(v)
			case rec.status != 0:
				h.log.Error("the daemon failed while it answered", "trace_id", traceOf(r), "panic", fmt.Sprint(v), "stack", string(debug.Stack()))
				panic(http.ErrAbortHandler)
			default:
				h.log.Error("the daemon failed", "trace_id", traceOf(r), "panic", fmt.Sprint(v), "stack", string(debug.Stack()))
				answer(w, http.StatusInternalServerError, v1alpha1.Error{Error: v1alpha1.ErrTemporarilyUnavailable, Message: "the daemon failed"})
			}
		}()
		next.ServeHTTP(rec, r)
	})
}

func traceOf(r *http.Request) string {
	trace, _ := r.Context().Value(traceKey{}).(string)
	return trace
}

// refusal is one sentinel's status and code (T-8).
type refusal struct {
	sentinel error
	status   int
	code     string
}

var refusals = []refusal{
	{ErrInvalidRequest, http.StatusBadRequest, v1alpha1.ErrInvalidRequest},
	{ErrInvalidObject, http.StatusBadRequest, v1alpha1.ErrInvalidObject},
	{ErrReadOnly, http.StatusForbidden, v1alpha1.ErrReadOnly},
	{ErrNotFound, http.StatusNotFound, v1alpha1.ErrNotFound},
	{ErrOwnerConflict, http.StatusConflict, v1alpha1.ErrOwnerConflict},
	{ErrAlreadyClaimed, http.StatusConflict, v1alpha1.ErrAlreadyClaimed},
	{ErrUnknownBinding, http.StatusConflict, v1alpha1.ErrUnknownBinding},
	{ErrNamespaceMismatch, http.StatusConflict, v1alpha1.ErrNamespaceMismatch},
	{ErrCursorExpired, http.StatusGone, v1alpha1.ErrCursorExpired},
	{ErrPreconditionFailed, http.StatusPreconditionFailed, v1alpha1.ErrPreconditionFailed},
	{ErrTooManyRequests, http.StatusTooManyRequests, v1alpha1.ErrTooManyRequests},
	{ErrNotKept, http.StatusServiceUnavailable, v1alpha1.ErrTemporarilyUnavailable},
	{ErrLoginInProgress, http.StatusConflict, v1alpha1.ErrLoginInProgress},
	{ErrLoginNotWaiting, http.StatusConflict, v1alpha1.ErrLoginNotWaiting},
	{ErrMessageHeld, http.StatusConflict, v1alpha1.ErrMessageHeld},
	{ErrMessageNotDone, http.StatusConflict, v1alpha1.ErrMessageNotDone},
	{ErrToolNotDeclared, http.StatusConflict, v1alpha1.ErrToolNotDeclared},
	{ErrNoHome, http.StatusNotFound, v1alpha1.ErrNoHome},
	{ErrWorkspaceStopped, http.StatusConflict, v1alpha1.ErrWorkspaceStopped},
	{ErrMemoryTooLarge, http.StatusRequestEntityTooLarge, v1alpha1.ErrMemoryTooLarge},
	{ErrMemoryForbidden, http.StatusForbidden, v1alpha1.ErrMemoryForbidden},
	{ErrMemoryChanged, http.StatusConflict, v1alpha1.ErrMemoryChanged},
	{ErrScreenForbidden, http.StatusForbidden, v1alpha1.ErrScreenForbidden},
	{ErrScreenHeld, http.StatusConflict, v1alpha1.ErrScreenHeld},
	{ErrScreenNotHeld, http.StatusConflict, v1alpha1.ErrScreenNotHeld},
	{ErrScreenStopped, http.StatusConflict, v1alpha1.ErrScreenStopped},
	{ErrBotBusy, http.StatusConflict, v1alpha1.ErrBotBusy},
	{ErrFoldersForbidden, http.StatusForbidden, v1alpha1.ErrFoldersForbidden},
	{ErrTrashUnavailable, http.StatusConflict, v1alpha1.ErrTrashUnavailable},
	{ErrFolderMounted, http.StatusConflict, v1alpha1.ErrFolderMounted},
	{hostworkspace.ErrNoRepository, http.StatusNotFound, v1alpha1.ErrNoRepository},
	{hostworkspace.ErrNoBranch, http.StatusNotFound, v1alpha1.ErrNoBranch},
	{hostworkspace.ErrNoClone, http.StatusNotFound, v1alpha1.ErrNoClone},
	{hostworkspace.ErrNoFile, http.StatusNotFound, v1alpha1.ErrNoFile},
	{hostworkspace.ErrCloneExists, http.StatusConflict, v1alpha1.ErrCloneExists},
	{hostworkspace.ErrCloneTooBig, http.StatusRequestEntityTooLarge, v1alpha1.ErrCloneTooLarge},
	{hostworkspace.ErrNoRoom, http.StatusConflict, v1alpha1.ErrNoRoom},
	{hostworkspace.ErrIncomplete, http.StatusConflict, v1alpha1.ErrBadHistory},
	{hostworkspace.ErrBadObject, http.StatusConflict, v1alpha1.ErrBadHistory},
	{hostworkspace.ErrCheckedOut, http.StatusConflict, v1alpha1.ErrBranchCheckedOut},
	{hostworkspace.ErrRewritten, http.StatusConflict, v1alpha1.ErrBranchRewritten},
	{hostworkspace.ErrChanged, http.StatusConflict, v1alpha1.ErrFolderChanged},
	{hostworkspace.ErrRunning, http.StatusConflict, v1alpha1.ErrBotBusy},
	{ErrGitHubForbidden, http.StatusForbidden, v1alpha1.ErrGitHubForbidden},
	{hostworkspace.ErrNoSandbox, http.StatusConflict, v1alpha1.ErrGitHubNoSandbox},
	{hostworkspace.ErrGitHubRefused, http.StatusForbidden, v1alpha1.ErrGitHubRefused},
	{hostworkspace.ErrGitHubNotFound, http.StatusNotFound, v1alpha1.ErrGitHubNotFound},
	{hostworkspace.ErrGitHubUnreachable, http.StatusBadGateway, v1alpha1.ErrGitHubUnreachable},
	{hostworkspace.ErrGitHubDefaultBranch, http.StatusConflict, v1alpha1.ErrGitHubDefaultBranch},
	{hostworkspace.ErrGitHubPushRejected, http.StatusConflict, v1alpha1.ErrGitHubPushRejected},
	{hostworkspace.ErrGitHubBranchClash, http.StatusConflict, v1alpha1.ErrGitHubBranchClash},
}

// fail answers err with its status and code. A body past MaxBody is 413 (T-7), a failure of no
// refusal's 500, and 429 and 503 carry a Retry-After (T-9). The error is logged with the request's
// trace_id where it is the daemon's own.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		answer(w, http.StatusRequestEntityTooLarge, v1alpha1.Error{Error: v1alpha1.ErrRequestTooLarge, Message: fmt.Sprintf("the body is larger than %d bytes, which this request allows", tooLarge.Limit)})
		return
	}
	status, code := http.StatusInternalServerError, v1alpha1.ErrTemporarilyUnavailable
	for _, ref := range refusals {
		if errors.Is(err, ref.sentinel) {
			status, code = ref.status, ref.code
			break
		}
	}
	if status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable {
		w.Header().Set("Retry-After", "1")
	}
	message := err.Error()
	if status >= http.StatusInternalServerError {
		h.log.Error("the daemon did not take a request", "trace_id", traceOf(r), "route", r.Pattern, "error", err)
		message = "the daemon could not take the request"
		// The person can act on this one: waiting ends it.
		if errors.Is(err, hostworkspace.ErrBrowserUpdating) {
			message = hostworkspace.ErrBrowserUpdating.Error()
		}
	}
	answer(w, status, v1alpha1.Error{Error: code, Message: message})
}

// precondition reads OBJ-7's headers.
func precondition(r *http.Request) Precondition {
	return Precondition{
		IfMatch:     strings.Trim(r.Header.Get("If-Match"), `"`),
		IfNoneMatch: r.Header.Get("If-None-Match") == "*",
	}
}

// decode reads a JSON body into v, ignoring members it does not know (T-6).
func decode(r *http.Request, v any) error {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%w: the body is not JSON: %v", ErrInvalidRequest, err)
	}
	return nil
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// created is 201 for a write that created its resource, 200 for one that replaced it (OBJ-2).
func created(isNew bool) int {
	if isNew {
		return http.StatusCreated
	}
	return http.StatusOK
}

func (h *handler) versions(w http.ResponseWriter, _ *http.Request) {
	answer(w, http.StatusOK, h.svc.Versions())
}

func (h *handler) place(w http.ResponseWriter, _ *http.Request) {
	answer(w, http.StatusOK, h.svc.Place())
}

func (h *handler) listObjects(w http.ResponseWriter, r *http.Request) {
	entries, err := h.svc.Objects(r.PathValue("kind"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.Entry]{Items: entries})
}

func (h *handler) getObject(w http.ResponseWriter, r *http.Request) {
	entry, err := h.svc.Object(r.PathValue("kind"), r.PathValue("name"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, entry)
}

func (h *handler) putObject(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	entry, isNew, err := h.svc.PutObject(r.PathValue("kind"), r.PathValue("name"), body, precondition(r), actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, created(isNew), entry)
}

func (h *handler) deleteObject(w http.ResponseWriter, r *http.Request) {
	kind, name, owner := r.PathValue("kind"), r.PathValue("name"), r.URL.Query().Get("owner")
	if kind == v1alpha1.KindBot && h.folders != nil && len(h.svc.WorkingFor(name)) > 0 {
		// Those that work for it are seen stopped before it goes (OBJ-13), and begin no task meanwhile.
		if err := h.svc.CheckDelete(kind, name, owner, precondition(r)); err != nil {
			h.fail(w, r, err)
			return
		}
		defer h.svc.HoldTasks(name)()
		if err := h.folders.StopWorkingFor(context.WithoutCancel(r.Context()), name); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	if err := h.svc.DeleteObject(kind, name, owner, precondition(r), actor(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// stop stops a Bot, now or after its task in hand (STOP-1, STOP-5).
func (h *handler) stop(w http.ResponseWriter, r *http.Request) {
	var entry v1alpha1.Entry
	var err error
	switch mode := r.URL.Query().Get("mode"); {
	case !r.URL.Query().Has("mode") || mode == v1alpha1.StopNow:
		entry, err = h.svc.SetStopped(r.PathValue("name"), true)
	case mode == v1alpha1.StopAfterCurrent:
		entry, err = h.svc.StopAfterCurrent(r.PathValue("name"))
	default:
		err = fmt.Errorf("%w: mode is %s or %s", ErrInvalidRequest, v1alpha1.StopNow, v1alpha1.StopAfterCurrent)
	}
	h.entry(w, r, entry, err)
}

// start clears a Bot's stop flag and ends a pending stop (STOP-1, STOP-8).
func (h *handler) start(w http.ResponseWriter, r *http.Request) {
	entry, err := h.svc.SetStopped(r.PathValue("name"), false)
	h.entry(w, r, entry, err)
}

func (h *handler) entry(w http.ResponseWriter, r *http.Request, entry v1alpha1.Entry, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, entry)
}

// putMessage gives a Bot one message (MSG-1).
func (h *handler) putMessage(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	given, err := v1alpha1.DecodeNewMessage(data)
	if err != nil {
		h.fail(w, r, fmt.Errorf("%w: %v", ErrInvalidRequest, err))
		return
	}
	// The confirmation of the screen is the place owner's, as SCREEN-10 is (MSG-19).
	if given.ScreenConfirmed && !v1alpha1.Admitted(r.Context(), h.owners) {
		h.fail(w, r, ErrScreenForbidden)
		return
	}
	message, err := h.svc.GiveMessage(r.PathValue("name"), r.PathValue("id"), given)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusCreated, message)
}

// getMessage answers one message and its task's end (MSG-3). The account it moved to may be named by its
// owner's email, which the place's owners alone are answered (MSG-13).
func (h *handler) getMessage(w http.ResponseWriter, r *http.Request) {
	message, err := h.svc.Message(r.PathValue("name"), r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !v1alpha1.Admitted(r.Context(), h.owners) {
		message.MovedTo = ""
	}
	h.tellMemoryStops(r.PathValue("name"), &message)
	h.tellGitHub(r.PathValue("name"), &message)
	answer(w, http.StatusOK, message)
}

// deleteMessage takes a message whose task has ended (MSG-7).
func (h *handler) deleteMessage(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.TakeMessage(r.PathValue("name"), r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// messageSteps answers a message's steps that changed after after, holding the request while after is
// their revision (STEPS-1).
func (h *handler) messageSteps(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	var after *int64
	if raw := query.Get("after"); raw != "" {
		revision, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || revision < 0 {
			h.fail(w, r, fmt.Errorf("%w: after is a revision an answer gave", ErrInvalidRequest))
			return
		}
		after = &revision
	}
	wait := v1alpha1.MaxWait
	if raw := query.Get("wait"); raw != "" {
		var err error
		if wait, err = strconv.Atoi(raw); err != nil || wait < 0 || wait > v1alpha1.MaxWait {
			h.fail(w, r, fmt.Errorf("%w: wait is from 0 to %d", ErrInvalidRequest, v1alpha1.MaxWait))
			return
		}
	}
	steps, err := h.svc.MessageSteps(r.Context(), r.PathValue("name"), r.PathValue("id"), after, time.Duration(wait)*time.Second)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	answer(w, http.StatusOK, steps)
}

// stopMessage stops the task of one message and answers the message as it now stands (STEPS-4).
func (h *handler) stopMessage(w http.ResponseWriter, r *http.Request) {
	message, err := h.svc.StopMessage(r.PathValue("name"), r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.tellGitHub(r.PathValue("name"), &message)
	answer(w, http.StatusOK, message)
}

// forgetMessages removes what the daemon and the Bot's workspaces keep of messages and their tasks
// (MSG-13). The messages are ended first, so that no task of one begins while their records go, and
// the records of all go in one pass over the Bot's folders.
func (h *handler) forgetMessages(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var request v1alpha1.ForgetMessages
	if err := decode(r, &request); err != nil {
		h.fail(w, r, err)
		return
	}
	if len(request.IDs) == 0 || len(request.IDs) > v1alpha1.MaxForgotten {
		h.fail(w, r, fmt.Errorf("%w: ids takes 1 to %d message identifiers", ErrInvalidRequest, v1alpha1.MaxForgotten))
		return
	}
	// No task begins while the records go, so that stopping a workspace for them cuts none that
	// began after the Bot was seen idle.
	release := h.svc.HoldTasks(name)
	defer release()
	forgotten, err := h.svc.EndForgottenMessages(name, request.IDs)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var kept Kept
	if len(forgotten.Runs) > 0 {
		if h.records == nil {
			h.fail(w, r, fmt.Errorf("%w: this place removes no task's records", ErrNotKept))
			return
		}
		if kept, err = h.records.Forget(r.Context(), name, forgotten); err != nil {
			h.fail(w, r, err)
			return
		}
		for _, id := range request.IDs {
			// A message never given, or taken before, is held no longer.
			if err := h.svc.TakeMessage(name, id); err != nil && !errors.Is(err, ErrNotFound) {
				h.fail(w, r, err)
				return
			}
		}
	}
	if kept.By != "" {
		answer(w, http.StatusOK, v1alpha1.MessageForgotten{KeptBy: kept.By, Missing: kept.Missing, Retries: kept.Retries})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) activity(w http.ResponseWriter, r *http.Request) {
	activity, err := h.svc.Activity(r.PathValue("name"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, activity)
}

func (h *handler) listWorkspaces(w http.ResponseWriter, _ *http.Request) {
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.Workspace]{Items: h.svc.Workspaces()})
}

func (h *handler) getWorkspace(w http.ResponseWriter, r *http.Request) {
	ws, err := h.svc.Workspace(r.PathValue("name"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, ws)
}

func (h *handler) listBindings(w http.ResponseWriter, _ *http.Request) {
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.Binding]{Items: h.svc.Bindings()})
}

func (h *handler) getBinding(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.Binding(r.PathValue("name"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, b)
}

func (h *handler) putBinding(w http.ResponseWriter, r *http.Request) {
	var b v1alpha1.Binding
	if err := decode(r, &b); err != nil {
		h.fail(w, r, err)
		return
	}
	put, isNew, err := h.svc.PutBinding(r.PathValue("name"), b, precondition(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, created(isNew), put)
}

func (h *handler) deleteBinding(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteBinding(r.PathValue("name"), precondition(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) listRegistrations(w http.ResponseWriter, _ *http.Request) {
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.Registration]{Items: h.svc.Registrations()})
}

func (h *handler) getRegistration(w http.ResponseWriter, r *http.Request) {
	reg, err := h.svc.Registration(r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, reg)
}

func (h *handler) createRegistration(w http.ResponseWriter, r *http.Request) {
	var create v1alpha1.NewRegistration
	if err := decode(r, &create); err != nil {
		h.fail(w, r, err)
		return
	}
	reg, err := h.svc.CreateRegistration(create)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusCreated, reg)
}

func (h *handler) claim(w http.ResponseWriter, r *http.Request) {
	claimed, err := h.svc.Claim(r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, claimed)
}

func (h *handler) report(w http.ResponseWriter, r *http.Request) {
	var report v1alpha1.Report
	if err := decode(r, &report); err != nil {
		h.fail(w, r, err)
		return
	}
	reg, err := h.svc.Report(r.PathValue("id"), report)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, reg)
}

// ownerOnly serves h to the uids the place names as its login's: a login is the owner's, and any
// other admitted peer, a controller's connector included, is refused (T-5, CLI-11).
func (h *handler) ownerOnly(owners []int, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), owners) {
			answer(w, http.StatusForbidden, v1alpha1.Error{Error: v1alpha1.ErrLoginForbidden, Message: "the login is the place owner's"})
			return
		}
		next(w, r)
	}
}

// stepsOwnerOnly serves next to the place's owners alone: a step holds the commands a task ran and what
// they printed, and another admitted peer reads and stops none of them (STEPS-1, STEPS-4).
func (h *handler) stepsOwnerOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), h.owners) {
			answer(w, http.StatusForbidden, v1alpha1.Error{Error: v1alpha1.ErrStepsForbidden, Message: "a message's steps are the place owner's"})
			return
		}
		next(w, r)
	}
}

func (h *handler) listLogins(w http.ResponseWriter, _ *http.Request) {
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.Login]{Items: h.svc.Logins()})
}

func (h *handler) getLogin(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Login(r.PathValue("harness"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, l)
}

// startLogin starts a session and answers 201 with the login and its new session (LOGIN-4).
func (h *handler) startLogin(w http.ResponseWriter, r *http.Request) {
	var body v1alpha1.LoginSessionStart
	if data, err := io.ReadAll(r.Body); err != nil {
		h.fail(w, r, err)
		return
	} else if len(data) > 0 && json.Unmarshal(data, &body) != nil {
		h.fail(w, r, fmt.Errorf("%w: the body is not a session start", ErrInvalidRequest))
		return
	}
	var l v1alpha1.Login
	var err error
	switch {
	case body.OfBot != "" && (body.Bot != "" || body.Account != v1alpha1.OwnAccount):
		err = fmt.Errorf("%w: a session that signs in a Bot's own login names the account %q and no Bot's workspace", ErrInvalidRequest, v1alpha1.OwnAccount)
	case body.OfBot != "":
		l, err = h.svc.StartOwnLogin(r.Context(), r.PathValue("harness"), body.OfBot, body.Method)
	case body.Bot != "" && body.Account != "":
		err = fmt.Errorf("%w: a session signs in a Bot's workspace or an account, not both", ErrInvalidRequest)
	case body.Bot != "" && body.Method != "":
		err = fmt.Errorf("%w: a Bot's workspace is signed in by the engine's usual sign-in", ErrInvalidRequest)
	case body.Bot != "":
		l, err = h.svc.StartBotLogin(r.Context(), r.PathValue("harness"), body.Bot)
	default:
		l, err = h.svc.StartLogin(r.Context(), r.PathValue("harness"), body.Account, body.Method)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusCreated, l)
}

// answerLoginCode hands the harness the person's code (LOGIN-6).
func (h *handler) answerLoginCode(w http.ResponseWriter, r *http.Request) {
	var body v1alpha1.LoginCode
	if err := decode(r, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	l, err := h.svc.AnswerLoginCode(r.Context(), r.PathValue("harness"), body.ID, body.Code)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, l)
}

// listAccounts lists the harness's engine accounts (ACCT-1).
func (h *handler) listAccounts(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Accounts(r.PathValue("harness"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.Account]{Items: list})
}

// listLoginChanges lists the changes of the harness's logins (ACCT-7).
func (h *handler) listLoginChanges(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.LoginChanges(r.PathValue("harness"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.LoginChange]{Items: list})
}

// listBotChanges lists the recorded changes of one Bot (CHG-1).
func (h *handler) listBotChanges(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("bot")
	if name == "" {
		h.fail(w, r, fmt.Errorf("%w: bot names the Bot", ErrInvalidRequest))
		return
	}
	changes, err := h.svc.BotChanges(name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.BotChange]{Items: changes})
}

// listLeftRecords lists the folders the engine's records of before stayed in (ACCT-8).
func (h *handler) listLeftRecords(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.LeftRecords(r.PathValue("harness"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.LeftRecords]{Items: list})
}

// putAccountOrder sets the order the place tries the harness's accounts in (ACCT-2).
func (h *handler) putAccountOrder(w http.ResponseWriter, r *http.Request) {
	var body v1alpha1.AccountOrder
	if err := decode(r, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.SetAccountOrder(r.PathValue("harness"), body.Order); err != nil {
		h.fail(w, r, err)
		return
	}
	h.listAccounts(w, r)
}

// putAccountInUse has the harness's Bots run on an account (ACCT-10).
func (h *handler) putAccountInUse(w http.ResponseWriter, r *http.Request) {
	var body v1alpha1.AccountInUse
	if err := decode(r, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.UseAccount(r.PathValue("harness"), body.Account); err != nil {
		h.fail(w, r, err)
		return
	}
	h.listAccounts(w, r)
}

// putBotsMemory sets the limit of all Bots' memory together (PLACE-4).
func (h *handler) putBotsMemory(w http.ResponseWriter, r *http.Request) {
	var body v1alpha1.BotsMemoryWrite
	err := decode(r, &body)
	if err == nil && body.LimitBytes == nil {
		err = fmt.Errorf("%w: limitBytes is required", ErrInvalidRequest)
	}
	if err == nil {
		err = h.svc.SetBotsMemory(r.Context(), *body.LimitBytes)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.place(w, r)
}

func (h *handler) getAccountSwitching(w http.ResponseWriter, _ *http.Request) {
	answer(w, http.StatusOK, h.svc.AccountAuto())
}

// putAccountSwitching sets whether a Bot goes on with another account at a usage limit (ACCT-11).
func (h *handler) putAccountSwitching(w http.ResponseWriter, r *http.Request) {
	var body v1alpha1.AccountSwitchingWrite
	err := decode(r, &body)
	if err == nil && body.Auto == nil && body.Claude == nil && body.Codex == nil {
		err = fmt.Errorf("%w: auto, claude or codex is required", ErrInvalidRequest)
	}
	if err == nil {
		err = h.svc.SetAccountAuto(body)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.getAccountSwitching(w, r)
}

// putAccountLabel renames an account (ACCT-3).
func (h *handler) putAccountLabel(w http.ResponseWriter, r *http.Request) {
	var body v1alpha1.AccountLabel
	if err := decode(r, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.SetAccountLabel(r.PathValue("harness"), r.PathValue("id"), body.Label); err != nil {
		h.fail(w, r, err)
		return
	}
	h.listAccounts(w, r)
}

// deleteAccount removes an account (ACCT-4).
func (h *handler) deleteAccount(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.RemoveAccount(r.PathValue("harness"), r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cancelLogin ends a running session (LOGIN-8).
func (h *handler) cancelLogin(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.CancelLogin(r.PathValue("harness"), r.URL.Query().Get("bot"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, l)
}

func (h *handler) jwks(w http.ResponseWriter, _ *http.Request) {
	answer(w, http.StatusOK, h.svc.JWKS())
}

func (h *handler) state(w http.ResponseWriter, r *http.Request) {
	answer(w, http.StatusOK, h.svc.State(v1alpha1.Admitted(r.Context(), h.owners)))
}

func (h *handler) changes(w http.ResponseWriter, r *http.Request) {
	wait := v1alpha1.MaxWait
	if raw := r.URL.Query().Get("wait"); raw != "" {
		var err error
		if wait, err = strconv.Atoi(raw); err != nil || wait < 0 || wait > v1alpha1.MaxWait {
			h.fail(w, r, fmt.Errorf("%w: wait is from 0 to %d", ErrInvalidRequest, v1alpha1.MaxWait))
			return
		}
	}
	changes, err := h.svc.Changes(r.Context(), r.URL.Query().Get("after"), time.Duration(wait)*time.Second, v1alpha1.Admitted(r.Context(), h.owners))
	if errors.Is(err, r.Context().Err()) && r.Context().Err() != nil {
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, changes)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// newUUID is a random RFC 9562 version 4 UUID.
func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// HandlerOption adds to what NewHandler serves.
type HandlerOption func(*handler)

// WithMemory serves the Bots' memory through m (MEM-1). Without it no Bot has a home to read.
func WithMemory(m Memory) HandlerOption { return func(h *handler) { h.memory = m } }

// WithTurns tells which tasks reached GitHub from t (MSG-20).
func WithTurns(t Turns) HandlerOption { return func(h *handler) { h.turns = t } }

// WithRunRecords removes the records of a forgotten message's task through r (MSG-13).
func WithRunRecords(r RunRecords) HandlerOption { return func(h *handler) { h.records = r } }

// WithEngines serves the engines the place fetches through e. Nil, the place fetches none.
func WithEngines(e Engines) HandlerOption { return func(h *handler) { h.engines = e } }

// engineOwner serves an engine route to the place's owners alone: what is fetched onto their computer
// is theirs to ask for.
func (h *handler) engineOwner(owners []int, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), owners) {
			answer(w, http.StatusForbidden, v1alpha1.Error{Error: v1alpha1.ErrLoginForbidden, Message: "the engines are the place owner's"})
			return
		}
		next(w, r)
	}
}

func (h *handler) listEngines(w http.ResponseWriter, _ *http.Request) {
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.Engine]{Items: h.engines.List()})
}

// engine answers the engine of the path after do.
func (h *handler) engine(do func(Engines, string) (v1alpha1.Engine, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		e, err := do(h.engines, r.PathValue("harness"))
		if err != nil {
			h.fail(w, r, err)
			return
		}
		answer(w, http.StatusOK, e)
	}
}

// memoryOwner serves a memory route to the uids that name the place owner alone (MEM-4).
func (h *handler) memoryOwner(owners []int, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), owners) {
			h.fail(w, r, ErrMemoryForbidden)
			return
		}
		next(w, r)
	}
}

// getMemory answers MEMORY.md, or one file of memory/ (MEM-2).
func (h *handler) getMemory(w http.ResponseWriter, r *http.Request) {
	file := v1alpha1.MemoryIndex
	if topic := r.PathValue("topic"); topic != "" {
		file = topic
	}
	bot := r.PathValue("name")
	if _, err := pathOf(file); err != nil {
		h.fail(w, r, err)
		return
	}
	if h.memory == nil {
		h.fail(w, r, h.noMemory(bot))
		return
	}
	f, err := h.memory.File(r.Context(), bot, file)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, f)
}

// editMemory replaces one line (MEM-5).
func (h *handler) editMemory(w http.ResponseWriter, r *http.Request) {
	h.changeMemory(w, r, true)
}

// forgetMemory drops one line (MEM-6).
func (h *handler) forgetMemory(w http.ResponseWriter, r *http.Request) {
	h.changeMemory(w, r, false)
}

func (h *handler) changeMemory(w http.ResponseWriter, r *http.Request, replace bool) {
	var edit v1alpha1.MemoryEdit
	if err := decode(r, &edit); err != nil {
		h.fail(w, r, err)
		return
	}
	if replace && edit.Text == "" {
		h.fail(w, r, fmt.Errorf("%w: an edit carries the line's new text", ErrInvalidRequest))
		return
	}
	if !replace && edit.Text != "" {
		h.fail(w, r, fmt.Errorf("%w: forgetting a line carries no text", ErrInvalidRequest))
		return
	}
	bot := r.PathValue("name")
	if _, err := checkEdit(edit); err != nil {
		h.fail(w, r, err)
		return
	}
	if h.memory == nil {
		h.fail(w, r, h.noMemory(bot))
		return
	}
	if err := h.memory.Change(r.Context(), bot, edit); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// noMemory is the refusal of a daemon that links no workspace provider: a Bot of the place has no
// home, and a name it does not hold is not found.
func (h *handler) noMemory(bot string) error {
	if _, err := h.svc.Object(v1alpha1.KindBot, bot); err != nil {
		return err
	}
	return fmt.Errorf("%w: the daemon links no workspace provider", ErrNoHome)
}
