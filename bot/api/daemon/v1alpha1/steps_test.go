package v1alpha1_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

func TestCheckStep_STEPS2(t *testing.T) {
	ok := func() v1alpha1.StepContent {
		return v1alpha1.StepContent{ID: "toolu_1", Kind: agent.ToolKindCommand, State: v1alpha1.StepRunning}
	}
	assert.NoError(t, v1alpha1.CheckStep(ok()))
	for name, change := range map[string]func(*v1alpha1.StepContent){
		"no id":                      func(s *v1alpha1.StepContent) { s.ID = "" },
		"a parent of another form":   func(s *v1alpha1.StepContent) { s.Parent = "a b" },
		"a name of two lines":        func(s *v1alpha1.StepContent) { s.Name = "a\nb" },
		"a kind of another form":     func(s *v1alpha1.StepContent) { s.Kind = "Web Search" },
		"a state that is none":       func(s *v1alpha1.StepContent) { s.State = "waiting" },
		"a label over 120":           func(s *v1alpha1.StepContent) { s.Label = strings.Repeat("a", v1alpha1.MaxStepTitle+1) },
		"a subject of two lines":     func(s *v1alpha1.StepContent) { s.Subject = "a\nb" },
		"a name that reorders text":  func(s *v1alpha1.StepContent) { s.Name = "a\u202eb" },
		"a tool of no width":         func(s *v1alpha1.StepContent) { s.Tool = "a\u200bb" },
		"a label that reorders text": func(s *v1alpha1.StepContent) { s.Label = "a\u202eb" },
		"a title with a control":     func(s *v1alpha1.StepContent) { s.Title = "a\x1bb" },
		"a subject of no width":      func(s *v1alpha1.StepContent) { s.Subject = "a\u200bb" },
		"a command over 2 KiB":       func(s *v1alpha1.StepContent) { s.Command = strings.Repeat("a", v1alpha1.MaxStepCommand+1) },
		"an output over 32 KiB":      func(s *v1alpha1.StepContent) { s.Output = strings.Repeat("a", v1alpha1.MaxStepOutput+1) },
		"a cut smaller than what is": func(s *v1alpha1.StepContent) { s.Output, s.OutputCut = "abc", &agent.Cut{Bytes: 1} },
	} {
		s := ok()
		change(&s)
		assert.Error(t, v1alpha1.CheckStep(s), name)
	}
}
