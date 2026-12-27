package accounts_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

var noon = time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

// The texts are the wording each engine documents for the failure, fixtured as written. They were not
// recorded from a live account: the final run on a real PC records and checks them (verify-on-pc).
func TestClassify_ReadsEachEnginesUsageLimitAndItsReset(t *testing.T) {
	for name, c := range map[string]struct {
		harness, text string
		resumes       time.Time
	}{
		"claude epoch":       {"claude-code", "Claude AI usage limit reached|1797080400", time.Unix(1797080400, 0)},
		"claude clock":       {"claude-code", "You've hit your limit · resets 3pm", time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)},
		"claude clock past":  {"claude-code", "Weekly limit reached ∙ resets 9am", time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)},
		"claude session":     {"claude-code", "You've hit your session limit · resets 3pm", time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)},
		"claude zone":        {"claude-code", "You've hit your 5-hour limit · resets 9:10pm (Asia/Seoul)", time.Date(2026, 12, 12, 12, 10, 0, 0, time.UTC)},
		"claude zone past":   {"claude-code", "You've hit your weekly limit · resets 8pm (Asia/Seoul)", time.Date(2026, 12, 13, 11, 0, 0, 0, time.UTC)},
		"claude model":       {"claude-code", "Opus limit reached ∙ resets 3pm", time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)},
		"claude day":         {"claude-code", "You've hit your weekly limit · resets Dec 16, 9am", time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)},
		"claude day zone":    {"claude-code", "You've hit your weekly limit · resets Dec 16 at 8:30pm (Asia/Seoul)", time.Date(2026, 12, 16, 11, 30, 0, 0, time.UTC)},
		"claude day past":    {"claude-code", "You've hit your weekly limit · resets Dec 12, 9am", time.Time{}},
		"claude day of none": {"claude-code", "You've hit your weekly limit · resets Foo 40, 9am", time.Time{}},
		"claude none":        {"claude-code", "You've hit your usage limit", time.Time{}},
		"codex duration":     {"codex", "You've hit your usage limit. Upgrade to Pro or try again in 4 days 5 hours 3 minutes.", noon.Add(4*24*time.Hour + 5*time.Hour + 3*time.Minute)},
		"codex date":         {"codex", "You've hit your usage limit. Try again at Dec 14th, 2026 3:45 PM.", time.Date(2026, 12, 14, 15, 45, 0, 0, time.UTC)},
		"claude past a week": {"claude-code", "You've hit your usage limit. Try again in 20 days.", noon.Add(7 * 24 * time.Hour)},
		"codex past a week":  {"codex", "You've hit your usage limit. Try again at Dec 31st, 2026 3:45 PM.", time.Date(2026, 12, 31, 15, 45, 0, 0, time.UTC)},
		"codex past a month": {"codex", "You've hit your usage limit. Try again in 45 days.", noon.Add(30 * 24 * time.Hour)},
		"codex code":         {"codex", `{"error":{"type":"usage_limit_reached","resets_in_seconds":100}}`, time.Time{}},
		"opencode":           {"opencode", "Error: usage limit reached, try again in 2 hours", noon.Add(2 * time.Hour)},
	} {
		t.Run(name, func(t *testing.T) {
			v := accounts.Classify(c.harness, "stderr noise\n"+c.text+"\n", noon)
			assert.Equal(t, accounts.CauseUsageLimit, v.Cause)
			assert.True(t, c.resumes.Equal(v.ResumesAt), "resumes at %v, want %v", v.ResumesAt, c.resumes)
		})
	}
}

func TestClassify_ReadsADayOfTheNextYear(t *testing.T) {
	for _, day := range []string{"Jan 2, 9am", "Jan 2, 2027, 9am", "Jan 2, 2027 at 9am", "January 2nd 2027 9:00 AM"} {
		v := accounts.Classify("claude-code", "You've hit your weekly limit · resets "+day, time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))

		assert.Equal(t, time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC), v.ResumesAt, day)
	}
	v := accounts.Classify("claude-code", "You've hit your weekly limit · resets Jan 2, 2026, 9am", time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))
	assert.Zero(t, v.ResumesAt, "a day that is past")
}

func TestClassify_ReadsALoginItsProviderRefused(t *testing.T) {
	for name, c := range map[string]struct{ harness, text string }{
		"claude":   {"claude-code", "API Error: 401 {\"type\":\"authentication_error\",\"message\":\"OAuth token has expired\"}"},
		"codex":    {"codex", "Your access token could not be refreshed because your refresh token was already used. Please log out and sign in again."},
		"opencode": {"opencode", "Error: invalid_grant"},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, accounts.CauseUnauthorized, accounts.Classify(c.harness, c.text, noon).Cause)
		})
	}
}

func TestClassify_LeavesAnOrdinaryFailureAndAnUnknownEngineAlone(t *testing.T) {
	assert.Equal(t, accounts.CauseNone, accounts.Classify("codex", "the tests failed: 3 of 40", noon).Cause)
	assert.Equal(t, accounts.CauseNone, accounts.Classify("antigravity", "You've hit your usage limit", noon).Cause)
	assert.Equal(t, accounts.CauseNone, accounts.Classify("codex", "", noon).Cause)
}

// TestClassify_LeavesFreeTextThatOnlyMentionsALimitOrAStatusAlone holds that an engine's error shape
// is what is matched: a program the task ran, or a Bot writing about limits, must not rest or expire
// an account.
func TestClassify_LeavesFreeTextThatOnlyMentionsALimitOrAStatusAlone(t *testing.T) {
	for name, c := range map[string]struct{ harness, text string }{
		"claude 401 in a test log":        {"claude-code", "FAIL: expected 200, got 401\nGET /me 401 Unauthorized"},
		"claude money that ran out":       {"claude-code", "Credit balance is too low"},
		"claude a spend limit":            {"claude-code", "You've hit your monthly spend limit"},
		"claude prose on a limit":         {"claude-code", "I added a handler for when the usage limit reached message arrives"},
		"codex 401 in a test log":         {"codex", "request failed with status 401 Unauthorized from the fixture server"},
		"codex unauthorized word":         {"codex", "the Unauthorized error type is declared in errors.go"},
		"codex quota in a diff":           {"codex", "+ if quota exceeded { retry() }"},
		"opencode an empty balance":       {"opencode", `{"error":{"type":"insufficient_quota","code":"insufficient_quota"}}`},
		"opencode too many requests":      {"opencode", "Error: too many requests, retry later"},
		"opencode rate limit body":        {"opencode", `{"error":{"type":"rate_limit_error","message":"slow down"}}`},
		"opencode sign in again in prose": {"opencode", "the docs say to sign in again after a password change"},
		"opencode a limit in a sentence":  {"opencode", "this change adds a usage limit to the API"},
		"opencode 401 not at the start":   {"opencode", "the proxy answered with 401 and the test expected it"},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, accounts.CauseNone, accounts.Classify(c.harness, c.text, noon).Cause)
		})
	}
}

func TestClassify_ReadsTheEndOfALongTextAlone(t *testing.T) {
	long := "You've hit your usage limit.\n" + string(make([]byte, 20<<10)) + "all fine"
	assert.Equal(t, accounts.CauseNone, accounts.Classify("codex", long, noon).Cause)
}

func TestEmptyBalance_IsAnEnginesErrorAndNoFreeText(t *testing.T) {
	for name, text := range map[string]string{
		"claude-code":      "Credit balance is too low",
		"its API's words":  `API Error: 400 {"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low to access the Anthropic API."}}`,
		"a billing error":  `API Error: 400 {"type":"error","error":{"type":"billing_error"}}`,
		"codex":            "■ Quota exceeded. Check your plan and billing details.",
		"a provider's own": `{"error":{"type":"insufficient_quota","code":"insufficient_quota"}}`,
	} {
		assert.True(t, accounts.EmptyBalance(text), name)
	}
	for name, text := range map[string]string{
		"a Bot that writes about it": "The customer said the credit balance is too low, so I added a note.",
		"a usage limit":              "You've hit your usage limit.",
		"a Bot that quotes the JSON": `The log held "message":"Your credit balance is too low", so I looked further. API Error: 500 {"type":"error","error":{"type":"api_error","message":"Internal server error"}}`,
		"a rate limit":               `{"error":{"type":"rate_limit_error"}}`,
	} {
		assert.False(t, accounts.EmptyBalance(text), name)
	}
}
