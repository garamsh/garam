package loginrun

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

func TestCodexUsage_KeepsTheKnownWindowsOfTheLoginsOwnWorkspace(t *testing.T) {
	percent := func(v float64) *float64 { return &v }
	at := time.Unix(1798000000, 0).UTC()
	week := accounts.Usage{Window: accounts.WindowWeek, Percent: percent(17), ResetsAt: &at}
	for name, c := range map[string]struct {
		raw  string
		want []accounts.Usage
	}{
		"both, in any place": {
			`{"accountId":"w","rateLimits":{"primary":{"usedPercent":17,"windowDurationMins":10080,"resetsAt":1798000000},"secondary":{"usedPercent":104,"windowDurationMins":300,"resetsAt":null}}}`,
			[]accounts.Usage{week, {Window: accounts.WindowFiveHour, Percent: percent(100), Limited: true}},
		},
		"one, and one of another length": {
			`{"accountId":null,"rateLimits":{"primary":{"usedPercent":17,"windowDurationMins":10080,"resetsAt":1798000000},"secondary":{"usedPercent":5,"windowDurationMins":1440,"resetsAt":1}}}`,
			[]accounts.Usage{week},
		},
		"a free account's thirty days": {
			`{"rateLimits":{"primary":{"usedPercent":17,"windowDurationMins":43200,"resetsAt":1798000000},"secondary":null}}`,
			[]accounts.Usage{{Window: accounts.WindowMonth, Percent: percent(17), ResetsAt: &at}},
		},
		"one of no length":     {`{"rateLimits":{"primary":{"usedPercent":17,"windowDurationMins":null,"resetsAt":1798000000},"secondary":null}}`, nil},
		"another workspace's":  {`{"accountId":"v","rateLimits":{"primary":{"usedPercent":17,"windowDurationMins":10080,"resetsAt":1798000000}}}`, nil},
		"another shape":        {`{"rateLimits":[]}`, nil},
		"nothing of any limit": {`{"rateLimits":{"primary":null,"secondary":null}}`, nil},
	} {
		assert.Equal(t, c.want, codexUsage([]byte(`{"id":3,"result":`+c.raw+`}`), "w"), name)
	}
	assert.Nil(t, codexUsage(nil, "w"), "no answer")
	assert.Nil(t, codexUsage([]byte(`{"id":3,"error":{"code":-32603,"message":"failed to fetch codex rate limits"}}`), "w"))
}
