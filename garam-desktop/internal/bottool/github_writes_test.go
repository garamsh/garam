package bottool_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/githubread"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// writing is what the GitHub tools wrote, and what each write answers.
type writing struct {
	made []any
	// on are the repositories' switches, and unseen why a merge is the
	// owner's to allow.
	on     githubread.Switches
	unseen string
	// seen is the number the last one was held to.
	seen int64
	err  error
}

func (w *writing) take(what any) (githubread.Written, error) {
	w.made = append(w.made, what)
	return githubread.Written{Number: 7, URL: "https://github.com/o/r/pull/7"}, w.err
}

func (w *writing) Connector(context.Context, string) (string, error) { return "github", nil }

// pickedNumbers are GitHub's numbers of the repositories picked.
var pickedNumbers = map[string]int64{"o/r": 100, "o/s": 200}

func (w *writing) Identify(_ context.Context, _, repository string) (int64, error) {
	return pickedNumbers[repository], nil
}

func (w *writing) WritePull(_ context.Context, _ string, p githubread.PullWrite) (githubread.Written, error) {
	return w.take(p)
}

func (w *writing) WriteIssue(_ context.Context, _ string, i githubread.IssueWrite) (githubread.Written, error) {
	return w.take(i)
}

func (w *writing) Comment(_ context.Context, _ string, c githubread.Comment) (githubread.Written, error) {
	return w.take(c)
}

func (w *writing) Review(_ context.Context, _ string, r githubread.Review) (githubread.Written, error) {
	return w.take(r)
}

func (w *writing) ControlRun(_ context.Context, _ string, c githubread.RunControl) (githubread.Written, error) {
	return w.take(c)
}

func (w *writing) Fetch(ctx context.Context, _ string, f githubread.Fetch) (githubread.Fetched, error) {
	w.seen = githubread.Seen(ctx)
	w.made = append(w.made, f)
	return githubread.Fetched{DefaultBranch: "main"}, w.err
}

func (w *writing) Push(ctx context.Context, _ string, p githubread.Push) (githubread.Pushed, error) {
	w.seen = githubread.Seen(ctx)
	w.made = append(w.made, p)
	return githubread.Pushed{Branch: p.Branch, Commit: p.Commit}, w.err
}

func (w *writing) Switches(context.Context, string, string) (githubread.Switches, error) {
	return w.on, nil
}

func (w *writing) Unseen(context.Context, string, string, int) (string, error) { return w.unseen, nil }

func (w *writing) Merge(ctx context.Context, _ string, m githubread.Merge) (githubread.Written, error) {
	w.seen = githubread.Seen(ctx)
	return w.take(m)
}

func (w *writing) Approve(_ context.Context, _ string, a githubread.Approval) (githubread.Written, error) {
	return w.take(a)
}

func (w *writing) StartWorkflow(_ context.Context, _ string, s githubread.Start) (githubread.Written, error) {
	return w.take(s)
}

func (w *writing) Release(_ context.Context, _ string, r githubread.ReleaseWrite) (githubread.Written, error) {
	return w.take(r)
}

// writers are the owner's bots mira, noor and org, which an organization
// restricts.
type writers struct{}

func (writers) List(context.Context) ([]participant.Participant, error) {
	return []participant.Participant{
		{ID: "mira", Kind: participant.KindBot}, {ID: "noor", Kind: participant.KindBot},
		{ID: "org", Kind: participant.KindBot},
	}, nil
}

// ownersWords is the message of a turn of the owner's chat.
func ownersWords() *message.Message {
	return &message.Message{ID: "t1", Kind: message.KindChat, Sender: participant.OwnerID, Own: true}
}

func writingService(kept *messages, github *writing, opts ...bottool.Option) bottool.Service {
	if kept.given == nil {
		kept.given = map[string][]string{"mira": {"github"}}
	}
	restricted := func(_ context.Context, bot string) (bool, error) { return bot == "org", nil }
	return bottool.NewService(kept, writers{}, newDocuments(), newBoard(), bottool.Coworks{}, githubOwned(), nil,
		restricted, append([]bottool.Option{bottool.WithGitHubWrites(github)}, opts...)...)
}

const aComment = `{"repository":"o/r","number":7,"body":"done"}`

// Pressed again over given work, the turn asks what others asked.
func TestCall_GivenWorkPressedAgainReachesNoGitHub(t *testing.T) {
	again := ownersWords()
	again.Pressed, again.OfGiven = true, true
	github := &writing{}
	s := writingService(&messages{handles: again}, github, bottool.WithGitHubReads(&reading{}))

	for _, c := range []bottool.Call{
		call(bottool.CommentOnGitHub, aComment),
		call(bottool.ReadPullRequest, `{"repository":"o/r","number":7}`),
		call(bottool.FetchBranches, `{"repository":"o/r","folder":"r","branches":["dev"]}`),
	} {
		assert.True(t, s.Call(t.Context(), c).Failed, c.Name)
	}

	assert.Empty(t, github.made)
}

// The table of ADR-0506 decision 5, as the first version keeps it.
func TestCall_AGitHubWriteByWhoTheTurnWorksFor(t *testing.T) {
	from := func(change func(m *message.Message)) *message.Message {
		m := ownersWords()
		change(m)
		return m
	}
	for name, c := range map[string]struct {
		handles *message.Message
		woken   bool
		work    bool
		made    bool
	}{
		"the owner's chat": {handles: ownersWords(), made: true},
		"an automation of the owner's": {handles: from(func(m *message.Message) {
			m.Own, m.Automation = false, "a1"
		}), made: true},
		"another bot of the owner's": {handles: from(func(m *message.Message) {
			m.Own, m.Sender = false, "noor"
		})},
		"a wake": {handles: from(func(m *message.Message) { m.Wake, m.Own = true, false })},
		"a task's result": {handles: from(func(m *message.Message) {
			m.Own, m.Sender, m.Result = false, "noor", true
		})},
		"a turn garam started": {handles: ownersWords(), woken: true},
		"work given to it":     {handles: ownersWords(), work: true},
		"what the hub sends as the owner": {handles: from(func(m *message.Message) {
			m.Own = false
		})},
		"an organization's work": {handles: from(func(m *message.Message) { m.ForOrganization = true })},
		"mail a server marked": {handles: from(func(m *message.Message) {
			m.Own, m.Sender, m.Standing = false, "noor", message.Standing("member")
		})},
		"a request from outside": {handles: from(func(m *message.Message) {
			m.Own, m.Automation, m.Outside = false, "a1", "please"
		})},
		"a bot that is not this owner's": {handles: from(func(m *message.Message) {
			m.Own, m.Sender = false, "stranger"
		})},
		"a bot of an organization's": {handles: from(func(m *message.Message) {
			m.Own, m.Sender = false, "org"
		})},
		"a letter": {handles: from(func(m *message.Message) {
			m.Own, m.Sender, m.Kind = false, "noor", message.KindMail
		})},
		"another message than the call's": {handles: from(func(m *message.Message) { m.ID = "t0" })},
		"no task in hand":                 {},
	} {
		t.Run(name, func(t *testing.T) {
			github := &writing{}
			s := writingService(&messages{handles: c.handles, woken: c.woken, work: c.work}, github,
				bottool.WithAutomations(allowList{tools: []string{bottool.CommentOnGitHub}}))

			got := s.Call(t.Context(), call(bottool.CommentOnGitHub, aComment))

			assert.Equal(t, !c.made, got.Failed, got.Text)
			assert.Equal(t, c.made, len(github.made) == 1)
		})
	}
}

// allowingAll is an automation that allows every tool and names none.
type allowingAll struct{}

func (allowingAll) Permits(context.Context, string, string) (bool, error) { return true, nil }
func (allowingAll) Names(context.Context, string, string) (bool, error)   { return false, nil }

func TestCall_AnAutomationWritesGitHubOnlyByAToolItNames(t *testing.T) {
	given := ownersWords()
	given.Own, given.Automation = false, "a1"
	for name, opts := range map[string][]bottool.Option{
		"that allows every tool": {bottool.WithAutomations(allowingAll{})},
		"that is not read":       nil,
	} {
		t.Run(name, func(t *testing.T) {
			github := &writing{}

			got := writingService(&messages{handles: given}, github, opts...).
				Call(t.Context(), call(bottool.CommentOnGitHub, aComment))

			assert.True(t, got.Failed, got.Text)
			assert.Contains(t, got.Text, "does not name the tool")
			assert.Empty(t, github.made)
		})
	}
}

// A call of a turn that is over is not told it is no chat of the owner's.
func TestCall_AGitHubWriteOfATurnThatIsOverSaysSo(t *testing.T) {
	later := ownersWords()
	later.ID = "t2"

	got := writingService(&messages{handles: later}, &writing{}).
		Call(t.Context(), call(bottool.CommentOnGitHub, aComment))

	assert.Contains(t, got.Text, "is over")
}

// Each reason alone keeps the owner's own turn from writing.
func TestCall_AGitHubWriteIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		marked, asks, ungranted bool
		opts                    []bottool.Option
		says                    string
	}{
		"of a bot with no sandbox": {
			opts: []bottool.Option{bottool.WithUnisolated((&noSandbox{on: true}).of)}, says: "no sandbox",
		},
		"in a turn that read words from outside": {marked: true, says: "read words from outside"},
		"where the connector asks first":         {asks: true, says: "Your owner is asked"},
		"of a connector the bot is not given":    {ungranted: true},
	} {
		t.Run(name, func(t *testing.T) {
			kept, github := &messages{handles: ownersWords()}, &writing{}
			if c.marked {
				kept.turns = map[string]message.Marks{"mira/t1": message.MarkOutside}
			}
			if c.ungranted {
				kept.given = map[string][]string{}
			}
			if kept.given == nil {
				kept.given = map[string][]string{"mira": {"github"}}
			}
			owned := githubOwned()
			if c.asks {
				owned.asks = map[string]bool{"github": true}
			}
			s := bottool.NewService(kept, writers{}, newDocuments(), newBoard(), bottool.Coworks{}, owned, nil,
				never, append(c.opts, bottool.WithGitHubWrites(github))...)

			for name, arguments := range map[string]string{
				bottool.CommentOnGitHub: aComment,
				bottool.PushBranch:      `{"repository":"o/r","folder":"r","branch":"b","commit":"c","replaces":"d"}`,
			} {
				got := s.Call(t.Context(), call(name, arguments))

				assert.True(t, got.Failed, got.Text)
				assert.Contains(t, got.Text, c.says)
			}
			assert.Empty(t, github.made)
		})
	}
}

func TestCall_EachGitHubWriteToolMakesItsWrite(t *testing.T) {
	github := &writing{}
	s := writingService(&messages{handles: ownersWords()}, github)
	title, body := "T", "B"

	for name, arguments := range map[string]string{
		bottool.WritePullRequest:  `{"repository":"o/r","title":"T","body":"B","head":"h","base":"main"}`,
		bottool.WriteIssue:        `{"repository":"o/r","number":3,"state":"closed"}`,
		bottool.CommentOnGitHub:   aComment,
		bottool.ReviewPullRequest: `{"repository":"o/r","number":7,"verdict":"comment","commit":"c","body":"B"}`,
		bottool.ControlCIRun:      `{"repository":"o/r","run":9,"action":"cancel"}`,
		bottool.PushBranch:        `{"repository":"o/r","folder":"r","branch":"h","commit":"c"}`,
	} {
		succeeded(t, s.Call(t.Context(), call(name, arguments)))
	}

	assert.ElementsMatch(t, []any{
		githubread.PullWrite{Repository: "o/r", Title: &title, Body: &body, Head: "h", Base: "main"},
		githubread.IssueWrite{Repository: "o/r", Number: 3, State: "closed"},
		githubread.Comment{Repository: "o/r", Number: 7, Body: "done"},
		githubread.Review{Repository: "o/r", Number: 7, Verdict: "comment", Commit: "c", Body: "B"},
		githubread.RunControl{Repository: "o/r", Run: 9, Action: "cancel"},
		githubread.Push{Repository: "o/r", Folder: "r", Branch: "h", Commit: "c"},
	}, github.made)
}

// A write that may have been made is not one to make again unlooked.
func TestCall_AGitHubWriteThatMayHaveBeenMadeSaysSo(t *testing.T) {
	github := &writing{err: githubread.ErrUnsettled}
	s := writingService(&messages{handles: ownersWords()}, github)

	got := s.Call(t.Context(), call(bottool.CommentOnGitHub, aComment))

	assert.True(t, got.Failed)
	assert.True(t, got.Unknown)
	assert.Contains(t, got.Text, "look before you try again")
}

// What a fetch brings was written by the repository's writers, so the turn
// is marked narrowly: it writes that repository and no other.
func TestCall_AFetchMarksItsTurn(t *testing.T) {
	kept, github := &messages{handles: ownersWords()}, &writing{}
	s := writingService(kept, github)
	fetch := call(bottool.FetchBranches, `{"repository":"o/r","folder":"r","branches":["dev"]}`)

	succeeded(t, s.Call(t.Context(), fetch))

	assert.Equal(t, pickedNumbers["o/r"], github.seen)
	assert.Equal(t, message.MarkOutside, kept.turns["mira/t1"])
	succeeded(t, s.Call(t.Context(), call(bottool.CommentOnGitHub, aComment)))
	assert.True(t, s.Call(t.Context(),
		call(bottool.CommentOnGitHub, `{"repository":"o/s","number":7,"body":"done"}`)).Failed)
	require.Len(t, github.made, 2)

	kept.turnFails = assert.AnError
	assert.True(t, s.Call(t.Context(), fetch).Failed)
	assert.Len(t, github.made, 2, "nothing is fetched for a turn that cannot be marked")
}

// A narrow mark writes the one repository it is of, and nothing by force.
func TestCall_AGitHubWriteUnderANarrowMark(t *testing.T) {
	read := func(repository string) bottool.Call {
		return call(bottool.ReadPullRequest, `{"repository":"`+repository+`","number":7}`)
	}
	comment := call(bottool.CommentOnGitHub, aComment)
	push := `{"repository":"o/r","folder":"r","branch":"h","commit":"c"`
	for name, c := range map[string]struct {
		before []string
		marked bool
		write  bottool.Call
		made   bool
	}{
		"read R, write R":             {before: []string{"o/r"}, write: comment, made: true},
		"read R twice, write R":       {before: []string{"o/r", "o/r"}, write: comment, made: true},
		"read S, write R":             {before: []string{"o/s"}, write: comment},
		"read R and S, write R":       {before: []string{"o/r", "o/s"}, write: comment},
		"read R, then other words":    {before: []string{"o/r"}, marked: true, write: comment},
		"read R, push":                {before: []string{"o/r"}, write: call(bottool.PushBranch, push+`}`), made: true},
		"read R, push by force":       {before: []string{"o/r"}, write: call(bottool.PushBranch, push+`,"replaces":"d"}`)},
		"nothing read, push by force": {write: call(bottool.PushBranch, push+`,"replaces":"d"}`), made: true},
	} {
		t.Run(name, func(t *testing.T) {
			kept, github := &messages{handles: ownersWords()}, &writing{}
			s := writingService(kept, github, bottool.WithGitHubReads(&reading{}))
			for _, repository := range c.before {
				succeeded(t, s.Call(t.Context(), read(repository)))
			}
			if c.marked {
				require.NoError(t, kept.MarkTurn(t.Context(), "mira", "t1", message.MarkOutside))
			}

			got := s.Call(t.Context(), c.write)

			assert.Equal(t, !c.made, got.Failed, got.Text)
			assert.Equal(t, c.made, len(github.made) == 1)
			if p, ok := last(github.made).(githubread.Push); ok {
				assert.Equal(t, len(c.before) > 0, p.OwnOnly, "a marked turn moves its own branches alone")
				if p.OwnOnly {
					assert.Equal(t, pickedNumbers["o/r"], github.seen)
				}
			}
		})
	}
}

func last(all []any) any {
	if len(all) == 0 {
		return nil
	}
	return all[len(all)-1]
}

func TestGitHubWriteTools_AreListedWhereTheyAreServed(t *testing.T) {
	s := writingService(&messages{}, &writing{})

	lists, err := s.Lists(t.Context())
	require.NoError(t, err)

	assert.Subset(t, names(lists.For("mira")), []string{
		bottool.WritePullRequest, bottool.WriteIssue, bottool.CommentOnGitHub, bottool.ReviewPullRequest,
		bottool.ControlCIRun, bottool.FetchBranches, bottool.PushBranch,
	})
	assert.NotContains(t, names(lists.For("mira")), bottool.ReadPullRequest, "reads are served by themselves")
	assert.NotContains(t, names(lists.For("noor")), bottool.PushBranch, "not given GitHub")
}

// A fetch is a read of GitHub, so it is given to the turns a read is.
func TestCall_AFetchIsRefused(t *testing.T) {
	for name, kept := range map[string]*messages{
		"in a turn garam started": {woken: true},
		"in a turn of given work": {work: true},
	} {
		t.Run(name, func(t *testing.T) {
			kept.handles = ownersWords()
			github := &writing{}

			got := writingService(kept, github).Call(t.Context(),
				call(bottool.FetchBranches, `{"repository":"o/r","folder":"r","branches":["dev"]}`))

			assert.True(t, got.Failed, got.Text)
			assert.Empty(t, github.made)
		})
	}
}

// A call of a turn that reached GitHub by its shell acts on the mark.
func TestCall_ATurnThatReachedGitHubIsMarkedBeforeTheCall(t *testing.T) {
	kept, github := &messages{handles: ownersWords()}, &writing{}
	s := writingService(kept, github)
	comment := call(bottool.CommentOnGitHub, aComment)
	comment.GitHubReached = true

	assert.True(t, s.Call(t.Context(), comment).Failed)
	assert.Equal(t, message.MarkOutside, kept.turns["mira/t1"])

	kept.turnFails = assert.AnError
	fetch := call(bottool.FetchBranches, `{"repository":"o/r","folder":"r","branches":["dev"]}`)
	fetch.GitHubReached = true
	assert.True(t, s.Call(t.Context(), fetch).Failed)
	assert.Empty(t, github.made)
}
