// Package agentserver serves the agent interface, v1alpha1 (api/agent/v1alpha1), for one harness: the
// HTTP server every adapter in a workspace runs, holding one session at a time, its tasks and its
// events, and leaving how a task runs to the harness it is given.
package agentserver

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/harnessproxy"
)

// Harness is what a Server runs a session's tasks with: one adapter's harness.
type Harness interface {
	// Info is what GET .../info answers (INFO-1). Its Services are the only ones a session may name
	// (SVC-2).
	Info() v1alpha1.Info
	// Check refuses, with 400 invalid, a spec that passes v1alpha1.CheckSession but that this
	// harness cannot take, such as model.userLogin where it has no login to use (MODEL-1).
	Check(spec v1alpha1.SessionSpec) error
	// Start begins a session of spec. An error is answered 500 internal with its message, which
	// carries no credential.
	Start(spec v1alpha1.SessionSpec) (Session, error)
}

// TaskChecker is a Harness that refuses, with 400 invalid, a task that passes TaskRequest.Check but
// that it cannot take.
type TaskChecker interface {
	CheckTask(task v1alpha1.TaskRequest) error
}

// Session is one session of a harness.
type Session interface {
	// Run gives the harness one task and returns how it ended, reporting what the harness does
	// through emit, an event at a time, without its sequence number or task. The Server runs one
	// task at a time and starts the next only once Run has returned. ctx ends when the caller stops
	// the task or deletes the session, and Run then returns once the harness has stopped.
	Run(ctx context.Context, task v1alpha1.TaskRequest, emit func(v1alpha1.Event)) (v1alpha1.Outcome, string)
	// Forget removes what the workspace holds of the conversation name: the harness's records of it,
	// the adapter's and its worktree (CONV-3). A conversation it holds nothing of is no error. The
	// Server calls it as it calls Run, never while a task runs, and only for a session with a home.
	Forget(ctx context.Context, conversation string) error
	// Close ends the session, after its last Run has returned, and releases what it holds.
	Close()
}

// settleKey keys, in the context a Run is given, what Settle calls.
type settleKey struct{}

// Settle says, from inside a Run and of ctx, its context, whether the task has its answer while Run
// goes on. A stop that comes while it has ends Run as any stop does, and the task is reported as Run
// returns it, not as stopped. A harness that goes on to another turn takes it back.
func Settle(ctx context.Context, settled bool) {
	if settle, ok := ctx.Value(settleKey{}).(func(bool)); ok {
		settle(settled)
	}
}

// causeKey keys, in the context a Run is given, what Caused calls.
type causeKey struct{}

// Caused says, from inside a Run and of ctx, its context, what made the task fail. It is reported
// only where Run then returns that it failed (EVT-4). A later call takes the place of an earlier one,
// and the empty cause takes it back.
func Caused(ctx context.Context, cause v1alpha1.Cause) {
	if caused, ok := ctx.Value(causeKey{}).(func(v1alpha1.Cause)); ok {
		caused(cause)
	}
}

// ResultSaver is a Session that knows where its harness saves what calls answered.
type ResultSaver interface {
	// ResultDirs are those directories, absolute and clean (STEP-2).
	ResultDirs() []string
}

// Ender is a Session whose runs may leave processes behind.
type Ender interface {
	// EndLeft ends what the last run left and answers an error that names what is left of it, nil once
	// nothing is. The Server calls it once Run has returned and once the session is closed, each time
	// again until it answers nil. No other run, no forget and no new session begins before that (LEFT-1).
	EndLeft() error
}

// Bounded is an Ender whose next run does not wait without end for what is left: after LeftWithin
// the run fails, without the harness having heard of its task, while EndLeft is called on.
type Bounded interface {
	Ender
	LeftWithin() time.Duration
	// LeftReason is the reason such a run fails with. It is called while EndLeft may be running.
	LeftReason() string
}

// endAgain is how long the Server waits before it asks an Ender again.
const endAgain = time.Second

// giveUp is how long something may be left before the Server ends its sandbox (Config.EndAll).
const giveUp = 5 * time.Minute

// Config is what a Server is made of besides its harness.
type Config struct {
	// Token returns the content of the file holding the adapter's bearer token. It is called for
	// each request (AUTH-1). Nil reads v1alpha1.TokenPath.
	Token func() ([]byte, error)
	// EndAll ends this process and with it every other of its sandbox. It is called where what a task
	// started does not end for giveUp. Nil, others would run on, and the session's state alone says it.
	EndAll func()
	// Log receives what the server reports of itself, never a token or a header. Nil discards.
	Log *slog.Logger
}

// Server is an http.Handler serving agent/v1alpha1 for one workspace.
type Server struct {
	harness Harness
	cfg     Config

	mu      sync.Mutex
	session *session
	// changed is closed and replaced whenever an event is added, waking every events read.
	changed chan struct{}
	// gone is closed when nothing is left of the most recent run or forget, of whichever session, so
	// the next waits for it.
	gone chan struct{}
}

type session struct {
	id      string
	spec    v1alpha1.SessionSpec
	harness Session
	tasks   map[string]v1alpha1.TaskRequest
	// running is the running task's identifier, and stop ends its run.
	running string
	stop    context.CancelFunc
	// before is closed once the running task's turn has come: nothing is left of what was before it.
	before chan struct{}
	// settled is whether the running task has its answer (Settle).
	settled bool
	// last is closed when the most recent run has returned, so the session's end waits for it.
	last   chan struct{}
	events []v1alpha1.Event
	// held is how many bytes of calls' inputs and outputs events hold, and forgotten how many of the
	// oldest events hold none any more.
	held      int
	forgotten int
}

// New returns a Server running harness.
func New(harness Harness, cfg Config) *Server {
	if cfg.Token == nil {
		cfg.Token = func() ([]byte, error) { return os.ReadFile(v1alpha1.TokenPath) }
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}

	gone := make(chan struct{})
	close(gone)

	return &Server{harness: harness, cfg: cfg, changed: make(chan struct{}), gone: gone}
}

// ServeHTTP serves one request.
func (a *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !a.authorized(r) {
		refuse(w, http.StatusUnauthorized, v1alpha1.CodeUnauthorized, "the request does not carry the workspace's token")
		return
	}
	parts, ok := strings.CutPrefix(r.URL.Path, v1alpha1.PathPrefix)
	p := strings.Split(parts, "/")
	switch {
	case !ok:
		refuse(w, http.StatusNotFound, v1alpha1.CodeNotFound, "no operation at "+r.Method+" "+r.URL.Path)
	case len(p) == 1 && p[0] == "info" && r.Method == http.MethodGet:
		answer(w, http.StatusOK, a.harness.Info())
	case len(p) == 2 && p[0] == "sessions":
		a.serveSession(w, r, p[1])
	case len(p) == 3 && p[0] == "sessions" && p[2] == "tasks" && r.Method == http.MethodPost:
		a.postTask(w, r, p[1])
	case len(p) == 5 && p[0] == "sessions" && p[2] == "tasks" && p[4] == "stop" && r.Method == http.MethodPost:
		a.stopTask(w, p[1], p[3])
	case len(p) == 3 && p[0] == "sessions" && p[2] == "events" && r.Method == http.MethodGet:
		a.events(w, r, p[1])
	case len(p) == 5 && p[0] == "sessions" && p[2] == "conversations" && p[4] == "forget" && r.Method == http.MethodPost:
		a.forget(w, r, p[1], p[3])
	default:
		refuse(w, http.StatusNotFound, v1alpha1.CodeNotFound, "no operation at "+r.Method+" "+r.URL.Path)
	}
}

// authorized reads the token file anew, so a token the caller has replaced is the one taken.
func (a *Server) authorized(r *http.Request) bool {
	want, err := a.cfg.Token()
	want = bytes.TrimSpace(want)
	if err != nil || len(want) == 0 {
		return false
	}
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")

	return ok && subtle.ConstantTimeCompare([]byte(got), want) == 1
}

func (a *Server) serveSession(w http.ResponseWriter, r *http.Request, id string) {
	switch r.Method {
	case http.MethodPut:
		var spec v1alpha1.SessionSpec
		if !decode(w, r, &spec) {
			return
		}
		err := errors.Join(v1alpha1.CheckSession(id, spec), v1alpha1.CheckPresented(spec, a.harness.Info().Services))
		if err == nil {
			err = a.harness.Check(spec)
		}
		if err != nil {
			refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, err.Error())
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		switch {
		case a.session == nil && a.ending():
			refuse(w, http.StatusConflict, v1alpha1.CodeBusy, "a process an ended task started still runs")
		case a.session == nil:
			started, err := a.harness.Start(spec)
			if err != nil {
				// A harness's error may hold what its program printed.
				said := harnessproxy.Redact(err.Error())
				a.cfg.Log.Error("a session cannot start", "session", id, "error", said)
				refuse(w, http.StatusInternalServerError, v1alpha1.CodeInternal, "the session cannot start: "+said)
				return
			}
			a.session = &session{id: id, spec: spec, harness: started, tasks: map[string]v1alpha1.TaskRequest{}}
			answer(w, http.StatusCreated, a.describe(a.session))
		case a.session.id != id:
			refuse(w, http.StatusConflict, v1alpha1.CodeBusy, "session "+a.session.id+" lives")
		case !reflect.DeepEqual(a.session.spec, spec):
			refuse(w, http.StatusConflict, v1alpha1.CodeConflict, "session "+id+" holds another spec")
		default:
			answer(w, http.StatusOK, a.describe(a.session))
		}
	case http.MethodGet:
		a.mu.Lock()
		defer a.mu.Unlock()
		if s := a.find(w, id); s != nil {
			answer(w, http.StatusOK, a.describe(s))
		}
	case http.MethodDelete:
		a.deleteSession(r.Context(), id)
		w.WriteHeader(http.StatusNoContent)
	default:
		refuse(w, http.StatusNotFound, v1alpha1.CodeNotFound, "no operation at "+r.Method+" "+r.URL.Path)
	}
}

// deleteSession ends the session id and returns once nothing of it is left, or ctx has ended.
func (a *Server) deleteSession(ctx context.Context, id string) {
	a.mu.Lock()
	s := a.session
	if s == nil || s.id != id {
		a.mu.Unlock()
		return
	}
	a.session = nil
	if s.stop != nil {
		s.stop()
	}
	last, previous, gone := s.last, a.gone, make(chan struct{})
	a.gone = gone
	a.wake()
	a.mu.Unlock()
	go func() {
		defer close(gone)
		if last != nil {
			<-last
		}
		s.harness.Close()
		<-previous
		// Closing ends a harness the session kept, and what that one started is left then.
		a.endLeft(s)
	}()
	select {
	case <-gone:
	case <-ctx.Done():
	}
}

func (a *Server) postTask(w http.ResponseWriter, r *http.Request, id string) {
	var task v1alpha1.TaskRequest
	if !decode(w, r, &task) {
		return
	}
	if err := task.Check(); err != nil {
		refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, err.Error())
		return
	}
	if checker, ok := a.harness.(TaskChecker); ok {
		if err := checker.CheckTask(task); err != nil {
			refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, err.Error())
			return
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.find(w, id)
	if s == nil {
		return
	}
	if s.spec.Home != nil {
		if err := task.CheckHome(); err != nil {
			refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, err.Error())
			return
		}
	}
	if s.spec.Home == nil && task.Conversation != "" {
		// Without a home the session is one conversation, which a name would be mixed into.
		refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, "a task names a conversation and the session has no home")
		return
	}
	if earlier, ok := s.tasks[task.ID]; ok {
		if !earlier.Same(task) {
			refuse(w, http.StatusConflict, v1alpha1.CodeConflict, "task "+task.ID+" holds another body")
			return
		}
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if s.running != "" {
		refuse(w, http.StatusConflict, v1alpha1.CodeBusy, "task "+s.running+" runs")
		return
	}
	// The environment and what was said earlier are the running task's alone, never kept with the
	// session's tasks (ENV-2, CONV-4).
	kept := task
	kept.Environment, kept.Earlier = nil, ""
	s.tasks[task.ID] = kept
	s.running, s.settled = task.ID, false
	ctx, stop := context.WithCancel(context.Background())
	s.stop = stop
	previous := a.gone
	s.before = previous
	a.gone, s.last = make(chan struct{}), make(chan struct{})
	go a.run(ctx, s, task, previous, s.last, a.gone)
	w.WriteHeader(http.StatusAccepted)
}

// forget removes a conversation (CONV-3), in the order of the session's tasks: a task given while it
// runs starts once it is done. It is refused while a task runs, which may be the conversation's own.
func (a *Server) forget(w http.ResponseWriter, r *http.Request, id, conversation string) {
	if err := v1alpha1.CheckConversation(conversation); err != nil {
		refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, err.Error())
		return
	}
	a.mu.Lock()
	s := a.find(w, id)
	if s == nil {
		a.mu.Unlock()
		return
	}
	if s.running != "" {
		refuse(w, http.StatusConflict, v1alpha1.CodeBusy, "task "+s.running+" runs")
		a.mu.Unlock()
		return
	}
	previous, done, gone := a.gone, make(chan struct{}), make(chan struct{})
	s.last, a.gone = done, gone
	a.mu.Unlock()
	defer close(gone)
	defer close(done)
	<-previous
	if s.spec.Home == nil {
		// No task of the session named a conversation, and it has no home that could hold one.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := s.harness.Forget(r.Context(), conversation); err != nil {
		said := harnessproxy.Redact(err.Error())
		a.cfg.Log.Error("a conversation could not be forgotten", "error", said)
		refuse(w, http.StatusInternalServerError, v1alpha1.CodeInternal, "the conversation could not be forgotten: "+said)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *Server) stopTask(w http.ResponseWriter, id, task string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.find(w, id)
	if s == nil {
		return
	}
	if _, ok := s.tasks[task]; !ok {
		refuse(w, http.StatusNotFound, v1alpha1.CodeNotFound, "no task "+task)
		return
	}
	if s.running == task {
		s.stop()
		// A task that has its answer ends as its Run says it did, once the harness has stopped.
		if !s.settled {
			s.running = ""
			a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventTaskDone, Outcome: v1alpha1.OutcomeStopped, Reason: "stopped by the caller"})
		}
	}
	w.WriteHeader(http.StatusAccepted)
}

// run gives the harness the task and reports what it does. previous is the run before, of which
// nothing is to be left: two runs on one conversation would corrupt it, and a process of the one
// would act as the other's. returned is closed once the harness has returned, and gone once nothing
// it started is left.
func (a *Server) run(ctx context.Context, s *session, task v1alpha1.TaskRequest, previous, returned, gone chan struct{}) {
	defer close(gone)
	var late <-chan time.Time
	bounded, ok := s.harness.(Bounded)
	if ok {
		late = time.After(bounded.LeftWithin())
	}
	select {
	case <-previous:
	case <-ctx.Done():
	case <-late:
		a.done(s, task.ID, v1alpha1.Event{Outcome: v1alpha1.OutcomeFailed, Reason: bounded.LeftReason()})
		close(returned)
		<-previous
		return
	}
	// A stop or a delete before the harness started leaves nothing to run.
	if ctx.Err() != nil {
		close(returned)
		<-previous
		return
	}
	a.runTask(ctx, s, task)
	close(returned)
	a.endLeft(s)
}

// endLeft returns once nothing the last run of s started is left.
func (a *Server) endLeft(s *session) {
	ender, ok := s.harness.(Ender)
	if !ok {
		return
	}
	begun := time.Now()
	for told := false; ; time.Sleep(endAgain) {
		err := ender.EndLeft()
		if err == nil {
			return
		}
		if !told {
			a.cfg.Log.Warn("what a task started does not end, and nothing begins before it has", "session", s.id, "left", err)
			told = true
		}
		if a.cfg.EndAll != nil && time.Since(begun) >= giveUp {
			a.cfg.Log.Error("what a task started does not end: end the sandbox", "session", s.id, "left", err)
			a.cfg.EndAll()
		}
	}
}

// runTask is run's part between the run before and the end of what this one left.
func (a *Server) runTask(ctx context.Context, s *session, task v1alpha1.TaskRequest) {
	emit := func(e v1alpha1.Event) {
		a.mu.Lock()
		defer a.mu.Unlock()
		// An event of a task that was stopped, or of a session that was deleted, is not reported.
		if s.running == task.ID && a.session == s {
			e.Task = task.ID
			a.add(s, e)
		}
	}
	settle := func(settled bool) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if s.running == task.ID && a.session == s {
			s.settled = settled
		}
	}
	// Run calls Caused from its own goroutine, so cause needs no lock.
	var cause v1alpha1.Cause
	run := context.WithValue(context.WithValue(ctx, settleKey{}, settle), causeKey{}, func(c v1alpha1.Cause) { cause = c })
	outcome, reason := s.harness.Run(run, task, emit)
	if outcome != v1alpha1.OutcomeFailed {
		cause = ""
	}

	a.done(s, task.ID, v1alpha1.Event{Outcome: outcome, Reason: reason, Cause: cause})
}

// done ends the running task with end, unless it was stopped or its session deleted.
func (a *Server) done(s *session, task string, end v1alpha1.Event) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s.running != task || a.session != s {
		return
	}
	s.running = ""
	end.Task, end.Type = task, v1alpha1.EventTaskDone
	a.add(s, end)
}

func (a *Server) events(w http.ResponseWriter, r *http.Request, id string) {
	after, wait, err := eventsQuery(r)
	if err != nil {
		refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, err.Error())
		return
	}
	deadline := time.After(time.Duration(wait) * time.Second)
	for {
		a.mu.Lock()
		s := a.find(w, id)
		if s == nil {
			a.mu.Unlock()
			return
		}
		page := v1alpha1.PageAfter(s.events, after)
		changed := a.changed
		a.mu.Unlock()
		if len(page.Events) > 0 || wait == 0 {
			answer(w, http.StatusOK, page)
			return
		}
		select {
		case <-changed:
		case <-deadline:
			wait = 0
		case <-r.Context().Done():
			return
		}
	}
}

func eventsQuery(r *http.Request) (after uint64, wait int, err error) {
	q := r.URL.Query()
	wait = v1alpha1.MaxWait
	if v := q.Get("after"); v != "" {
		if after, err = strconv.ParseUint(v, 10, 64); err != nil {
			return 0, 0, fmt.Errorf("after %q is not a sequence number", v)
		}
	}
	if v := q.Get("wait"); v != "" {
		if wait, err = strconv.Atoi(v); err != nil || wait < 0 || wait > v1alpha1.MaxWait {
			return 0, 0, fmt.Errorf("wait %q is not 0 to %d", v, v1alpha1.MaxWait)
		}
	}

	return after, wait, nil
}

// find returns the session id, or answers 404 and returns nil. The caller holds a.mu.
func (a *Server) find(w http.ResponseWriter, id string) *session {
	if a.session == nil || a.session.id != id {
		refuse(w, http.StatusNotFound, v1alpha1.CodeNotFound, "no session "+id)
		return nil
	}

	return a.session
}

// add appends e to s's events, numbered, as the events it is told in (STEP-3). The caller holds
// a.mu.
func (a *Server) add(s *session, e v1alpha1.Event) {
	for _, e := range v1alpha1.Fit(e) {
		e.Seq = uint64(len(s.events)) + 1
		s.events = append(s.events, e)
		s.held += heldBy(e)
	}
	s.forget()
	a.wake()
}

// maxHeld bounds the calls' inputs and outputs a session keeps in memory, over all its events.
const maxHeld = 8 << 20

// heldBy is how many bytes of a call's input and output e holds.
func heldBy(e v1alpha1.Event) int {
	switch {
	case e.Call != nil:
		return len(e.Call.Input)
	case e.Result != nil:
		return len(e.Result.Output)
	case e.Update != nil:
		return len(e.Update.Input) + len(e.Update.Output)
	}

	return 0
}

// forget leaves out the oldest calls' inputs and outputs while the session holds more than maxHeld
// of them. The events, their order and their words stay, and each says the size of what it held. An
// event already read by a page is not changed under it: the member is replaced.
func (s *session) forget() {
	for ; s.held > maxHeld && s.forgotten < len(s.events); s.forgotten++ {
		e := &s.events[s.forgotten]
		size := heldBy(*e)
		if size == 0 {
			continue
		}
		s.held -= size
		switch {
		case e.Call != nil:
			call := *e.Call
			call.Input, call.InputBytes = nil, sizeBefore(call.Input, call.InputBytes)
			e.Call = &call
		case e.Result != nil:
			result := *e.Result
			result.Output, result.OutputCut = "", leftOut(result.Output, result.OutputCut)
			e.Result = &result
		default:
			update := *e.Update
			update.Input, update.InputBytes = nil, sizeBefore(update.Input, update.InputBytes)
			update.Output, update.OutputCut = "", leftOut(update.Output, update.OutputCut)
			e.Update = &update
		}
	}
}

// sizeBefore is the size an input had before anything of it was left out.
func sizeBefore(input json.RawMessage, before int) int {
	if before > 0 {
		return before
	}

	return len(input)
}

// leftOut says that the whole of output is left out, or leaves cut as it is where there is none.
func leftOut(output string, cut *v1alpha1.Cut) *v1alpha1.Cut {
	switch {
	case cut != nil:
		return &v1alpha1.Cut{Bytes: cut.Bytes}
	case output == "":
		return nil
	}

	return &v1alpha1.Cut{Bytes: len(output)}
}

func (a *Server) wake() {
	close(a.changed)
	a.changed = make(chan struct{})
}

// ending is whether something is left of the most recent run or forget. The caller holds a.mu.
func (a *Server) ending() bool { return !closed(a.gone) }

func closed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// describe is s as an answer names it. The caller holds a.mu.
func (a *Server) describe(s *session) v1alpha1.Session {
	state := v1alpha1.SessionIdle
	switch {
	case s.running != "" && closed(s.before):
		state = v1alpha1.SessionWorking
	case a.ending():
		state = v1alpha1.SessionEnding
	}

	var results []string
	if saving, ok := s.harness.(ResultSaver); ok {
		results = saving.ResultDirs()
	}

	return v1alpha1.Session{ID: s.id, Spec: s.spec, State: state, Task: s.running, ResultDirs: results}
}

// decode reads the body into v, refusing a member v does not name, or answers 400 and reports
// false.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	err := d.Decode(v)
	if err == nil && d.More() {
		err = errors.New("more than one JSON value")
	}
	if err != nil {
		refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, "the body: "+err.Error())
		return false
	}

	return true
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	// A page is bounded as encoded (EVT-3), and HTML's characters would have six bytes each.
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(body)
}

func refuse(w http.ResponseWriter, status int, code v1alpha1.Code, message string) {
	answer(w, status, v1alpha1.ErrorBody{Error: code, Message: message})
}
