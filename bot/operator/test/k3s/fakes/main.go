// Command fakes stands in for the two services a Bot's turn needs beside the reference server: garam's
// chat, and a model API that speaks the Anthropic Messages API, so no run reaches a real model. It serves
// both over TLS on --listen, and the test drives it on --control, which is plain HTTP. It runs on the
// test's own cluster and no release carries it.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	// lease is how long a turn is held by whoever was handed it, and handOuts how often it is handed out.
	lease    = 30 * time.Second
	handOuts = 3
	// longPoll is how long a poll with no turn waits before it answers 204.
	longPoll = 10 * time.Second
	// modelPath is the one path the model answers at: its basePath, /api, before the API's own.
	modelPath = "/api/v1/messages"
	// conversation is the one a turn is of where the test names no other, as garam names one of a person and
	// a bot.
	conversation = "conversation-of-the-tester"
	// command is what a turn writes before a command the model is to have run.
	command = "run-command: "
	// The Messages API's names the model repeats.
	keyType  = "type"
	keyIndex = "index"
	text     = "text"
	toolUse  = "tool_use"
)

// turn is one message of the tester, and what the Bot answered it.
type turn struct {
	ID   string `json:"id"`
	Body string `json:"body"`
	// Conversation is the one the turn is of.
	Conversation string          `json:"conversation"`
	Reply        json.RawMessage `json:"reply,omitempty"`
	outs         int
	until        time.Time
}

// call is one request the model was sent. It holds no header's value.
type call struct {
	Path  string   `json:"path"`
	Model string   `json:"model"`
	KeyOK bool     `json:"keyOk"`
	Tools []string `json:"tools"`
	// Agent is the caller's User-Agent, which tells one engine's calls from another's.
	Agent string `json:"agent"`
	// Shape is the request's messages from the newest back, each as its role, the types of its blocks and
	// the commands written in them, which a failed run is read from.
	Shape []string `json:"shape"`
}

type fakes struct {
	key   string
	mu    sync.Mutex
	turns []*turn
	calls []call
	// refusing has the model answer every request as one whose key it does not take.
	refusing bool
	// other is every request neither service knows, so a run shows what was asked of them.
	other []string
}

func main() {
	listen := flag.String("listen", ":443", "address of the chat and the model, over TLS")
	control := flag.String("control", ":8080", "address the test drives the fakes on")
	cert := flag.String("cert", "/tls/tls.crt", "certificate")
	key := flag.String("key", "/tls/tls.key", "the certificate's key")
	flag.Parse()
	f := &fakes{key: os.Getenv("MODEL_KEY")}
	if f.key == "" {
		log.Fatal("MODEL_KEY is required")
	}
	go func() {
		server := &http.Server{Addr: *control, Handler: f.control(), ReadHeaderTimeout: lease}
		log.Fatal(server.ListenAndServe())
	}()
	log.Fatal((&http.Server{Addr: *listen, Handler: f, ReadHeaderTimeout: lease}).ListenAndServeTLS(*cert, *key))
}

// control serves POST /say, whose body is a message of the tester in the conversation the query names,
// GET /seen, and POST and DELETE /refuse, between which the model refuses its key.
func (f *fakes) control() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /say", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		t := &turn{ID: fmt.Sprintf("turn-%d", len(f.turns)+1), Body: string(body), Conversation: conversation}
		if named := r.URL.Query().Get("conversation"); named != "" {
			t.Conversation = named
		}
		f.turns = append(f.turns, t)
		_, _ = io.WriteString(w, t.ID)
	})
	refuse := func(refusing bool) http.HandlerFunc {
		return func(http.ResponseWriter, *http.Request) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.refusing = refusing
		}
	}
	mux.HandleFunc("POST /refuse", refuse(true))
	mux.HandleFunc("DELETE /refuse", refuse(false))
	mux.HandleFunc("GET /seen", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		answer(w, map[string]any{"turns": f.turns, "calls": f.calls, "other": f.other})
	})

	return mux
}

func (f *fakes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/chat"):
		f.poll(w, r)
	case r.Method == http.MethodPost && strings.Contains(path, "/chat/turns/") && strings.HasSuffix(path, "/reply"):
		f.reply(w, r)
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/chat/forgets"):
		answer(w, map[string]any{"conversations": []string{}, "nextPageToken": ""})
	case r.Method == http.MethodPut && strings.HasSuffix(path, "/presence"):
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && path == modelPath:
		f.message(w, r)
	case r.Method == http.MethodPost && path == modelPath+"/count_tokens":
		answer(w, map[string]any{"input_tokens": 1})
	default:
		f.mu.Lock()
		f.other = append(f.other, r.Method+" "+path)
		f.mu.Unlock()
		http.NotFound(w, r)
	}
}

// poll hands out the oldest turn with no answer whose lease is over.
func (f *fakes) poll(w http.ResponseWriter, r *http.Request) {
	for end := time.Now().Add(longPoll); time.Now().Before(end) && r.Context().Err() == nil; time.Sleep(time.Second) {
		f.mu.Lock()
		for _, t := range f.turns {
			if t.Reply != nil || t.outs == handOuts || time.Now().Before(t.until) {
				continue
			}
			t.outs++
			t.until = time.Now().Add(lease)
			f.mu.Unlock()
			answer(w, map[string]any{
				"cursor": fmt.Sprintf("%s-%d", t.ID, t.outs),
				// A run's name is letters, digits and '-', as the connector takes it.
				"turn": map[string]any{
					"id": t.ID, "sender": "tester", "contextId": t.Conversation, "body": t.Body,
					"run": fmt.Sprintf("%s-%d", t.ID, t.outs),
				},
			})

			return
		}
		f.mu.Unlock()
	}
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakes) reply(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil || !json.Valid(body) {
		http.Error(w, "the reply is not JSON", http.StatusBadRequest)
		return
	}
	parts := strings.Split(r.URL.Path, "/")
	id := parts[len(parts)-2]
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range f.turns {
		if t.ID == id {
			t.Reply = body
			answer(w, map[string]any{})

			return
		}
	}
	http.NotFound(w, r)
}

// block is a content block of a message, of the fields the model reads.
type block struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Content json.RawMessage `json:"content"`
}

// blocks reads a message's content, which is a string or a list of blocks.
func blocks(content json.RawMessage) []block {
	var plain string
	if json.Unmarshal(content, &plain) == nil {
		return []block{{Type: text, Text: plain}}
	}
	var list []block
	_ = json.Unmarshal(content, &list)

	return list
}

// request is a Messages request, of the fields the model reads.
type request struct {
	Model    string `json:"model"`
	Stream   bool   `json:"stream"`
	Messages []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"messages"`
	Tools []struct {
		Name   string `json:"name"`
		Schema struct {
			Properties map[string]any `json:"properties"`
		} `json:"input_schema"`
	} `json:"tools"`
}

// asked is what the model's answer is to: the blocks of the messages after the last one the model said,
// since a harness may put messages of its own after the person's.
func asked(req request) []block {
	var after []block
	for i := len(req.Messages) - 1; i >= 0 && req.Messages[i].Role != "assistant"; i-- {
		after = append(blocks(req.Messages[i].Content), after...)
	}

	return after
}

// shape says how the newest messages of req are made up, and no more of their text than the commands.
func shape(req request) []string {
	var out []string
	for i := len(req.Messages) - 1; i >= 0 && len(out) < 8; i-- {
		var line strings.Builder
		line.WriteString(req.Messages[i].Role)
		for _, b := range blocks(req.Messages[i].Content) {
			line.WriteString(" " + b.Type)
			for _, part := range strings.Split(b.Text, command)[1:] {
				cmd, _, _ := strings.Cut(part, "\n")
				fmt.Fprintf(&line, " [%.40s]", cmd)
			}
		}
		out = append(out, line.String())
	}

	return out
}

// next is the model's one block for req: a call of the tool that takes a command where it is asked for one
// to be run, what that command answered where it is given a tool's result, and a line else.
func next(req request) (map[string]any, string) {
	run := ""
	for _, b := range asked(req) {
		if b.Type == "tool_result" {
			answers := blocks(b.Content)
			out := make([]string, 0, len(answers))
			for _, c := range answers {
				out = append(out, c.Text)
			}

			return map[string]any{keyType: text, text: "ran: " + strings.Join(out, "\n")}, "end_turn"
		}
		if _, after, found := strings.Cut(b.Text, command); found {
			run, _, _ = strings.Cut(after, "\n")
		}
	}
	for _, tool := range req.Tools {
		if _, takes := tool.Schema.Properties["command"]; takes && run != "" {
			return map[string]any{
				keyType: toolUse, "id": fmt.Sprintf("toolu_%d", time.Now().UnixNano()), "name": tool.Name,
				"input": map[string]any{"command": run},
			}, toolUse
		}
	}

	return map[string]any{keyType: text, text: "fake: done"}, "end_turn"
}

func (f *fakes) message(w http.ResponseWriter, r *http.Request) {
	var req request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "the request is not JSON", http.StatusBadRequest)
		return
	}
	seen := call{
		Path: r.URL.Path, Model: req.Model, Agent: r.UserAgent(),
		KeyOK: r.Header.Get("X-Api-Key") == f.key || r.Header.Get("Authorization") == "Bearer "+f.key,
	}
	for _, tool := range req.Tools {
		seen.Tools = append(seen.Tools, tool.Name)
	}
	f.mu.Lock()
	seen.Shape = shape(req)
	f.calls = append(f.calls, seen)
	refusing := f.refusing
	f.mu.Unlock()
	if !seen.KeyOK || refusing {
		http.Error(w, "the request carries no key of this model", http.StatusUnauthorized)
		return
	}
	content, stop := next(req)
	usage := map[string]any{"input_tokens": 1, "output_tokens": 1}
	// Each message has its own id: Claude Code joins messages of one id, which puts an answer into the one
	// before it and leaves a tool's old result as what is asked about.
	message := map[string]any{
		"id": fmt.Sprintf("msg_%d", time.Now().UnixNano()), keyType: "message", "role": "assistant", "model": req.Model,
		"content": []any{content}, "stop_reason": stop, "usage": usage,
	}
	if !req.Stream {
		answer(w, message)
		return
	}
	stream(w, message, content, stop, usage)
}

// stream writes message as the API's events do: its one block empty, then filled by one delta.
func stream(w http.ResponseWriter, message, content map[string]any, stop string, usage map[string]any) {
	w.Header().Set("Content-Type", "text/event-stream")
	event := func(name string, data map[string]any) {
		data["type"] = name
		encoded, _ := json.Marshal(data)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, encoded)
	}
	start := maps.Clone(message)
	start["content"], start["stop_reason"] = []any{}, nil
	empty := map[string]any{keyType: text, text: ""}
	delta := map[string]any{keyType: "text_delta", text: content[text]}
	if content[keyType] == toolUse {
		input, _ := json.Marshal(content["input"])
		empty = map[string]any{keyType: toolUse, "id": content["id"], "name": content["name"], "input": map[string]any{}}
		delta = map[string]any{keyType: "input_json_delta", "partial_json": string(input)}
	}
	event("message_start", map[string]any{"message": start})
	event("content_block_start", map[string]any{keyIndex: 0, "content_block": empty})
	event("content_block_delta", map[string]any{keyIndex: 0, "delta": delta})
	event("content_block_stop", map[string]any{keyIndex: 0})
	event("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop}, "usage": usage})
	event("message_stop", map[string]any{})
}

func answer(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}
