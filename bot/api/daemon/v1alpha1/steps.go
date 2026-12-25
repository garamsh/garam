package v1alpha1

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// The states of a step (STEPS-2). Since 0.41.0.
const (
	StepRunning   = "running"
	StepDone      = "done"
	StepFailed    = "failed"
	StepCancelled = "cancelled"
)

// The sizes a step and a message's steps keep, the same at the host, the place and a client (STEPS-4).
// Since 0.41.0.
const (
	// MaxStepOutput is the most bytes of a step's output, and MaxStepsOutput of the outputs of one
	// message's steps.
	MaxStepOutput  = 32 << 10
	MaxStepsOutput = 256 << 10
	// MaxMessageSteps is the most steps a message keeps.
	MaxMessageSteps = 200
	// MaxStepTitle is the most characters of a label and of a title, MaxStepSubject of a subject, and
	// MaxStepCommand the most bytes of a command.
	MaxStepTitle   = 120
	MaxStepSubject = 200
	MaxStepCommand = 2 << 10
	// MaxStepName is the most bytes of an identifier, a tool's name and a tool server's.
	MaxStepName = 128
	// StepOutputKept is how long after a step ended its output is kept.
	StepOutputKept = 7 * 24 * time.Hour
	// StepsWatched is how long one read of a message's steps keeps its task watched (STEPS-3).
	StepsWatched = 10 * time.Second
)

// StepContent is what is known of a step: a call of a message's task (STEPS-2). The words are those of
// interface 2's ToolCall and ToolResult. Since 0.41.0.
type StepContent struct {
	// ID names the step among the message's steps, and Parent the step of the subagent it is of.
	ID     string `json:"id"`
	Parent string `json:"parent,omitempty"`
	// Name is the tool's name, Tool the tool server's, and Server true for a tool of a tool server.
	Name   string         `json:"name,omitempty"`
	Tool   string         `json:"tool,omitempty"`
	Server bool           `json:"server,omitempty"`
	Kind   agent.ToolKind `json:"kind,omitempty"`
	Label  string         `json:"label,omitempty"`
	Title  string         `json:"title,omitempty"`
	// Subject is what the call acts on, and Command a command's own words, in Subject's place.
	Subject string `json:"subject,omitempty"`
	Command string `json:"command,omitempty"`
	State   string `json:"state"`
	// Output is the step's output as it stands, its beginning and its end where it is long, and OutputCut
	// its size before. An OutputCut with no Output is of an output that is no longer kept.
	Output    string     `json:"output,omitempty"`
	OutputCut *agent.Cut `json:"outputCut,omitempty"`
	ExitCode  *int       `json:"exitCode,omitempty"`
}

// Step is a step as the place answers it, timed by the place's clock. Since 0.41.0.
type Step struct {
	StepContent
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
}

// Steps answers a message's steps (STEPS-1): those that changed after the revision asked after, in the
// order they started. Since 0.41.0.
type Steps struct {
	// Revision grows with each change of the message's steps, and is what a client asks after next.
	Revision int64 `json:"revision"`
	// Total counts every step the message had, those no longer kept among them.
	Total int    `json:"total"`
	Steps []Step `json:"steps"`
}

var (
	stepIDForm   = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._:|-]{0,127}$`)
	stepKindForm = regexp.MustCompile(`^[a-z][A-Za-z0-9]{0,31}$`)
)

// CheckStep refuses a step that STEPS-2 does not take. It names no value of the step but its state and
// kind: a step's words are the person's.
func CheckStep(s StepContent) error {
	lines := []struct {
		name, value string
		most        int
	}{{"label", s.Label, MaxStepTitle}, {"title", s.Title, MaxStepTitle}, {"subject", s.Subject, MaxStepSubject}}
	switch {
	case !stepIDForm.MatchString(s.ID):
		return errors.New("a step's id is not of its form")
	case s.Parent != "" && !stepIDForm.MatchString(s.Parent):
		return errors.New("a step's parent is not of an id's form")
	case len(s.Name) > MaxStepName || len(s.Tool) > MaxStepName || strings.ContainsFunc(s.Name+s.Tool, unshown):
		return fmt.Errorf("a name is one line of at most %d bytes, each character of which shows", MaxStepName)
	case s.Kind != "" && !stepKindForm.MatchString(string(s.Kind)):
		return errors.New("kind is not a kind")
	case !slices.Contains([]string{StepRunning, StepDone, StepFailed, StepCancelled}, s.State):
		return errors.New("state is not a state")
	case len(s.Command) > MaxStepCommand:
		return fmt.Errorf("a command holds at most %d bytes", MaxStepCommand)
	case len(s.Output) > MaxStepOutput:
		return fmt.Errorf("an output holds at most %d bytes", MaxStepOutput)
	case s.OutputCut != nil && (s.OutputCut.At < 0 || s.OutputCut.At > len(s.Output) || s.OutputCut.Bytes < len(s.Output)):
		return errors.New("outputCut does not fit its output")
	}
	for _, line := range lines {
		if utf8.RuneCountInString(line.value) > line.most || strings.ContainsFunc(line.value, unshown) {
			return fmt.Errorf("a %s is one line of at most %d characters, each of which shows", line.name, line.most)
		}
	}

	return nil
}

func unshown(r rune) bool { return !agent.Shows(r) }

// MarkStepDirections shows each bidirectional control of a step's command and output, which would have the
// text read in another order than it is, as a mark of as many bytes, so that OutputCut.At still holds
// (STEPS-4). Since 0.41.0.
func MarkStepDirections(s *StepContent) {
	mark := func(r rune) rune {
		switch {
		case !unicode.Is(unicode.Bidi_Control, r):
			return r
		case utf8.RuneLen(r) == utf8.RuneLen('·'):
			return '·'
		}
		return utf8.RuneError
	}
	s.Command, s.Output = strings.Map(mark, s.Command), strings.Map(mark, s.Output)
}

// DropStepOutput takes the output of s away and keeps its size.
func DropStepOutput(s *StepContent) {
	if s.Output == "" {
		return
	}
	size := len(s.Output)
	if s.OutputCut != nil {
		size = s.OutputCut.Bytes
	}
	s.Output, s.OutputCut = "", &agent.Cut{Bytes: size}
}

// BoundSteps holds steps, in the order they started, to STEPS-4: past MaxStepsOutput the oldest ended
// steps lose their output, then the oldest running ones, and past MaxMessageSteps the oldest ended steps go, or the oldest where none
// ended. step reads the step of an element, changed hears of one that lost its output and dropped of one
// that went.
func BoundSteps[S any](steps []S, step func(*S) *Step, changed, dropped func(*S)) []S {
	for len(steps) > MaxMessageSteps {
		at := slices.IndexFunc(steps, func(s S) bool { return step(&s).State != StepRunning })
		at = max(at, 0)
		dropped(&steps[at])
		steps = slices.Delete(steps, at, at+1)
	}
	held := 0
	for i := range steps {
		held += len(step(&steps[i]).Output)
	}
	// The ended steps lose theirs first, and the running ones where those are not enough.
	for _, running := range []bool{false, true} {
		for i := range steps {
			s := step(&steps[i])
			if held > MaxStepsOutput && (s.State == StepRunning) == running && s.Output != "" {
				held -= len(s.Output)
				DropStepOutput(&s.StepContent)
				changed(&steps[i])
			}
		}
	}

	return steps
}
