package bot

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/secretform"
	"github.com/garamsh/garam/bot/internal/workredact"
)

const (
	// keptEnd is the most of each end of an output a step holds, the two together MaxStepOutput.
	keptEnd = daemon.MaxStepOutput / 2
	// cutMargin is what is left out beside the place the adapter cut an output of one long line, where
	// part of a secret may stand that nothing knows the form of any more.
	cutMargin = 4 << 10
	// nameWork is the tool that names a task's work, which is no step of it (bot ADR 0117 decision 9).
	nameWork = "name_work"
)

// openStep is a step of the current run that has not ended (bot ADR 0117 decision 3).
type openStep struct {
	content daemon.StepContent
	// secret says that the call reads a file of secrets, so its whole output is withheld.
	secret bool
	// stream takes secrets out of the output that comes in pieces, and pieces keeps its ends, nil and
	// empty until a piece comes.
	stream *workredact.Stream
	pieces outputEnds
}

// runSteps are the steps of the current run. Its zero value reports none: a step's words are taken
// through the redactor, which holds what the task was given.
type runSteps struct {
	redactor *workredact.Redactor
	open     []*openStep
}

// know takes values as secrets of the run, and has its steps reported from then on.
func (s *runSteps) know(values []string) {
	if s.redactor == nil {
		s.redactor = workredact.New(values)
		return
	}
	s.redactor.Add(values...)
}

func (s *runSteps) find(id string) int {
	return slices.IndexFunc(s.open, func(o *openStep) bool { return o.content.ID == id })
}

// trackStep reports what event, one of the current run's, tells of its steps.
func (d *Driver) trackStep(event agent.Event) {
	d.cfg.Tasks.Heard()
	s := &d.steps
	if s.redactor == nil {
		return
	}
	switch {
	case event.Type == agent.EventToolCall && event.Call != nil:
		if event.Call.Server && event.Call.Name == nameWork {
			return
		}
		step := s.begin(d.run, event.Call, event.Parent)
		// An identifier used again is a new call, which withholds what the earlier one did too.
		if i := s.find(step.content.ID); i >= 0 {
			step.secret = step.secret || s.open[i].secret
			s.open[i] = step
		} else {
			s.open = append(s.open, step)
		}
		d.cfg.Tasks.Step(step.content)
	case event.Type == agent.EventToolUpdate && event.Update != nil:
		i := s.find(stepID(d.run, event.Update.ID))
		if i < 0 {
			return
		}
		step := s.open[i]
		step.secret = step.secret || readsSecrets("", event.Update.Input) ||
			step.content.Kind == agent.ToolKindSearch && leftOut(event.Update.Input, event.Update.InputBytes)
		if event.Update.Output == "" || step.secret {
			return
		}
		step.write(s.redactor, event.Update.Output, event.Update.OutputCut)
		out := step.content
		out.Output, out.OutputCut = step.pieces.output()
		d.cfg.Tasks.Output(out)
	case event.Type == agent.EventToolResult && event.Result != nil:
		// A result of no call that was told says nothing of what may be shown of it.
		i := s.find(stepID(d.run, event.Result.ID))
		if i < 0 {
			return
		}
		step := s.open[i]
		s.open = slices.Delete(s.open, i, i+1)
		d.cfg.Tasks.Step(s.end(step, event.Result))
	}
}

// endSteps reports every step of the current run still running as cancelled, before its task's end.
func (d *Driver) endSteps() {
	for _, step := range d.steps.open {
		content := step.content
		content.State = daemon.StepCancelled
		content.Output, content.OutputCut = step.finish()
		d.cfg.Tasks.Step(content)
	}
	d.steps.open = nil
}

// stepID names the step of the call call of the run run, the same to each Driver that reads the call.
func stepID(run, call string) string {
	sum := sha256.Sum256([]byte(run + "\n" + call))
	return "s-" + hex.EncodeToString(sum[:16])
}

// begin is the step of call as it starts.
func (s *runSteps) begin(run string, call *agent.ToolCall, parent string) *openStep {
	r := s.redactor
	kind := call.Kind
	if kind == "" && call.Agent != "" {
		kind = agent.ToolKindSubagent
	}
	if kind != "" && !knownKind(kind) {
		kind = agent.ToolKindOther
	}
	content := daemon.StepContent{
		ID:     stepID(run, call.ID),
		Name:   cutBytes(shownLine(r, call.Name, daemon.MaxStepName), daemon.MaxStepName),
		Tool:   cutBytes(shownLine(r, call.Tool, daemon.MaxStepName), daemon.MaxStepName),
		Server: call.Server,
		Kind:   kind,
		Label:  shownLine(r, call.Label, daemon.MaxStepTitle),
		Title:  shownLine(r, call.Title, daemon.MaxStepTitle),
		State:  daemon.StepRunning,
	}
	if parent != "" {
		content.Parent = stepID(run, parent)
	}
	// A command that came cut is taken from its arguments where those came whole, so that its secrets
	// are looked for in all of it.
	subject, cut := call.Subject, call.SubjectBytes > 0
	if cut && kind == agent.ToolKindCommand && call.InputBytes == 0 {
		if command := commandOf(call.Input); command != "" {
			subject, cut = command, false
		}
	}
	if cut {
		subject = trimAtGaps(subject)
	}
	if kind == agent.ToolKindCommand {
		content.Command = cutBytes(r.Text(subject), daemon.MaxStepCommand)
	} else {
		content.Subject = shownLine(r, subject, daemon.MaxStepSubject)
	}
	return &openStep{
		content: content,
		// A command that came cut may name a file of secrets in what was left out, and so may the
		// arguments of a search that were left out whole.
		secret: readsSecrets(subject, call.Input) || kind == agent.ToolKindCommand && cut ||
			kind == agent.ToolKindSearch && leftOut(call.Input, call.InputBytes),
	}
}

// shownLine is s as a step's line of at most most characters: its secrets out, and each character one
// that shows.
func shownLine(r *workredact.Redactor, s string, most int) string {
	shown := strings.Map(func(c rune) rune {
		switch {
		case unicode.IsControl(c) || unicode.In(c, unicode.Zl, unicode.Zp):
			return ' '
		case !agent.Shows(c):
			return -1
		}
		return c
	}, r.Text(s))
	// A character that does not show may have stood inside a secret, which shows once it is out.
	return oneLine(r.Text(shown), most)
}

// end is step as result ends it.
func (s *runSteps) end(step *openStep, result *agent.ToolResult) daemon.StepContent {
	content := step.content
	content.State, content.ExitCode = daemon.StepDone, result.ExitCode
	if result.IsError || result.ExitCode != nil && *result.ExitCode != 0 {
		content.State = daemon.StepFailed
	}
	switch {
	case step.secret && (result.Output != "" || step.stream != nil):
		content.Output = workredact.Mark
	case result.Output != "":
		content.Output, content.OutputCut = redactOutput(s.redactor, result.Output, result.OutputCut)
	default:
		content.Output, content.OutputCut = step.finish()
	}
	return content
}

// write takes the next piece of the step's output.
func (o *openStep) write(r *workredact.Redactor, piece string, cut *agent.Cut) {
	if o.stream == nil {
		o.stream = r.Stream()
	}
	if cut == nil {
		o.pieces.add(o.stream.Write(piece))
		return
	}
	head, tail := aroundCut(piece, cut)
	o.pieces.add(o.stream.Write(closeLine(head)))
	o.pieces.omit(cut.Bytes - len(head) - len(tail))
	o.pieces.add(o.stream.Write(tail))
}

// finish is the step's output as its pieces left it, none where none came.
func (o *openStep) finish() (string, *agent.Cut) {
	if o.stream == nil {
		return "", nil
	}
	if o.secret {
		return workredact.Mark, nil
	}
	o.pieces.add(o.stream.End())
	o.stream = nil
	return o.pieces.output()
}

// redactOutput takes the secrets out of a whole output, which cut says the adapter cut, and then cuts
// it to a step's size.
func redactOutput(r *workredact.Redactor, output string, cut *agent.Cut) (string, *agent.Cut) {
	var ends outputEnds
	stream := r.Stream()
	if cut == nil {
		ends.add(stream.Write(output) + stream.End())
		return ends.output()
	}
	head, tail := aroundCut(output, cut)
	ends.add(stream.Write(closeLine(head)))
	ends.omit(cut.Bytes - len(head) - len(tail))
	ends.add(stream.Write(tail) + stream.End())
	return ends.output()
}

// closeLine ends the line s stops in, so that nothing after a cut is read as more of it.
func closeLine(s string) string {
	if s == "" || strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}

// aroundCut answers the two sides of an output cut at cut.At, without what stands partly in the part
// left out: the line at each side of it, or cutMargin bytes of a line that is longer. The tail's lines
// up to the end of a PEM block that began in the part left out go too.
func aroundCut(output string, cut *agent.Cut) (head, tail string) {
	at := min(max(cut.At, 0), len(output))
	head, tail = output[:at], output[at:]
	if i := strings.LastIndexByte(head, '\n'); i >= 0 && len(head)-i <= cutMargin {
		head = head[:i+1]
	} else {
		head = head[:boundary(head, max(0, len(head)-cutMargin))]
	}
	if i := strings.IndexByte(tail, '\n'); i >= 0 && i <= cutMargin {
		tail = tail[i+1:]
	} else {
		tail = tail[boundary(tail, min(len(tail), cutMargin)):]
	}
	if end, ok := secretform.BlockEnds(tail); ok {
		if begin, ok := secretform.BlockBegins(tail); !ok || begin >= end {
			tail = tail[end:]
		}
	}
	return head, tail
}

// trimAtGaps takes out of a cut subject the words at each side of every …, one of which stands for what
// was left out and may have parted a secret, and what follows one up to the end of a PEM block that began
// in what was left out.
func trimAtGaps(subject string) string {
	const gap, spaces = "…", " \t\n"
	var out strings.Builder
	done := 0
	for from := 0; ; {
		at := strings.Index(subject[from:], gap)
		if at < 0 {
			break
		}
		at += from
		from = at + len(gap)
		rest, skip := subject[from:], 0
		if end, ok := secretform.BlockEnds(rest); ok {
			if begin, ok := secretform.BlockBegins(rest); !ok || begin >= end {
				skip = end
			}
		}
		if i := strings.IndexAny(rest[skip:], spaces); i >= 0 {
			skip += i
		} else {
			skip = len(rest)
		}
		if start := strings.LastIndexAny(subject[:at], spaces) + 1; start >= done {
			out.WriteString(subject[done:start])
			out.WriteString(gap)
		}
		done = max(done, from+skip)
	}
	out.WriteString(subject[done:])
	return out.String()
}

// outputEnds keeps both ends of a step's output and counts what was left out between them.
type outputEnds struct {
	head, tail string
	// gone is the bytes left out, and parted says that some were, so that head takes no more.
	gone   int
	parted bool
}

func (e *outputEnds) add(s string) {
	if !e.parted {
		n := boundary(s, min(len(s), keptEnd-len(e.head)))
		e.head, s = e.head+s[:n], s[n:]
		e.parted = s != ""
	}
	e.tail += s
	if over := len(e.tail) - keptEnd; over > 0 {
		for over < len(e.tail) && !utf8.RuneStart(e.tail[over]) {
			over++
		}
		e.gone, e.tail = e.gone+over, e.tail[over:]
	}
}

// omit counts bytes that were left out after what was added so far.
func (e *outputEnds) omit(bytes int) {
	e.gone, e.parted = e.gone+max(0, bytes)+len(e.tail), true
	e.tail = ""
}

// output is the step's output, and its cut where something was left out.
func (e *outputEnds) output() (string, *agent.Cut) {
	text := e.head + e.tail
	if e.gone == 0 {
		return text, nil
	}
	return text, &agent.Cut{Bytes: len(text) + e.gone, At: len(e.head)}
}

// boundary is the last place at or before at where a character of s begins.
func boundary(s string, at int) int {
	for at > 0 && at < len(s) && !utf8.RuneStart(s[at]) {
		at--
	}
	return at
}

// cutBytes is s cut to most bytes, between two characters.
func cutBytes(s string, most int) string {
	if len(s) <= most {
		return s
	}
	return s[:boundary(s, most)]
}

func knownKind(kind agent.ToolKind) bool {
	return slices.Contains([]agent.ToolKind{
		agent.ToolKindRead, agent.ToolKindEdit, agent.ToolKindCreate, agent.ToolKindSearch,
		agent.ToolKindCommand, agent.ToolKindFetch, agent.ToolKindWebSearch, agent.ToolKindSubagent,
		agent.ToolKindSkill, agent.ToolKindOther,
	}, kind)
}

// leftOut reports whether a call's arguments, of bytes bytes, were left out.
func leftOut(input json.RawMessage, bytes int) bool { return bytes > 0 && len(input) == 0 }

// commandOf is the command a call's arguments name, empty where they name none. A command of words is
// joined by spaces.
func commandOf(input json.RawMessage) string {
	var args struct {
		Command json.RawMessage `json:"command"`
	}
	// An input of another shape names none.
	_ = json.Unmarshal(input, &args)
	var command string
	if json.Unmarshal(args.Command, &command) == nil {
		return command
	}
	var words []string
	_ = json.Unmarshal(args.Command, &words)
	return strings.Join(words, " ")
}

// readsSecrets reports whether a call that acts on subject, with the arguments input, reads a file of
// secrets.
func readsSecrets(subject string, input json.RawMessage) bool {
	var args struct {
		FilePath string `json:"file_path"`
		Filepath string `json:"filePath"`
		Path     string `json:"path"`
	}
	// An input of another shape names no file.
	_ = json.Unmarshal(input, &args)
	return slices.ContainsFunc([]string{subject, commandOf(input), cmp.Or(args.FilePath, args.Filepath), args.Path},
		workredact.ReadsSecrets)
}
