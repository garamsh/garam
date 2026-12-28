package reference

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// LoginHarness is the one harness the reference place keeps a login for (LOGIN-1).
const LoginHarness = "claude-code"

// loginMessage is what the place's login says of itself: the stand-in engine keeps its login, which
// the daemon does not read (LOGIN-2, bot ADR 0097).
const loginMessage = "the engine keeps its own login, which the daemon does not read"

// login is a harness's login with the reference's stand-in for the engine's own login command: the
// address its next session prints and the code its current session takes. The code lives here alone
// (LOGIN-7). The stand-in writes no login anywhere, and the daemon reads none (LOGIN-4).
type login struct {
	v1alpha1.Login
	nextURL string
	code    string
}

// active says whether a session still runs: starting, waiting for its code or verifying it (LOGIN-4).
func active(session *v1alpha1.LoginSession) bool {
	if session == nil {
		return false
	}
	switch session.State {
	case v1alpha1.SessionStarting, v1alpha1.SessionWaitingForCode, v1alpha1.SessionVerifying:
		return true
	}
	return false
}

// endSessionLocked ends l's running session in state, dropping its code and its address.
func (s *Server) endSessionLocked(l *login, state, message string) {
	l.code = ""
	l.Session.State, l.Session.Message, l.Session.UpdatedAt = state, message, s.now()
	l.Session.URL, l.Session.ExpiresAt = "", nil
	s.changed(v1alpha1.ChangeLogin, l.Harness)
}

// ageLoginsLocked expires a session that waited for its code past its expiresAt (LOGIN-8).
func (s *Server) ageLoginsLocked() {
	now := s.now()
	for _, l := range s.slotsLocked() {
		if l.Session != nil && l.Session.State == v1alpha1.SessionWaitingForCode && !now.Before(*l.Session.ExpiresAt) {
			s.endSessionLocked(l, v1alpha1.SessionExpired, "no code came within 10 minutes")
		}
	}
}

// slotsLocked are the places a session is kept: each login's, and each Bot's own (LOGIN-11). s.mu is
// held.
func (s *Server) slotsLocked() []*login {
	slots := make([]*login, 0, len(s.logins)+len(s.botSlots))
	for _, l := range s.logins {
		slots = append(slots, l)
	}
	for _, l := range s.botSlots {
		slots = append(slots, l)
	}
	return slots
}

// viewLocked is the login as a reader sees it: its own session where one runs, else the running session
// of a Bot, else the latest session ended, with the session of every Bot listed (LOGIN-11, LOGIN-12). The
// sessions are copies, so a later change writes none a reader holds. s.mu is held.
func (s *Server) viewLocked(l *login) v1alpha1.Login {
	out := l.Login
	if l.Harness != LoginHarness {
		return out
	}
	if out.Session != nil {
		own := *out.Session
		out.Session = &own
	}
	for _, bot := range slices.Sorted(maps.Keys(s.botSlots)) {
		if s.botSlots[bot].Session == nil {
			continue
		}
		next := *s.botSlots[bot].Session
		out.BotSessions = append(out.BotSessions, next)
		if active(out.Session) {
			continue
		}
		if active(&next) || out.Session == nil || next.UpdatedAt.After(out.Session.UpdatedAt) {
			out.Session = &next
		}
	}
	return out
}

// withSessionLocked is the login as it answers a request about the session of slot l. s.mu is held.
func (s *Server) withSessionLocked(l *login, slot *login) v1alpha1.Login {
	out := s.viewLocked(l)
	out.Session = nil
	if slot.Session != nil {
		own := *slot.Session
		out.Session = &own
	}
	return out
}

func (s *Server) loginsLocked() []v1alpha1.Login {
	s.ageLoginsLocked()
	logins := make([]v1alpha1.Login, 0, len(s.logins))
	for _, l := range s.logins {
		logins = append(logins, s.viewLocked(l))
	}
	slices.SortFunc(logins, func(a, b v1alpha1.Login) int { return strings.Compare(a.Harness, b.Harness) })
	return logins
}

// loginLocked is the login of the request's harness, or false after answering 404 (LOGIN-1).
func (s *Server) loginLocked(w http.ResponseWriter, r *http.Request) (*login, bool) {
	s.ageLoginsLocked()
	l, ok := s.logins[r.PathValue("harness")]
	if !ok {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "the place keeps no login for this harness")
	}
	return l, ok
}

func (s *Server) listLogins(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.Login]{Items: s.loginsLocked()})
}

func (s *Server) getLogin(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l, ok := s.loginLocked(w, r); ok {
		answer(w, http.StatusOK, s.viewLocked(l))
	}
}

// httpsURL says whether address is one a session may answer: an absolute https URL of at most
// MaxLoginURL bytes (LOGIN-5).
func httpsURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && len(address) <= v1alpha1.MaxLoginURL && u.Scheme == "https" && u.Host != ""
}

// startSession starts a session of the stand-in harness, which prints its address at once (LOGIN-4,
// LOGIN-5).
func (s *Server) startSession(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.loginLocked(w, r)
	if !ok {
		return
	}
	var body v1alpha1.LoginSessionStart
	if data, err := io.ReadAll(r.Body); err != nil || (len(data) > 0 && json.Unmarshal(data, &body) != nil) {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "the body is not a session start")
		return
	}
	// The stand-in's codex answers MethodBrowser with its usual sign-in, as where nothing can listen (LOGIN-14).
	served := body.Method == "" || body.Bot == "" &&
		(body.Method == v1alpha1.MethodConsole && l.Harness == LoginHarness || body.Method == v1alpha1.MethodBrowser && l.Harness == "codex")
	if !served {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "this sign-in has no such method")
		return
	}
	if body.OfBot != "" {
		if body.Bot != "" || body.Account != v1alpha1.OwnAccount {
			fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "a Bot's own login names the account \"own\" and no Bot's workspace")
			return
		}
		// The stand-in login's harness keeps no accounts (ACCT-5).
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "the place keeps no accounts for this harness")
		return
	}
	if body.Bot != "" {
		// The stand-in signs a Bot's workspace in with the same code flow (LOGIN-11).
		switch {
		case body.Account != "" || l.Harness != LoginHarness:
			fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "a Bot's workspace is signed in by claude-code alone, and with no account")
			return
		case s.objects[v1alpha1.KindBot+"/"+body.Bot] == nil:
			fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "the place holds no such Bot")
			return
		}
	}
	if body.Account != "" && body.Account != defaultAccount {
		// The stand-in login's harness keeps no accounts (ACCT-5).
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "the place keeps no accounts for this harness")
		return
	}
	place, slot := l, l
	if body.Bot != "" {
		// A Bot's sign-in has the slot of that Bot, which no other session of the place holds (LOGIN-11).
		slot = s.botSlotLocked(body.Bot)
	}
	if active(slot.Session) {
		fail(w, http.StatusConflict, v1alpha1.ErrLoginInProgress, "a session of this harness is "+slot.Session.State)
		return
	}
	now := s.now()
	// Every session of the stand-in takes a pasted code: it runs no device sign-in (LOGIN-3).
	slot.Session = &v1alpha1.LoginSession{ID: newUUID(), State: v1alpha1.SessionStarting, CreatedAt: now, UpdatedAt: now, Bot: body.Bot, TakesCode: true}
	address := cmp.Or(place.nextURL, "https://login.example/authorize?state="+randomHex(8))
	place.nextURL = ""
	if !httpsURL(address) {
		s.endSessionLocked(slot, v1alpha1.SessionFailed, "the harness's login printed no https address")
		answer(w, http.StatusCreated, s.withSessionLocked(place, slot))
		return
	}
	expires := now.Add(v1alpha1.CodeWait)
	slot.code = randomHex(16)
	slot.Session.State, slot.Session.URL, slot.Session.ExpiresAt = v1alpha1.SessionWaitingForCode, address, &expires
	s.changed(v1alpha1.ChangeLogin, slot.Harness)
	answer(w, http.StatusCreated, s.withSessionLocked(place, slot))
}

// botSlotLocked is the slot of bot's session, made at the first. s.mu is held.
func (s *Server) botSlotLocked(bot string) *login {
	if s.botSlots == nil {
		s.botSlots = map[string]*login{}
	}
	slot, ok := s.botSlots[bot]
	if !ok {
		slot = &login{Login: v1alpha1.Login{Harness: LoginHarness, State: v1alpha1.LoginUnknown}}
		s.botSlots[bot] = slot
	}
	return slot
}

// answerCode hands the stand-in engine's login the code of its current session, once (LOGIN-6). The
// session ends as the stand-in reports itself signed in or refuses the code, and the login is left as
// it was either way, since the daemon reads none (LOGIN-2, LOGIN-4).
func (s *Server) answerCode(w http.ResponseWriter, r *http.Request) {
	var body v1alpha1.LoginCode
	if err := decode(r, &body); err != nil {
		failWith(w, err)
		return
	}
	if body.Code == "" || len(body.Code) > v1alpha1.MaxLoginCode || strings.ContainsAny(body.Code, "\r\n") {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "a code is one line of 1 to 1024 bytes")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	place, ok := s.loginLocked(w, r)
	if !ok {
		return
	}
	l := place
	if place.Session == nil || place.Session.ID != body.ID {
		// The session of a Bot's own slot.
		for _, slot := range s.botSlots {
			if slot.Session != nil && slot.Session.ID == body.ID {
				l = slot
			}
		}
	}
	if l.Session == nil || l.Session.ID != body.ID || l.Session.State != v1alpha1.SessionWaitingForCode {
		fail(w, http.StatusConflict, v1alpha1.ErrLoginNotWaiting, "no session of this id waits for a code")
		return
	}
	if body.Code != l.code {
		s.endSessionLocked(l, v1alpha1.SessionFailed, "the engine's login refused the code")
		l.Session.Reason = v1alpha1.SessionCodeRefused
		answer(w, http.StatusOK, s.withSessionLocked(place, l))
		return
	}
	s.endSessionLocked(l, v1alpha1.SessionSucceeded, "")
	answer(w, http.StatusOK, s.withSessionLocked(place, l))
}

// cancelSession ends a running session as cancelled; an ended one is left as it is (LOGIN-8). Without a
// bot query it is the session of the place's own login, and with one it is that Bot's, and no other
// (LOGIN-11).
func (s *Server) cancelSession(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.loginLocked(w, r)
	if !ok {
		return
	}
	if bot := r.URL.Query().Get("bot"); bot != "" {
		slot, found := s.botSlots[bot]
		if !found || slot.Session == nil {
			fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "this Bot has no session")
			return
		}
		if active(slot.Session) {
			s.endSessionLocked(slot, v1alpha1.SessionCancelled, "")
		}
		answer(w, http.StatusOK, s.withSessionLocked(l, slot))
		return
	}
	if l.Session == nil {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "this harness has no session")
		return
	}
	if active(l.Session) {
		s.endSessionLocked(l, v1alpha1.SessionCancelled, "")
	}
	answer(w, http.StatusOK, s.viewLocked(l))
}

// SetLoginURL sets the address the stand-in harness prints for harness's next session (LOGIN-5).
func (s *Server) SetLoginURL(harness, address string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.logins[harness]
	if !ok {
		return errors.New("the place keeps no login for this harness")
	}
	l.nextURL = address
	return nil
}

// LoginCode is the code the stand-in engine's login takes for the session waiting for one: the place's
// own where bot is empty, else bot's workspace sign-in (LOGIN-11).
func (s *Server) LoginCode(harness, bot string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ageLoginsLocked()
	l, ok := s.logins[harness]
	if ok && bot != "" {
		l, ok = s.botSlots[bot]
	}
	if !ok || l.Session == nil || l.Session.State != v1alpha1.SessionWaitingForCode {
		return "", errors.New("no session of this harness waits for a code")
	}
	return l.code, nil
}
