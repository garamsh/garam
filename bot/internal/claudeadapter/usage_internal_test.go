package claudeadapter

import (
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// TestReadStream_ReportsTheUsageTheHarnessNames reads lines as Claude Code 2.1.354 wrote them where a
// stand-in of its provider answered with the headers of a subscription's limits.
func TestReadStream_ReportsTheUsageTheHarnessNames(t *testing.T) {
	const windows = `"unifiedWindows":{"five_hour":{"utilization":0.42,"resetsAt":1798000000,"status":"allowed"},"seven_day":{"utilization":0.17,"resetsAt":1798400000,"status":"allowed"}}`
	const both = `{"window":"fiveHour","percent":42,"resetsAt":"2026-12-23T04:26:40Z"},{"window":"week","percent":17,"resetsAt":"2026-12-27T19:33:20Z"}`
	for name, c := range map[string]struct{ info, want string }{
		"both windows": {`"status":"allowed","resetsAt":1798000000,"rateLimitType":"five_hour","isUsingOverage":false,` + windows, `{"limits":[` + both + `]}`},
		"one window, as an earlier release says it": {
			`"status":"allowed_warning","resetsAt":1798400000,"rateLimitType":"seven_day","utilization":0.93`,
			`{"limits":[{"window":"week","percent":93,"resetsAt":"2026-12-27T19:33:20Z"}]}`,
		},
		"a warning with no value": {`"status":"allowed","rateLimitType":"five_hour"`, `{"limits":[{"window":"fiveHour"}]}`},
		"refused": {
			`"status":"rejected","resetsAt":1798000000,"rateLimitType":"five_hour","unifiedWindows":{"five_hour":{"utilization":1.04,"resetsAt":1798000000,"status":"rejected"}}`,
			`{"limits":[{"window":"fiveHour","percent":100,"limited":true,"resetsAt":"2026-12-23T04:26:40Z"}],"refused":true,"resumesAt":"2026-12-23T04:26:40Z"}`,
		},
		"past a limit on credits": {
			`"status":"rejected","resetsAt":1798000000,"rateLimitType":"five_hour","isUsingOverage":true`,
			`{"limits":[{"window":"fiveHour","limited":true,"resetsAt":"2026-12-23T04:26:40Z"}]}`,
		},
		"refused over a limit of one model": {`"status":"rejected","resetsAt":1798000000,"rateLimitType":"seven_day_opus"`, ""},
		"values that are none":              {`"status":"allowed","rateLimitType":"five_hour","utilization":-1,"resetsAt":999999999999999`, `{"limits":[{"window":"fiveHour"}]}`},
		"nothing of the account":            {`"status":"allowed"`, ""},
		"another shape":                     {`"status":["allowed"]`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			line := `{"type":"rate_limit_event","rate_limit_info":{` + c.info + `},"uuid":"u","session_id":"s"}`
			var got []v1alpha1.Event

			end := readStream(strings.NewReader(line+"\n"+line+"\n"), slog.New(slog.DiscardHandler), true, func(e v1alpha1.Event) { got = append(got, e) }, nil)

			assert.False(t, end.Answered, "it is no answer of the model's")
			assert.Empty(t, end.Notices)
			if c.want == "" {
				assert.Empty(t, got)
				return
			}
			require.Len(t, got, 1, "said again, it is no news")
			assert.Equal(t, v1alpha1.EventUsage, got[0].Type)
			said, err := json.Marshal(got[0].Usage)
			require.NoError(t, err)
			assert.JSONEq(t, c.want, string(said))
		})
	}
}

func TestReadStream_LiftsARefusalTheHarnessNoLongerSays(t *testing.T) {
	const refused = `"status":"rejected","resetsAt":1798000000,"rateLimitType":"five_hour"`
	for name, c := range map[string]struct {
		info string
		want bool
	}{
		"allowed, of no window":           {`"status":"allowed"`, false},
		"allowed, of one model":           {`"status":"allowed","rateLimitType":"seven_day_opus"`, false},
		"going on past it, on credits":    {`"status":"rejected","isUsingOverage":true,"rateLimitType":"five_hour"`, false},
		"refused over a limit of a model": {`"status":"rejected","resetsAt":1798400000,"rateLimitType":"seven_day_opus"`, true},
		"so, with the account's own not reached": {
			`"status":"rejected","rateLimitType":"seven_day_opus","unifiedWindows":{"five_hour":{"utilization":0.1,"status":"allowed"},"seven_day":{"utilization":0.2,"status":"allowed"}}`, false,
		},
		"so, with one of the account's own reached": {
			`"status":"rejected","rateLimitType":"seven_day_opus","unifiedWindows":{"five_hour":{"utilization":1,"resetsAt":1798000000,"status":"rejected"},"seven_day":{"utilization":0.2,"status":"allowed"}}`, true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			var last *v1alpha1.Usage
			lines := ""
			for _, info := range []string{refused, c.info} {
				lines += `{"type":"rate_limit_event","rate_limit_info":{` + info + "}}\n"
			}

			readStream(strings.NewReader(lines), slog.New(slog.DiscardHandler), true, func(e v1alpha1.Event) { last = e.Usage }, nil)

			require.NotNil(t, last)
			assert.Equal(t, c.want, last.Refused)
			assert.Equal(t, c.want, last.ResumesAt != nil)
		})
	}
}
