package hostworkspace

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"sync"
)

// maxNote bounds what a browser's caller has its runner keep.
const maxNote = 4 << 20

// heldPipe is a browser that a runner runs, and its debugging pipe for one caller after another. To the browser
// they are one that never went. A caller that comes is told again of each page the browser is attached to and of
// each request it holds, since what the one before did not read is lost with it.
type heldPipe struct {
	browser *Browser
	launch  runnerBrowser
	// turn is held by the caller at the pipe, and out by who writes to it.
	turn, out sync.Mutex

	mu     sync.Mutex
	caller net.Conn
	told   []heldEvent
	note   json.RawMessage
}

// heldEvent is an event that says what the browser waits with or is attached to: request is empty for a page.
type heldEvent struct {
	session, request string
	raw              []byte
}

// pipeMessage is what is read of a message of the DevTools protocol.
type pipeMessage struct {
	Session string `json:"sessionId"`
	Method  string `json:"method"`
	Params  struct {
		Session string `json:"sessionId"`
		Request string `json:"requestId"`
	} `json:"params"`
}

// startBrowser runs the browser of the request. The runner ends once it has.
func (r *runner) startBrowser(w http.ResponseWriter, req *http.Request) {
	var launch runnerBrowser
	if err := json.NewDecoder(req.Body).Decode(&launch); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.run != nil || r.browser != nil || r.ending {
		http.Error(w, "the runner has a sandbox, or ends", http.StatusConflict)
		return
	}
	err := os.Mkdir(string(launch.Egress), 0o700)
	var browser *Browser
	if err == nil {
		browser, err = runBrowser(launch.Argv, string(launch.Egress), BrowserSpec{Hosts: launch.Hosts, Network: r.network})
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	r.browser = &heldPipe{browser: browser, launch: launch}
	go r.browser.read()
	go func() {
		<-browser.Done()
		r.toldOnce.Do(func() { close(r.told) })
	}()
	w.WriteHeader(http.StatusNoContent)
}

// ofBrowser answers a call about the browser, and 409 where there is none.
func (r *runner) ofBrowser(call func(http.ResponseWriter, *http.Request, *heldPipe)) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		browser := r.browser
		r.mu.Unlock()
		if browser == nil {
			http.Error(w, "the runner was given no browser", http.StatusConflict)
			return
		}
		call(w, req, browser)
	}
}

func (h *heldPipe) state() runnerState {
	h.mu.Lock()
	defer h.mu.Unlock()

	return runnerState{PID: h.browser.pid, Browser: &h.launch, Note: h.note}
}

func (h *heldPipe) keep(from io.Reader) error {
	var note json.RawMessage
	if err := json.NewDecoder(from).Decode(&note); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.note = note

	return nil
}

// read hands on what the browser says, until it ends. With no caller it is only noted.
func (h *heldPipe) read() {
	from := bufio.NewReaderSize(h.browser, 1<<20)
	for {
		raw, err := from.ReadBytes(0)
		if err != nil {
			break
		}
		h.out.Lock()
		h.mu.Lock()
		h.heard(raw)
		caller := h.caller
		h.mu.Unlock()
		if caller != nil {
			if _, err := caller.Write(raw); err != nil {
				_ = caller.Close()
			}
		}
		h.out.Unlock()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.caller != nil {
		_ = h.caller.Close()
	}
}

// heard notes what a message of the browser's leaves a caller to know of. h.mu is held.
func (h *heldPipe) heard(raw []byte) {
	var m pipeMessage
	if json.Unmarshal(raw[:len(raw)-1], &m) != nil {
		return
	}
	switch m.Method {
	case "Target.attachedToTarget":
		h.told = append(h.told, heldEvent{session: m.Params.Session, raw: raw})
	case "Target.detachedFromTarget":
		h.told = slices.DeleteFunc(h.told, func(e heldEvent) bool { return e.session == m.Params.Session })
	case "Fetch.requestPaused":
		// A redirect holds the same request anew.
		h.answered(m.Session, m.Params.Request)
		h.told = append(h.told, heldEvent{session: m.Session, request: m.Params.Request, raw: raw})
	}
}

// answered forgets a request the browser held. h.mu is held.
func (h *heldPipe) answered(session, request string) {
	h.told = slices.DeleteFunc(h.told, func(e heldEvent) bool { return e.request != "" && e.session == session && e.request == request })
}

// attach has conn at the pipe, in place of the caller before, until it ends. A command that it did not send
// whole is not the browser's.
func (h *heldPipe) attach(conn net.Conn) {
	defer conn.Close()
	h.mu.Lock()
	if h.caller != nil {
		_ = h.caller.Close()
	}
	h.mu.Unlock()
	h.turn.Lock()
	defer h.turn.Unlock()

	h.out.Lock()
	h.mu.Lock()
	h.caller = conn
	told := slices.Clone(h.told)
	h.mu.Unlock()
	for _, event := range told {
		if _, err := conn.Write(event.raw); err != nil {
			break // its commands end too
		}
	}
	h.out.Unlock()

	from := bufio.NewReader(conn)
	for {
		raw, err := from.ReadBytes(0)
		if err != nil {
			break
		}
		var m pipeMessage
		if json.Unmarshal(raw[:len(raw)-1], &m) == nil && (m.Method == "Fetch.continueRequest" || m.Method == "Fetch.failRequest") {
			h.mu.Lock()
			h.answered(m.Session, m.Params.Request)
			h.mu.Unlock()
		}
		if _, err := h.browser.Write(raw); err != nil {
			break
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.caller == conn {
		h.caller = nil
	}
}
