package v1alpha1_test

import (
	"testing"

	"github.com/garamsh/garam/bot/api/internal/openapicheck"

	v1alpha1 "github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

func TestOpenAPI_MatchesTheGoTypes(t *testing.T) {
	c := openapicheck.Load(t, "openapi.yaml")
	c.Struct("Info", v1alpha1.Info{})
	c.Struct("SessionSpec", v1alpha1.SessionSpec{})
	c.Struct("Home", v1alpha1.Home{})
	c.Struct("HomeFile", v1alpha1.HomeFile{})
	c.Struct("Bot", v1alpha1.Bot{})
	c.Struct("Model", v1alpha1.Model{})
	c.Struct("Tool", v1alpha1.Tool{})
	c.Struct("Service", v1alpha1.Service{})
	c.Struct("Session", v1alpha1.Session{})
	c.Struct("TaskRequest", v1alpha1.TaskRequest{})
	c.Struct("Input", v1alpha1.Input{})
	c.Struct("Event", v1alpha1.Event{})
	c.Struct("Usage", v1alpha1.Usage{})
	c.Struct("Identity", v1alpha1.Identity{})
	c.Struct("UsageLimit", v1alpha1.UsageLimit{})
	c.Struct("ToolCall", v1alpha1.ToolCall{})
	c.Struct("ToolResult", v1alpha1.ToolResult{})
	c.Struct("ToolUpdate", v1alpha1.ToolUpdate{})
	c.Struct("Cut", v1alpha1.Cut{})
	c.Struct("EventPage", v1alpha1.EventPage{})
	c.Struct("ErrorBody", v1alpha1.ErrorBody{})
	c.Enum("SessionState", string(v1alpha1.SessionIdle), string(v1alpha1.SessionWorking), string(v1alpha1.SessionEnding), string(v1alpha1.SessionUnknown))
	c.Enum("EventType", string(v1alpha1.EventMessage), string(v1alpha1.EventToolCall), string(v1alpha1.EventToolResult), string(v1alpha1.EventConversationStarted), string(v1alpha1.EventUsage), string(v1alpha1.EventToolUpdate), string(v1alpha1.EventSuggestion), string(v1alpha1.EventTaskDone))
	c.Enum("Origin", string(v1alpha1.OriginPerson), string(v1alpha1.OriginController), string(v1alpha1.OriginMaterial))
	c.Enum("Outcome", string(v1alpha1.OutcomeCompleted), string(v1alpha1.OutcomeFailed), string(v1alpha1.OutcomeStopped))
	c.Enum("Cause", string(v1alpha1.CauseCredentialRefused), string(v1alpha1.CauseBalanceEmpty), string(v1alpha1.CauseUsageLimit))
	c.Enum("Code", string(v1alpha1.CodeInvalid), string(v1alpha1.CodeUnauthorized), string(v1alpha1.CodeNotFound),
		string(v1alpha1.CodeConflict), string(v1alpha1.CodeBusy), string(v1alpha1.CodeInternal))
	const sessions = v1alpha1.PathPrefix + "sessions/{session}"
	c.Operations(
		"GET "+v1alpha1.PathPrefix+"info",
		"PUT "+sessions,
		"GET "+sessions,
		"DELETE "+sessions,
		"POST "+sessions+"/tasks",
		"POST "+sessions+"/tasks/{task}/stop",
		"POST "+sessions+"/conversations/{conversation}/forget",
		"GET "+sessions+"/events",
	)
	c.Done()
}
