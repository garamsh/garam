package v1alpha1_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	v1alpha1 "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

func TestCheckReport_REP1(t *testing.T) {
	since := "2026-11-29T10:00:00Z"
	for label, ok := range map[string]v1alpha1.Report{
		"available":                {Available: true, Reason: "Available", Since: since, ObservedGeneration: 2},
		"not available":            {Reason: "WaitingForWorkspace", Since: since, Message: "the workspace is pending"},
		"a reason a release added": {Reason: "Draining", Since: since},
		"an offset since":          {Reason: "Failed", Since: "2026-11-29T19:00:00+09:00"},
		"a message of 1 KiB":       {Reason: "Failed", Since: since, Message: strings.Repeat("m", v1alpha1.MaxMessageBytes)},
	} {
		assert.NoError(t, v1alpha1.CheckReport(ok), label)
	}
	for label, bad := range map[string]v1alpha1.Report{
		"no reason":                       {Since: since},
		"a reason not in a reason's form": {Reason: "waiting for workspace", Since: since},
		"a reason starting with a digit":  {Reason: "1Failed", Since: since},
		"available with another reason":   {Available: true, Reason: "Failed", Since: since},
		"not available, reason Available": {Reason: "Available", Since: since},
		"no since":                        {Reason: "Failed"},
		"a since not RFC 3339":            {Reason: "Failed", Since: "2026-11-29 10:00:00"},
		"a zero since":                    {Reason: "Failed", Since: "0001-01-01T00:00:00Z"},
		"a negative observedGeneration":   {Reason: "Failed", Since: since, ObservedGeneration: -1},
		"a message over 1 KiB":            {Reason: "Failed", Since: since, Message: strings.Repeat("m", v1alpha1.MaxMessageBytes+1)},
	} {
		assert.Error(t, v1alpha1.CheckReport(bad), label)
	}
}

func TestCheckTask_TASK1(t *testing.T) {
	links := func(n int) []daemon.Link {
		return slices.Repeat([]daemon.Link{{URL: "https://example.test/pr/1", Title: "the change"}}, n)
	}
	for label, ok := range map[string]struct {
		id   string
		task v1alpha1.Task
	}{
		"in hand":                   {"t-1", v1alpha1.Task{Summary: "review the change"}},
		"ended with 10 links":       {"t-1", v1alpha1.Task{Summary: "review", Outcome: "done", Links: links(v1alpha1.MaxLinks)}},
		"an outcome added later":    {"t-1", v1alpha1.Task{Summary: "review", Outcome: "timed_out"}},
		"200 characters, 600 bytes": {"t-1", v1alpha1.Task{Summary: strings.Repeat("\uac00", v1alpha1.MaxSummary)}},
	} {
		assert.NoError(t, v1alpha1.CheckTask(ok.id, ok.task), label)
	}
	link := func(url string) v1alpha1.Task {
		return v1alpha1.Task{Summary: "review", Outcome: "done", Links: []daemon.Link{{URL: url}}}
	}
	for label, bad := range map[string]struct {
		id   string
		task v1alpha1.Task
	}{
		"an identifier that is no DNS label": {"T_1", v1alpha1.Task{Summary: "review"}},
		"no summary":                         {"t-1", v1alpha1.Task{}},
		"a summary of two lines":             {"t-1", v1alpha1.Task{Summary: "one\ntwo"}},
		"a summary over 200 characters":      {"t-1", v1alpha1.Task{Summary: strings.Repeat("s", v1alpha1.MaxSummary+1)}},
		"an outcome not in its form":         {"t-1", v1alpha1.Task{Summary: "review", Outcome: "Done well"}},
		"links on a task in hand":            {"t-1", v1alpha1.Task{Summary: "review", Links: links(1)}},
		"11 links":                           {"t-1", v1alpha1.Task{Summary: "review", Outcome: "done", Links: links(v1alpha1.MaxLinks + 1)}},
		"a link of another scheme":           {"t-1", link("file:///etc/passwd")},
		"a link over 2048 bytes":             {"t-1", link("https://example.test/" + strings.Repeat("p", v1alpha1.MaxLinkURL))},
	} {
		assert.Error(t, v1alpha1.CheckTask(bad.id, bad.task), label)
	}
}

func TestCheckItem_ITEM1(t *testing.T) {
	for label, ok := range map[string]struct {
		id   string
		item v1alpha1.Item
	}{
		"running":          {"i-1", v1alpha1.Item{Summary: "Subagent Explore"}},
		"ended with steps": {"i-1", v1alpha1.Item{Summary: "Subagent Explore", Outcome: "done", Steps: slices.Repeat([]string{"Grep"}, v1alpha1.MaxItemSteps)}},
	} {
		assert.NoError(t, v1alpha1.CheckItem("t-1", ok.id, ok.item), label)
	}
	for label, bad := range map[string]struct {
		id   string
		item v1alpha1.Item
	}{
		"an identifier that is no DNS label": {"I_1", v1alpha1.Item{Summary: "Subagent"}},
		"no summary":                         {"i-1", v1alpha1.Item{}},
		"a summary of two lines":             {"i-1", v1alpha1.Item{Summary: "one\ntwo"}},
		"an outcome not in its form":         {"i-1", v1alpha1.Item{Summary: "Subagent", Outcome: "Done well"}},
		"51 steps":                           {"i-1", v1alpha1.Item{Summary: "Subagent", Steps: slices.Repeat([]string{"Grep"}, v1alpha1.MaxItemSteps+1)}},
		"an empty step":                      {"i-1", v1alpha1.Item{Summary: "Subagent", Steps: []string{""}}},
		"a step over 128 characters":         {"i-1", v1alpha1.Item{Summary: "Subagent", Steps: []string{strings.Repeat("s", v1alpha1.MaxStep+1)}}},
	} {
		assert.Error(t, v1alpha1.CheckItem("t-1", bad.id, bad.item), label)
	}
	assert.Error(t, v1alpha1.CheckItem("T_1", "i-1", v1alpha1.Item{Summary: "Subagent"}), "a task that is no DNS label")
}

func TestCheckUsage_USAGE1(t *testing.T) {
	part := func(of float64) *float64 { return &of }
	at := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	for label, ok := range map[string]v1alpha1.Usage{
		"both windows":     {Limits: []v1alpha1.UsageLimit{{Window: "fiveHour", Percent: part(0)}, {Window: "week", Percent: part(100), Limited: true, ResetsAt: &at}}},
		"a refusal alone":  {Refused: true, ResumesAt: &at},
		"a refusal's end":  {Limits: []v1alpha1.UsageLimit{}},
		"a window to come": {Limits: []v1alpha1.UsageLimit{{Window: "month"}}},
	} {
		assert.NoError(t, v1alpha1.CheckUsage("t-1", ok), label)
	}
	many := v1alpha1.Usage{}
	for i := range v1alpha1.MaxUsageLimits + 1 {
		many.Limits = append(many.Limits, v1alpha1.UsageLimit{Window: fmt.Sprintf("w%d", i)})
	}
	for label, bad := range map[string]v1alpha1.Usage{
		"nothing said":           {},
		"too many limits":        many,
		"a window of no form":    {Limits: []v1alpha1.UsageLimit{{Window: "Five hours"}}},
		"a window named twice":   {Limits: []v1alpha1.UsageLimit{{Window: "week"}, {Window: "week"}}},
		"less than none":         {Limits: []v1alpha1.UsageLimit{{Window: "week", Percent: part(-1)}}},
		"more than all":          {Limits: []v1alpha1.UsageLimit{{Window: "week", Percent: part(100.5)}}},
		"a resume of no refusal": {Limits: []v1alpha1.UsageLimit{{Window: "week"}}, ResumesAt: &at},
	} {
		assert.Error(t, v1alpha1.CheckUsage("t-1", bad), label)
	}
	assert.Error(t, v1alpha1.CheckUsage("T_1", v1alpha1.Usage{Refused: true}), "a task that is no DNS label")
}

func TestCheckSuggestion_SUGGEST1(t *testing.T) {
	if err := v1alpha1.CheckSuggestion("m-1", v1alpha1.Suggestion{Text: "run the tests"}); err != nil {
		t.Errorf("a suggestion of one line is refused: %v", err)
	}
	long := strings.Repeat("s", v1alpha1.MaxSuggestionBytes+1)
	for name, text := range map[string]string{"empty": "", "long": long, "two lines": "a\nb", "a character nobody sees": "a\u200bb"} {
		err := v1alpha1.CheckSuggestion("m-1", v1alpha1.Suggestion{Text: text})
		if err == nil {
			t.Errorf("%s: taken", name)
		} else if text != "" && strings.Contains(err.Error(), text) {
			t.Errorf("%s: the refusal says the text", name)
		}
	}
	if err := v1alpha1.CheckSuggestion("M 1", v1alpha1.Suggestion{Text: "x"}); err == nil {
		t.Error("a message identifier that is not of MSG-1's form is taken")
	}
}
