package daemon

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// usageOf is what the daemon answers of the account's usage limits.
func usageOf(t *testing.T, s *service, id string) []v1alpha1.AccountUsage {
	t.Helper()
	list, err := s.Accounts("claude-code")
	require.NoError(t, err)
	for _, a := range list {
		if a.ID == id {
			return a.Usage
		}
	}
	require.Fail(t, "no such account")
	return nil
}

// used is a report of one limit of which so much is used.
func used(window string, percent float64, resetsAt time.Time) hosting.Usage {
	return hosting.Usage{Limits: []hosting.UsageLimit{{Window: window, Percent: &percent, ResetsAt: &resetsAt}}}
}

func TestReportUsage_CountsToTheAccountTheTaskStartedOnUntilTheWindowBeginsAnew(t *testing.T) {
	s, _, _, now, second := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	startTask(t, s, "mira", "m1")
	require.NoError(t, s.SetAccountOrder("claude-code", []string{second, accounts.DefaultID}))
	fiveHours, week := now.Add(2*time.Hour), now.Add(72*time.Hour)

	require.NoError(t, s.ReportUsage("instance-1", "mira", "t-m1", used(accounts.WindowWeek, 12, week)))
	require.NoError(t, s.ReportUsage("instance-1", "mira", "t-m1", used(accounts.WindowFiveHour, 57, fiveHours)))
	require.NoError(t, s.ReportUsage("instance-1", "mira", "t-another", used(accounts.WindowFiveHour, 99, fiveHours)))

	first, then := 57.0, 12.0
	assert.Equal(t, []v1alpha1.AccountUsage{
		{Window: accounts.WindowFiveHour, Percent: &first, ResetsAt: &fiveHours, AsOf: *now},
		{Window: accounts.WindowWeek, Percent: &then, ResetsAt: &week, AsOf: *now},
	}, usageOf(t, s, accounts.DefaultID))
	assert.Empty(t, usageOf(t, s, second))
	require.ErrorIs(t, s.ReportUsage("instance-2", "mira", "t-m1", used(accounts.WindowWeek, 1, week)), ErrNoHost)

	*now = fiveHours
	left := usageOf(t, s, accounts.DefaultID)
	require.Len(t, left, 1, "a window that began anew says nothing of now")
	assert.Equal(t, accounts.WindowWeek, left[0].Window)
}

func TestReportUsage_TellsAClientOfWhatIsNewAlone(t *testing.T) {
	s, _, _, now, _ := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	startTask(t, s, "mira", "m1")
	resets := now.Add(time.Hour)

	before := s.seq
	require.NoError(t, s.ReportUsage("instance-1", "mira", "t-m1", used(accounts.WindowWeek, 12, resets)))
	told := s.seq
	assert.Greater(t, told, before)
	require.NoError(t, s.ReportUsage("instance-1", "mira", "t-m1", used(accounts.WindowWeek, 12, resets)))
	assert.Equal(t, told, s.seq)
}

func TestReportUsage_AfterASignInIsNoWordOfTheNewLogin(t *testing.T) {
	s, _, _, _ := twoAccounts(t)
	said := used(accounts.WindowWeek, 80, s.clock().Add(time.Hour))
	startTask(t, s, "ada", "m1")
	require.NoError(t, s.ReportUsage("instance-1", "ada", "t-m1", said))
	require.Len(t, usageOf(t, s, accounts.DefaultID), 1)

	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	assert.Empty(t, usageOf(t, s, accounts.DefaultID), "the login may be another provider account's")
	require.NoError(t, s.ReportUsage("instance-1", "ada", "t-m1", said))
	assert.Empty(t, usageOf(t, s, accounts.DefaultID), "the task that still runs began on the login of before")
}

// The default of a place without login folders: the account's folder is the engine's own.
func TestReportUsage_OfATaskOfTheLoginBeforeRestsNoNewLogin(t *testing.T) {
	s, stub, store := claudeSignInPlace(t)
	account, err := store.Create("Main")
	require.NoError(t, err)
	_, _, err = s.PutObject(v1alpha1.KindBot, "mira", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"mira"},"spec":{"persona":{"role":"Dev"},"agent":{"harness":"claude-code"}}}`), Precondition{})
	require.NoError(t, err)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")
	_, err = s.EngineAccount("mira")
	require.NoError(t, err)
	refused := used(accounts.WindowWeek, 100, time.Now().Add(time.Hour))
	refused.Limits[0].Limited, refused.Refused, refused.ResumesAt = true, true, refused.Limits[0].ResetsAt
	state := func() accounts.Account {
		t.Helper()
		list, err := store.List("claude-code")
		require.NoError(t, err)
		require.Len(t, list, 1)
		return list[0]
	}
	signIn := func() {
		t.Helper()
		_, err := s.StartLogin(t.Context(), "claude-code", account.ID)
		require.NoError(t, err)
		claudeSession(t, s, v1alpha1.SessionWaitingForCode)
		close(stub.run.authorised)
		claudeSession(t, s, v1alpha1.SessionSucceeded)
	}

	// Control: a task that began on the login rests it, and the next sign-in ends the rest.
	startTask(t, s, "mira", "m1")
	require.NoError(t, s.ReportUsage("instance-1", "mira", "t-m1", refused))
	endTask(t, s, "mira", "m1", "Something went wrong")
	require.Equal(t, accounts.StateResting, state().State)
	require.NotEmpty(t, state().Usage)
	signIn()
	require.Equal(t, accounts.StateReady, state().State)
	require.Empty(t, state().Usage)

	for name, words := range map[string]string{"m2": "Something went wrong", "m3": "You've hit your weekly limit", "m4": "OAuth token has expired. Please run /login"} {
		_, err = s.EngineAccount("mira")
		require.NoError(t, err)
		startTask(t, s, "mira", name)
		require.NoError(t, s.ReportUsage("instance-1", "mira", "t-"+name, refused))
		signIn()
		require.NoError(t, s.ReportUsage("instance-1", "mira", "t-"+name, refused))
		endTask(t, s, "mira", name, words)
		assert.Equal(t, accounts.StateReady, state().State, words)
		assert.Empty(t, state().Usage, words)
	}
}

func TestAccountFailed_ARefusalTheEngineReportedRestsTheAccountNoLongerThanItsWindow(t *testing.T) {
	const day = 24 * time.Hour
	for label, c := range map[string]struct {
		words   string
		window  string
		limited bool
		resumes time.Duration
		state   accounts.State
		rests   time.Duration
	}{
		"until the time it named":           {"Something went wrong", accounts.WindowWeek, true, 90 * time.Minute, accounts.StateResting, 90 * time.Minute},
		"five hours at most":                {"Something went wrong", accounts.WindowFiveHour, true, 3000 * day, accounts.StateResting, 5 * time.Hour},
		"a week at most":                    {"Something went wrong", accounts.WindowWeek, true, 3000 * day, accounts.StateResting, 7 * day},
		"five hours at most in words":       {"You've hit your 5-hour limit. Try again in 900 days.", accounts.WindowWeek, false, 0, accounts.StateResting, 5 * time.Hour},
		"one model's in words":              {"You've hit your Opus limit. Try again in 2 days.", accounts.WindowWeek, false, 0, accounts.StateResting, 2 * day},
		"a week at most for one model's":    {"You've hit your Opus limit. Try again in 900 days.", accounts.WindowWeek, false, 0, accounts.StateResting, 7 * day},
		"a week at most in words":           {"You've hit your limit. Try again in 900 days.", accounts.WindowWeek, false, 0, accounts.StateResting, 7 * day},
		"none for a limit that is not its":  {"Something went wrong", "opusWeek", true, time.Hour, accounts.StateReady, 0},
		"none for one that is not reached":  {"Something went wrong", accounts.WindowWeek, false, time.Hour, accounts.StateReady, 0},
		"none for a login that was refused": {"OAuth token has expired. Please run /login", accounts.WindowWeek, true, time.Hour, accounts.StateExpired, 0},
	} {
		t.Run(label, func(t *testing.T) {
			s, store, _, now, _ := accountPlace(t)
			_, err := s.EngineAccount("mira")
			require.NoError(t, err)
			startTask(t, s, "mira", "m1")
			said := used(c.window, 100, now.Add(time.Hour))
			said.Limits[0].Limited = c.limited
			if c.resumes > 0 {
				at := now.Add(c.resumes)
				said.Refused, said.ResumesAt = true, &at
			}
			require.NoError(t, s.ReportUsage("instance-1", "mira", "t-m1", said))
			endTask(t, s, "mira", "m1", c.words)

			list, err := store.List("claude-code")
			require.NoError(t, err)
			assert.Equal(t, c.state, list[0].State)
			if c.rests > 0 {
				require.NotNil(t, list[0].RestUntil)
				assert.Equal(t, now.Add(c.rests), *list[0].RestUntil)
			}
		})
	}
}

// The engine was refused, and then says that no limit of the account's own is reached.
func TestAccountFailed_ARefusalThatWasLiftedRestsNothing(t *testing.T) {
	s, store, _, now, _ := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	startTask(t, s, "mira", "m1")
	refused := used(accounts.WindowWeek, 100, now.Add(time.Hour))
	refused.Limits[0].Limited, refused.Refused = true, true
	require.NoError(t, s.ReportUsage("instance-1", "mira", "t-m1", refused))
	require.NoError(t, s.ReportUsage("instance-1", "mira", "t-m1", used(accounts.WindowWeek, 20, now.Add(time.Hour))))
	endTask(t, s, "mira", "m1", "Something went wrong")

	list, err := store.List("claude-code")
	require.NoError(t, err)
	assert.Equal(t, accounts.StateReady, list[0].State)
}
