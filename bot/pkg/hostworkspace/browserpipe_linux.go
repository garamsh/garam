package hostworkspace

import (
	"bufio"
	"encoding/json"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
)

// maxNote bounds what a browser's caller has its runner keep.
const maxNote = 4 << 20

// The requests a browser holds are so many at most, and what is kept of them so large. One past either fails.
const (
	maxHeldRequests = 1000
	maxHeldBytes    = 16 << 20
	// largeRequest is from what size of a request on its body is not kept.
	largeRequest = 64 << 10
)

// refusalID is the number of the runner's own commands, which no caller gives one of its own.
const refusalID = math.MaxInt32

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
	// requests and size are how many of told are requests, and their bytes.
	requests, size int
	note           json.RawMessage
}

// heldEvent is an event that says what the browser waits with or is attached to: request is empty for a page, and
// network is the request's name in the events of the network, where it has one.
type heldEvent struct {
	session, request, network string
	raw                       []byte
}

// pipeMessage is what is read of a message of the DevTools protocol.
type pipeMessage struct {
	ID      int64  `json:"id"`
	Session string `json:"sessionId"`
	Method  string `json:"method"`
	Params  struct {
		Session string `json:"sessionId"`
		Request string `json:"requestId"`
		Network string `json:"networkId"`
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
		err = withScore(browserScore, r.log, func() (err error) {
			browser, err = runBrowser(launch.Argv, string(launch.Egress), BrowserSpec{Hosts: launch.Hosts, Network: r.network})
			return err
		})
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
		theirs, refusal := h.heard(raw)
		caller := h.caller
		h.mu.Unlock()
		if refusal != nil {
			_, _ = h.browser.Write(refusal) // it fails where the browser ended, which the next read finds
		}
		if caller != nil && theirs {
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

// heard notes what a message of the browser's leaves a caller to know of. It reports whether the message is the
// caller's, and answers the command that fails a request the runner keeps no more of. h.mu is held.
func (h *heldPipe) heard(raw []byte) (theirs bool, refusal []byte) {
	var m pipeMessage
	if json.Unmarshal(raw[:len(raw)-1], &m) != nil {
		return true, nil
	}
	if strings.HasPrefix(m.Method, "Network.") {
		// They hold a request's headers and cookies, which no caller asks for. The runner reads one of them alone,
		// of a request its page cancelled.
		if m.Method == "Network.loadingFailed" {
			h.forget(func(e heldEvent) bool { return e.network != "" && e.network == m.Params.Request })
		}
		return false, nil
	}
	switch m.Method {
	case "":
		return m.ID != refusalID, nil
	case "Target.attachedToTarget":
		h.told = append(h.told, heldEvent{session: m.Params.Session, raw: raw})
	case "Target.detachedFromTarget":
		h.forget(func(e heldEvent) bool { return e.session == m.Params.Session })
	case "Fetch.requestPaused":
		// A redirect holds the same request anew.
		h.answered(m.Session, m.Params.Request)
		event := heldEvent{session: m.Session, request: m.Params.Request, network: m.Params.Network, raw: bodiless(raw)}
		if h.requests == maxHeldRequests || h.size+len(event.raw) > maxHeldBytes {
			return false, refusalOf(event)
		}
		h.requests, h.size = h.requests+1, h.size+len(event.raw)
		h.told = append(h.told, event)
	}

	return true, nil
}

// refusalOf is the command that fails the request the browser holds.
func refusalOf(e heldEvent) []byte {
	raw, _ := json.Marshal(map[string]any{
		"id": refusalID, "sessionId": e.session, "method": "Fetch.failRequest",
		"params": map[string]string{"requestId": e.request, "errorReason": "BlockedByClient"},
	})

	return append(raw, 0)
}

// bodiless is the event of a held request without the body the request sends, where it is large. The browser
// has it, and a caller passes a request by where it goes.
func bodiless(raw []byte) []byte {
	if len(raw) < largeRequest {
		return raw
	}
	var event, params, request map[string]json.RawMessage
	if json.Unmarshal(raw[:len(raw)-1], &event) != nil || json.Unmarshal(event["params"], &params) != nil || json.Unmarshal(params["request"], &request) != nil {
		return raw
	}
	delete(request, "postData")
	delete(request, "postDataEntries")
	params["request"], _ = json.Marshal(request)
	event["params"], _ = json.Marshal(params)
	short, err := json.Marshal(event)
	if err != nil {
		return raw
	}

	return append(short, 0)
}

// answered forgets a request the browser held. h.mu is held.
func (h *heldPipe) answered(session, request string) {
	h.forget(func(e heldEvent) bool { return e.request != "" && e.session == session && e.request == request })
}

// forget drops the events that are over. h.mu is held.
func (h *heldPipe) forget(over func(heldEvent) bool) {
	h.told = slices.DeleteFunc(h.told, func(e heldEvent) bool {
		if !over(e) {
			return false
		}
		if e.request != "" {
			h.requests, h.size = h.requests-1, h.size-len(e.raw)
		}
		return true
	})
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
