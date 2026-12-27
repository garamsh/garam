package bot

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

// The configurations a host of an assignment refuses at start.
var (
	errHostingSources   = errors.New("--hosting-url and --bots-dir are two sources of Bots; give one")
	errHostingNamespace = errors.New("--hosting-url takes its namespace from the assignment; give no --namespace")
	errFileBindings     = errors.New("--binding-credential-dir is for the Bots --hosting-url assigns; give no --bot-file")
	errNoHostingFiles   = errors.New("--hosting-url needs --hosting-trust-file and --hosting-credential-file")
	errNoHostingURL     = errors.New("--hosting-trust-file, --hosting-credential-file and --binding-credential-dir need --hosting-url")
)

// assigned runs one part per Bot the place assigns the host by interface 9, and reports each one's
// availability and tasks, until ctx ends.
func (s *service) assigned(ctx context.Context) error {
	o := s.options
	switch {
	case o.BotsDir != "":
		return errHostingSources
	case o.Namespace != "":
		return errHostingNamespace
	case o.ControllerBindingFile != "":
		return errHostBinding
	case o.ToolSubjectDir != "":
		return errHostToolSubject
	}
	client, err := newHostingClient(o)
	if err != nil {
		return err
	}
	reports := newReports(ctx, client, o)
	h := &host{options: o, slots: map[string]*slot{}, awaiting: true}
	var pc bool
	h.prepare = hostedPart(reports, func() bool { return pc })
	h.failed = func(name string, generation int64, reason Reason, message string) {
		reports.member(name).report(unavailable(string(reason), generation, message, o.Now()))
	}
	// Parts stop first, so the tasks they cut short are queued before the reports are flushed.
	defer reports.close()
	defer h.stopAll()
	if err := h.write(StateRunning); err != nil {
		return err
	}
	o.Logger.Info("host running", "hosting", o.HostingURL)

	assignments := make(chan hosting.Assignment)
	pollCtx, stopPoll := context.WithCancel(ctx)
	polled := make(chan struct{})
	go func() {
		defer close(polled)
		poll(pollCtx, client, o, assignments)
	}()
	defer func() {
		stopPoll()
		<-polled
	}()

	heartbeat := time.NewTicker(o.HeartbeatInterval)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			o.Logger.Info("host stopping")
			h.stopAll()

			return h.write(StateStopped)
		case assignment := <-assignments:
			pc = assignment.PC
			h.assign(ctx, assignment, reports)
		case <-heartbeat.C:
		}
		if err := h.write(StateRunning); err != nil {
			o.Logger.Error("host status not written", "error", err)
		}
	}
}

// hostedPart gives a part what only a host of an assignment has: its name in Garam-Bot, the place's
// pc fact (PLACE-1), and the bot's reports, drain flag and wake.
func hostedPart(reports *reports, pc func() bool) func(*service, *v1alpha1.Bot) {
	return func(part *service, bot *v1alpha1.Bot) {
		member := reports.member(bot.Name)
		part.botHeader, part.userLogin = bot.Name, pc()
		part.available = member.available
		part.options.TaskHooks = func(BotRef) (TaskReporter, *Drain) { return member, member.drain }
		part.options.Wake = &member.wake
		part.options.Stops = &member.stops
		part.options.Credentials = reports.client.credentials
		part.options.Environments = func(BotRef) EnvironmentSource {
			return messageEnvironments{client: reports.client, bot: bot.Name}
		}
		part.options.Files = func(BotRef) FileSource { return messageFiles{client: reports.client, bot: bot.Name} }
		part.options.Suggestions = func(BotRef) func(context.Context, string, string) error {
			return func(ctx context.Context, message, text string) error {
				return reports.client.put(ctx, suggestionPath(bot.Name, message), hosting.Suggestion{Text: text})
			}
		}
	}
}

// reportsFile runs bot, the one Bot its place gave the host as a file, and reports its availability alone
// to the place's server of interface 9 (HOST-2). Nothing the server answers, or does not, holds the Bot.
func (s *service) reportsFile(ctx context.Context, bot *v1alpha1.Bot) error {
	if s.options.BindingCredentialDir != "" {
		return errFileBindings
	}
	client, err := newHostingClient(s.options)
	if err != nil {
		return err
	}
	reports := newReports(ctx, client, s.options)
	defer reports.close()
	s.available = reports.member(bot.Name).available

	return s.runBot(ctx, bot)
}

// poll long-polls the assignment (ASSIGN-2), handing each answer of a new cursor to assignments.
func poll(ctx context.Context, client *hostingClient, o Options, assignments chan<- hosting.Assignment) {
	cursor := ""
	retry := backoff{}
	for ctx.Err() == nil {
		assignment, err := client.assignment(ctx, cursor)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			o.Logger.Warn("assignment not read; keeping the bots hosted", "error", err)
			if client.sleep(ctx, retry.next(err)) != nil {
				return
			}
			continue
		}
		retry.reset()
		if assignment.Cursor == cursor {
			continue
		}
		cursor = assignment.Cursor
		select {
		case assignments <- assignment:
		case <-ctx.Done():
			return
		}
	}
}

// assign starts, stops and restarts parts to match the assignment (ASSIGN-3). A part is restarted
// where its `bot` or `binding` changed, and a change of `drain`, `resume` or `wake` reaches it as it runs (ASSIGN-4).
func (h *host) assign(ctx context.Context, a hosting.Assignment, reports *reports) {
	o := h.options
	h.mu.Lock()
	defer h.mu.Unlock()
	h.awaiting = false
	h.options.Namespace = a.Namespace

	type wanted struct {
		verdict
		name       string
		generation int64
		drain      bool
		resume     string
		wake       int64
		stops      []string
		binding    json.RawMessage
	}
	want := map[string]wanted{}
	claimed := map[string]string{}
	for i, b := range a.Bots {
		if a.PC {
			b.Bot = withoutClasses(b.Bot)
		}
		// The name and generation are read apart from the Bot, so one that is refused is still
		// reported under them.
		var head struct {
			Metadata struct {
				Name       string `json:"name"`
				Generation int64  `json:"generation"`
			} `json:"metadata"`
		}
		_ = json.Unmarshal(b.Bot, &head)
		file := head.Metadata.Name
		if _, taken := want[file]; taken || validBotName(file) != nil {
			file = fmt.Sprintf("#%d", i)
		}
		v := h.judge(file, b.Bot, claimed)
		v.key = a.Namespace + "\n" + canonical(b.Bot) + "\n" + canonical(b.Binding)
		w := wanted{verdict: v, generation: head.Metadata.Generation, drain: b.Drain, resume: b.Resume, wake: b.Wake, stops: b.StopMessages, binding: b.Binding}
		if validBotName(file) == nil {
			w.name = file
		}
		want[file] = w
	}

	for file, sl := range h.slots {
		if _, present := want[file]; !present {
			h.stopLocked(sl)
			delete(h.slots, file)
			if validBotName(file) == nil {
				reports.member(file).unassigned()
			}
		}
	}
	for file, w := range want {
		// The flag is set before a part starts, so one that starts draining takes no message
		// (DRAIN-1).
		if w.name != "" {
			reports.member(w.name).drain.Resume(w.resume)
			reports.member(w.name).drain.Set(w.drain)
			reports.member(w.name).wake.Set(w.wake)
			reports.member(w.name).stops.Set(w.stops)
		}
		sl, present := h.slots[file]
		if present && sl.key == w.key {
			continue
		}
		if present {
			h.stopLocked(sl)
			// The Bot's next part takes the message in hand again, unless there is none to take any.
			if w.name != "" && (w.bot == nil || w.drain && w.resume == "") {
				reports.member(w.name).cancel()
			}
		}
		sl = &slot{key: w.key, binding: w.binding, HostSlot: HostSlot{File: file, Name: w.name, Generation: w.generation, Since: o.Now()}}
		h.slots[file] = sl
		if w.bot == nil {
			sl.State, sl.Message = string(w.reason), w.message
			o.Logger.Warn("assigned bot not hosted", "bot", file, "reason", w.reason, "error", w.message)
			if w.name != "" {
				h.failed(w.name, w.generation, w.reason, w.message)
			}
			continue
		}
		// A part about to start is Starting.
		h.failed(w.name, w.generation, Reason(AvailabilityStarting), "")
		h.startLocked(ctx, sl, w.bot)
	}
}

// withoutClasses is the Bot raw with no `template.class`, which a PC's daemon of a release up to 0.1.5 still
// gives a host of a later one and interface 1 has no more: the daemon makes the workspace, so the host has no
// use for it. Everything else raw states is left for judge to read.
func withoutClasses(raw json.RawMessage) json.RawMessage {
	var bot map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&bot); err != nil {
		return raw
	}
	spec, _ := bot["spec"].(map[string]any)
	workspaces, _ := spec["workspaces"].([]any)
	for _, w := range workspaces {
		attachment, _ := w.(map[string]any)
		template, _ := attachment["template"].(map[string]any)
		delete(template, "class")
	}
	encoded, err := json.Marshal(bot)
	if err != nil {
		return raw
	}
	return encoded
}

// canonical is raw with its members in one order, so a rewriting that changes nothing restarts nothing.
func canonical(raw json.RawMessage) string {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return string(raw)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return string(raw)
	}
	return string(encoded)
}

func unavailable(reason string, generation int64, message string, now time.Time) hosting.Report {
	for len(message) > hosting.MaxMessageBytes {
		_, size := utf8.DecodeLastRuneInString(message)
		message = message[:len(message)-size]
	}
	return hosting.Report{Reason: reason, Since: now.UTC().Format(time.RFC3339), ObservedGeneration: generation, Message: message}
}

// taskPath is the path of the bot's task.
func taskPath(bot, task string) string {
	return hosting.BotsPath + url.PathEscape(bot) + hosting.TasksSegment + url.PathEscape(task)
}

// messageEnvironments reads the environment of a message of bot from the hosting server (interface
// 9's ENV-1 and ENV-3).
type messageEnvironments struct {
	client *hostingClient
	bot    string
}

// Environment answers the message's variables. A server before 0.4.0 answers the call 404, which is
// none; any other failure is answered, so the task waits for the call to be answered.
func (m messageEnvironments) Environment(ctx context.Context, message string) (map[string]string, error) {
	answer, err := m.client.call(ctx, http.MethodGet, environmentPath(m.bot, message), nil, nil, hostingTimeout)
	var refused *hostingRefusal
	if errors.As(err, &refused) && refused.status == http.StatusNotFound {
		return nil, nil
	}
	if errors.As(err, &refused) && refused.code == hosting.CodeMessageDone {
		return nil, ErrMessageDone
	}
	if err != nil {
		return nil, err
	}
	var env hosting.MessageEnvironment
	if err := json.Unmarshal(answer, &env); err != nil {
		return nil, errors.New("the hosting server answered no environment")
	}
	// The error names a variable at most, never a value.
	if err := agent.CheckEnvironment(env.Environment); err != nil {
		return nil, fmt.Errorf("the hosting server answered an environment that is not one: %w", err)
	}
	return env.Environment, nil
}

// filesTimeout bounds the call that has the place put a message's files in the workspace, which writes
// up to 25 MiB through interface 3.
const filesTimeout = 5 * time.Minute

// messageFiles has the hosting server put the files of a message of bot in its workspace (interface
// 9's FILES-1 and FILES-3).
type messageFiles struct {
	client *hostingClient
	bot    string
}

// Files answers where each file of the message is. A server before 0.5.0 answers the call 404, which is
// none; a refusal no_home is ErrNoHome; any other failure is answered, so the task waits for the call
// to be answered.
func (m messageFiles) Files(ctx context.Context, message string) ([]hosting.MessageFile, error) {
	answer, err := m.client.call(ctx, http.MethodPut, filesPath(m.bot, message), nil, nil, filesTimeout)
	var refused *hostingRefusal
	switch {
	case errors.As(err, &refused) && refused.status == http.StatusNotFound:
		return nil, nil
	case errors.As(err, &refused) && refused.code == hosting.CodeNoHome:
		return nil, ErrNoHome
	case err != nil:
		return nil, err
	}
	var put hosting.MessageFiles
	if err := json.Unmarshal(answer, &put); err != nil {
		return nil, errors.New("the hosting server answered no files")
	}
	for _, f := range put.Files {
		if f.Path != hosting.FilePath(message, f.Name) || f.Name == "" || f.Name == "." || f.Name == ".." ||
			strings.ContainsFunc(f.Name, func(r rune) bool { return r == '/' || r == '\\' || unicode.IsControl(r) }) {
			return nil, errors.New("the hosting server answered a file at a path that is not the message's")
		}
	}
	return put.Files, nil
}

// filesPath is the path of the files of the bot's message.
func filesPath(bot, message string) string {
	return hosting.BotsPath + url.PathEscape(bot) + hosting.MessagesSegment + url.PathEscape(message) + hosting.FilesSuffix
}

// suggestionPath is the path of the suggestion of the bot's message.
func suggestionPath(bot, message string) string {
	return hosting.BotsPath + url.PathEscape(bot) + hosting.MessagesSegment + url.PathEscape(message) + hosting.SuggestionSuffix
}

// environmentPath is the path of the environment of the bot's message.
func environmentPath(bot, message string) string {
	return hosting.BotsPath + url.PathEscape(bot) + hosting.MessagesSegment + url.PathEscape(message) + hosting.EnvironmentSuffix
}

func availabilityPath(bot string) string {
	return hosting.BotsPath + url.PathEscape(bot) + hosting.AvailabilitySuffix
}

// newTaskID is a DNS label new for each task (TASK-1).
func newTaskID() string { return "t-" + strings.ToLower(rand.Text()) }

// itemID is the identifier of the item called id among those of the task of, a DNS label (interface 9's ITEM-1).
func itemID(of, id string) string {
	sum := sha256.Sum256([]byte(of + "\n" + id))
	return "i-" + hex.EncodeToString(sum[:16])
}

func links(from []TaskLink) []daemon.Link {
	var to []daemon.Link
	for _, link := range from {
		to = append(to, daemon.Link{URL: link.URL, Title: link.Title})
	}
	return to
}
