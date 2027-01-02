package account_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	botrunsqlite "github.com/garamsh/garam/garam-desktop/internal/botrun/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	givenworksqlite "github.com/garamsh/garam/garam-desktop/internal/givenwork/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// judge is garam with one task that kim, the bot's owner, gave it. It
// keeps the marks as garam-server does: what a marked run writes bears
// the mark, a question also marks its task, and an answer in a marked
// task starts nothing.
type judge struct {
	*wordy
	t          *testing.T
	rows       []fields
	runs       int
	runOutside bool
}

// happened adds to the bot's Inbox that kim made a move of the task.
func (j *judge) happened(id, move string) {
	j.rows = append(j.rows, waitingRow(fields{
		"id": id, "link": "grn:acme/iam/task/t", "of": fields{"type": "move", "id": "v-" + id, "move": move},
		"title": "words of a title", "line": "words of a note", "outside": j.task["outside"],
	}))
}

func (j *judge) asPerson(w http.ResponseWriter, r *http.Request, path string) {
	w.Header().Set("Content-Type", "application/json")
	var body struct {
		Rows    []string
		Outside bool
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	answer := any(fields{"stop": false})
	switch {
	case path == "/v1/me":
		answer = fields{"grn": kimGRN, "nickname": "Kim"}
	case strings.HasSuffix(path, "/members"):
		members(map[string]string{kimGRN: "Kim"})(w, r, path)
		return
	case strings.HasSuffix(path, "/inbox"):
		answer = pageOf("", j.rows...)
	case strings.HasSuffix(path, "/runs"):
		if j.task["outside"] == true {
			problem(w, http.StatusConflict, "bot.not_given", "an answer in a marked task")
			return
		}
		for _, row := range j.rows {
			row["started"] = true
		}
		j.runs++
		j.runOutside = body.Outside
		answer = fields{
			"run": "00000000-0000-4000-8000-000000000001", "kind": "given", "stop": false, "outside": body.Outside,
			"rows": body.Rows, "conversation": "c1", "askers": []fields{person(kimGRN, "Kim", false)},
		}
	case strings.HasSuffix(path, "/renew"):
		j.runOutside = j.runOutside || body.Outside
	case strings.HasSuffix(path, "/end"):
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		assert.Fail(j.t, "the person asked for what is not answered", r.Method+" "+path)
	}
	_ = json.NewEncoder(w).Encode(answer)
}

func (j *judge) asBot(w http.ResponseWriter, r *http.Request, path string) {
	switch {
	case strings.HasSuffix(path, "/inbox"):
		// One the bot may not read says that something came, and no words.
		hidden := waitingRow(fields{"id": "n0", "title": nil, "from": nil, "preview": "hidden", "outside": true, "started": true})
		_ = json.NewEncoder(w).Encode(pageOf("", append([]fields{hidden}, j.rows...)...))
		return
	case strings.HasSuffix(path, "/moves") && r.Method == http.MethodPost:
		j.question["outside"] = j.runOutside
		j.task["outside"] = j.task["outside"] == true || j.runOutside
	}
	j.serve(w, r, path)
}

// oneBot is the registered bot of this PC, as given work and its runs
// know it.
type oneBot struct {
	keeper
	id string
}

func (b oneBot) Working(context.Context) ([]givenwork.Bot, error) {
	return []givenwork.Bot{{ID: b.id, Organization: "acme", Slug: "keeper"}}, nil
}
func (oneBot) Basis(context.Context, string) (string, error) { return "claude sign-in", nil }
func (oneBot) Isolated(context.Context, string) bool         { return true }
func (oneBot) Answer(context.Context, string) error          { return nil }

var _ botrun.Registrations = oneBot{}

// lateRuns is the message.Runs that is made after the messages.
type lateRuns struct{ botrun.Service }

// TestGivenWork_GoesOnWithTheAnswerToWhatItAsked holds the whole way of
// work given inside an organization: the bot starts, reads its Inbox and
// the task with the page it links, asks, and starts again on the answer.
// It does not where the task held outside words.
func TestGivenWork_GoesOnWithTheAnswerToWhatItAsked(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*wordy)
		again  bool
	}{
		"of the organization's own words": {func(*wordy) {}, true},
		"with a comment from outside":     {func(g *wordy) { g.comment["outside"] = true }, false},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			garam := &judge{wordy: newWordy(), t: t}
			garam.preview["title"], garam.preview["kind"] = "the title of a page", "page"
			c.change(garam.wordy)
			client, served := botClient(t, garam.asBot)
			served.person = garam.asPerson

			db, err := store.Open(ctx, filepath.Join(t.TempDir(), "hub.db"))
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			participants := participant.NewService(participantsqlite.New(db), declaredBots{})
			require.NoError(t, participants.EnsureOwner(ctx, "Kim"))
			mira, err := participants.CreateBot(ctx, participant.NewBot{Name: "mira"})
			require.NoError(t, err)
			bot, bots := oneBot{id: mira.ID}, account.RegisteredBots{Client: client}
			stored, runs := messagesqlite.New(db), &lateRuns{}
			permissions := permission.NewService(permissionsqlite.New(db), participants, stored, time.Now)
			messages := message.NewService(stored, participants, permissions, silentBots{}, time.Now, message.WithRuns(runs))
			runs.Service = botrun.NewService(botrunsqlite.New(db), bots, bot, messages, time.Now)
			given := givenwork.NewService(givenworksqlite.New(db), bot, bots, runs, messages, time.Now)
			tools := bottool.NewService(messages, participants, nil, nil,
				bottool.Coworks{OrganizationTasks: bots.Tasks(bot), OrganizationComments: bots.Comments(bot)}, nil, nil,
				func(context.Context, string) (bool, error) { return true, nil },
				bottool.WithChannels(func(context.Context, string) (string, error) { return participant.OwnerID, nil }),
				bottool.WithRuns(runs.In))
			// start is the turn that a pass began, empty for none.
			start := func() string {
				require.NoError(t, given.Pass(ctx))
				unbegun, err := messages.UnbegunGiven(ctx, bot.id)
				require.NoError(t, err)
				if len(unbegun) == 0 {
					return ""
				}
				require.NoError(t, stored.Given(ctx, unbegun[0].Turn))
				return unbegun[0].Turn
			}
			marked := func(turn string) bool {
				marks, err := messages.TurnMarked(ctx, bot.id, turn)
				require.NoError(t, err)
				return marks.Outside()
			}

			garam.happened("n1", "assign")
			turn := start()
			require.NotEmpty(t, turn)
			for _, call := range []struct{ tool, arguments, says string }{
				{bottool.ListInbox, `{}`, "words of a title"},
				{tasktool.ReadTask, `{"id":"t"}`, "the title of a page"},
				{tasktool.AskAboutTask, `{"id":"t","over":"m2","question":"Which?","context":"c"}`, ""},
			} {
				answer := tools.Call(ctx, bottool.Call{
					Bot: bot.id, Task: turn, Name: call.tool, Arguments: json.RawMessage(call.arguments),
				})
				require.False(t, answer.Failed, answer.Text)
				assert.Contains(t, answer.Text, call.says)
			}
			assert.Equal(t, !c.again, marked(turn))
			_, err = stored.Finish(ctx, turn, message.TaskDone, "", nil)
			require.NoError(t, err)

			garam.happened("n2", "answer")
			next := start()

			require.Equal(t, c.again, next != "", "the run on the answer")
			if c.again {
				assert.NotEqual(t, turn, next)
				assert.False(t, marked(next))
				assert.Equal(t, 2, garam.runs)
			}
		})
	}
}
