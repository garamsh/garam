package bodyadapter

import (
	"encoding/json"
	"strings"

	bodyv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/body/v1beta1"
	commandv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/command/v1beta1"
	corev1 "github.com/garamsh/adam/pkg/sdk/contract/adam/core/v1beta1"
	filesv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/files/v1beta1"
	textv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/text/v1beta1"
	toolsv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/tools/v1alpha1"
	"google.golang.org/protobuf/proto"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// turn is what is known of one task's input as the body's events are read.
type turn struct {
	number uint64
	// begun is whether the events have reached the input: what comes before is another task's.
	begun bool
	// cause is what made the task fail, where the body's report says which.
	cause v1alpha1.Cause
	// calls are the actions that were reported as calls, by repeat key, to their action's type.
	calls map[string]string
}

// take reports what event says of the task, and done with how it ended where it ends it. The task
// ends with the text that answers its input; a text that answers only others is not its own.
func (t *turn) take(event *bodyv1.Event, emit func(v1alpha1.Event)) (outcome v1alpha1.Outcome, reason string, done bool) {
	switch data := event.GetData().(type) {
	case *bodyv1.Event_Input:
		if data.Input.GetInput().GetNumber() == t.number {
			t.begun = true
		}
	case *bodyv1.Event_Said:
		say := data.Said.GetSay()
		answers := false
		for _, number := range say.GetAnswers() {
			answers = answers || number == t.number
		}
		if !answers && (!t.begun || len(say.GetAnswers()) > 0) {
			return "", "", false
		}
		// A report is the brain program's own account of why the work stopped or waits, and no text
		// of the model's (EVT-5).
		report := say.GetPurpose() == textv1.Purpose_PURPOSE_REPORT
		emit(v1alpha1.Event{Type: v1alpha1.EventMessage, Text: say.GetText(), Notice: report})
		switch {
		case !answers:
		case report:
			t.cause = causeOf(say.GetCause())

			return v1alpha1.OutcomeFailed, reasonStopped, true
		default:
			return v1alpha1.OutcomeCompleted, "", true
		}
	case *bodyv1.Event_ActionSent:
		content := data.ActionSent.GetContent()
		if !t.begun || content.GetType() == "say" {
			return "", "", false
		}
		key := data.ActionSent.GetRepeatKey()
		call := callOf(content.GetType(), content.GetArguments())
		call.ID = key
		t.calls[key] = content.GetType()
		emit(v1alpha1.Event{Type: v1alpha1.EventToolCall, Call: call})
	case *bodyv1.Event_ActionEnded:
		key := data.ActionEnded.GetRepeatKey()
		action, called := t.calls[key]
		if !called {
			return "", "", false
		}
		delete(t.calls, key)
		result := resultOf(action, data.ActionEnded.GetEnd())
		result.ID = key
		emit(v1alpha1.Event{Type: v1alpha1.EventToolResult, Result: result})
	}

	return "", "", false
}

// causeOf is the failure's cause that the body's report names, empty where it names none of them.
func causeOf(cause textv1.Cause) v1alpha1.Cause {
	switch cause {
	case textv1.Cause_CAUSE_KEY_REFUSED:
		return v1alpha1.CauseCredentialRefused
	case textv1.Cause_CAUSE_BALANCE_EMPTY:
		return v1alpha1.CauseBalanceEmpty
	case textv1.Cause_CAUSE_USAGE_LIMIT:
		return v1alpha1.CauseUsageLimit
	}

	return ""
}

// callOf says what an action of type action does. One of a type the adapter does not know is a call
// of the kind other with no input.
func callOf(action string, arguments []byte) *v1alpha1.ToolCall {
	call := &v1alpha1.ToolCall{Tool: action, Name: action, Kind: v1alpha1.ToolKindOther}
	input := map[string]string{}
	file := func(kind v1alpha1.ToolKind, message interface {
		proto.Message
		GetPath() string
	}) {
		if proto.Unmarshal(arguments, message) == nil {
			call.Kind, call.Subject, input["path"] = kind, message.GetPath(), message.GetPath()
		}
	}
	switch action {
	case "start":
		start := &commandv1.Start{}
		if proto.Unmarshal(arguments, start) == nil {
			call.Name, call.Kind = "command", v1alpha1.ToolKindCommand
			call.Subject, input["command"] = start.GetScript(), start.GetScript()
		}
	case "read":
		file(v1alpha1.ToolKindRead, &filesv1.Read{})
	case "write":
		file(v1alpha1.ToolKindEdit, &filesv1.Write{})
	case "remove":
		file(v1alpha1.ToolKindEdit, &filesv1.Remove{})
	case "list":
		file(v1alpha1.ToolKindSearch, &filesv1.List{})
	case "search":
		file(v1alpha1.ToolKindSearch, &filesv1.Search{})
	case "call":
		tool := &toolsv1.Call{}
		if proto.Unmarshal(arguments, tool) == nil {
			call.Tool, call.Name, call.Server = tool.GetTool(), tool.GetTool(), true
			if json.Valid([]byte(tool.GetArguments())) {
				call.Input = json.RawMessage(tool.GetArguments())
			}

			return call
		}
	}
	if len(input) > 0 {
		call.Input, _ = json.Marshal(input)
	}

	return call
}

// resultOf says how an action of type action ended, with what a command or a tool answered.
func resultOf(action string, end *corev1.End) *v1alpha1.ToolResult {
	result := &v1alpha1.ToolResult{IsError: end.GetOutcome() != corev1.Outcome_OUTCOME_DONE, Output: end.GetMessage()}
	if result.IsError {
		return result
	}
	switch action {
	case "start":
		command := &commandv1.StartEnd{}
		if proto.Unmarshal(end.GetDetail(), command) != nil || command.GetHow() == nil {
			return result
		}
		code := int(command.GetExitStatus())
		result.ExitCode, result.IsError = &code, code != 0 || command.GetSignal() != 0
		output := string(command.GetHead())
		// The head and the tail of a short output overlap.
		if rest := int(command.GetOutputBytes()) - len(output); rest > 0 {
			tail := command.GetTail()
			if rest < len(tail) {
				tail = tail[len(tail)-rest:]
			} else if rest > len(tail) {
				output += "\n…\n"
			}
			output += string(tail)
		}
		result.Output = strings.ToValidUTF8(output, "\uFFFD")
	case "call":
		answered := &toolsv1.CallEnd{}
		if proto.Unmarshal(end.GetDetail(), answered) != nil {
			return result
		}
		var parts []string
		for _, part := range answered.GetParts() {
			if text := part.GetText(); text != "" {
				parts = append(parts, text)
			}
		}
		result.Output, result.IsError = strings.Join(parts, "\n"), answered.GetIsError()
	}

	return result
}
