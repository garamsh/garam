package v1alpha1_test

import (
	"testing"

	"github.com/garamsh/garam/bot/api/internal/openapicheck"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	v1alpha1 "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

func TestOpenAPI_MatchesTheGoTypes(t *testing.T) {
	c := openapicheck.Load(t, "openapi.yaml")
	c.Struct("Assignment", v1alpha1.Assignment{})
	c.Struct("AssignedBot", v1alpha1.AssignedBot{})
	c.Struct("Report", v1alpha1.Report{})
	c.Struct("Task", v1alpha1.Task{})
	c.Struct("Item", v1alpha1.Item{})
	c.Struct("StepsReport", v1alpha1.StepsReport{})
	c.Struct("StepsAnswer", v1alpha1.StepsAnswer{})
	c.Struct("StepContent", daemon.StepContent{})
	c.Struct("Cut", agent.Cut{})
	c.Struct("Usage", v1alpha1.Usage{})
	c.Struct("UsageLimit", v1alpha1.UsageLimit{})
	c.Struct("MessageEnvironment", v1alpha1.MessageEnvironment{})
	c.Struct("MessageFiles", v1alpha1.MessageFiles{})
	c.Struct("MessageFile", v1alpha1.MessageFile{})
	c.Struct("Link", daemon.Link{})
	c.Struct("Suggestion", v1alpha1.Suggestion{})
	c.Struct("ErrorBody", v1alpha1.ErrorBody{})
	var codes []string
	for _, code := range v1alpha1.Codes {
		codes = append(codes, string(code))
	}
	c.Enum("Code", codes...)
	c.Operations(
		"GET "+v1alpha1.AssignmentPath,
		"PUT "+v1alpha1.BotsPath+"{name}"+v1alpha1.AvailabilitySuffix,
		"PUT "+v1alpha1.BotsPath+"{name}"+v1alpha1.TasksSegment+"{task}",
		"PUT "+v1alpha1.BotsPath+"{name}"+v1alpha1.TasksSegment+"{task}"+v1alpha1.ItemsSegment+"{item}",
		"PUT "+v1alpha1.BotsPath+"{name}"+v1alpha1.TasksSegment+"{task}"+v1alpha1.UsageSuffix,
		"PUT "+v1alpha1.BotsPath+"{name}"+v1alpha1.TasksSegment+"{task}"+v1alpha1.StepsSuffix,
		"GET "+v1alpha1.BotsPath+"{name}"+v1alpha1.MessagesSegment+"{message}"+v1alpha1.EnvironmentSuffix,
		"PUT "+v1alpha1.BotsPath+"{name}"+v1alpha1.MessagesSegment+"{message}"+v1alpha1.FilesSuffix,
		"PUT "+v1alpha1.BotsPath+"{name}"+v1alpha1.MessagesSegment+"{message}"+v1alpha1.SuggestionSuffix,
	)
	c.Done()
}
