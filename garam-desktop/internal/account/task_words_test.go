package account_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

const (
	goneGRN      = "grn:root/iam/user/gone"
	suspendedGRN = "grn:root/iam/user/suspended"
	// nameLeftOut begins what stands for the name of somebody else.
	nameLeftOut = "[Name left out:"
)

// members answers the signed-in person the list of an organization's
// members, by what they are called.
func members(names map[string]string) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, _ *http.Request, path string) {
		w.Header().Set("Content-Type", "application/json")
		if path != "/v1/orgs/acme/members" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		list := []map[string]any{{
			"userGrn": suspendedGRN, "nickname": "words of the suspended", "role": "member",
			"since": "2026-01-01T00:00:00Z", "suspendedAt": "2026-12-01T00:00:00Z",
		}}
		for id, name := range names {
			list = append(list, map[string]any{"userGrn": id, "nickname": name, "role": "member", "since": "2026-01-01T00:00:00Z"})
		}
		_ = json.NewEncoder(w).Encode(list)
	}
}

// fields is one part of what garam answers of a task.
type fields = map[string]any

// wordy is garam with one task, whose every field that somebody may
// have written holds "words", and no outside ones in any.
type wordy struct {
	task, move, question, answer, comment, preview fields
}

func newWordy() *wordy {
	kim := fields{"id": kimGRN, "name": "words of a name", "bot": false}
	const at = "2026-12-22T09:00:00Z"
	note := fields{"id": "m2", "move": "ask", "by": kim, "to": kim, "at": at, "status": "review", "note": "words of a note", "question": "q"}
	w := &wordy{
		move: note,
		answer: fields{
			"label": "words of a label", "words": "words of an answer", "by": kim, "at": at, "outside": false,
		},
		comment: fields{"id": "c", "by": kim, "body": "words of a comment", "at": at, "outside": false},
		preview: fields{"link": "grn:acme/iam/document/words-of-a-link", "state": "read"},
	}
	w.question = fields{
		"id": "q", "text": "words of a question", "context": "words of a situation", "by": kim, "at": at, "yours": true, "outside": false, "answer": w.answer,
		"buttons": []fields{{"label": "words of a button", "kind": "primary", "note": "words of a button's note"}},
	}
	w.task = fields{
		"id": "t", "org": "acme", "orgName": "words of an organization", "version": 3, "title": "words of a title",
		"text": "words of a text", "status": "review", "stage": "yours", "due": "words of a day", "outside": false,
		"assignee": kim, "requestedBy": kim, "accountable": kim, "next": kim, "questions": 1, "comments": 1,
		"moves": []string{"take"}, "links": []string{"grn:acme/iam/document/words-of-a-link"}, "writes": true, "deletes": true,
		"unshared": []fields{{"link": "words of an unshared link"}}, "createdAt": at, "last": note,
	}
	return w
}

func (g *wordy) serve(w http.ResponseWriter, r *http.Request, path string) {
	answer := any(g.task)
	switch {
	case strings.Contains(path, "preview"):
		answer = fields{"previews": []fields{g.preview}}
	case strings.HasSuffix(path, "/tasks") && r.Method == http.MethodGet:
		clean := maps.Clone(g.task)
		clean["id"], clean["outside"] = "t0", false
		answer = fields{"tasks": []fields{clean, g.task, clean}}
	case strings.HasSuffix(path, "/questions"):
		answer = fields{"questions": []fields{g.question}}
	case strings.HasSuffix(path, "/comments") && r.Method == http.MethodGet:
		answer = fields{"comments": []fields{g.comment}}
	case strings.HasSuffix(path, "/comments"):
		w.WriteHeader(http.StatusCreated)
		answer = g.comment
	case strings.HasSuffix(path, "/moves") && r.Method == http.MethodGet:
		answer = fields{"moves": []fields{g.move}}
	case strings.HasSuffix(path, "/tasks"):
		w.WriteHeader(http.StatusCreated)
	}
	_ = json.NewEncoder(w).Encode(answer)
}

// tasksOf are g's tasks as the bot works them, where kim is a member.
func tasksOf(t *testing.T, g *wordy) tasktool.Tasks {
	t.Helper()
	client, garam := botClient(t, g.serve)
	garam.person = members(map[string]string{kimGRN: "Kim"})
	return account.RegisteredBots{Client: client}.Tasks(keeper{}).As("keeper", "")
}

func outside(t *testing.T, tasks tasktool.Tasks) bool {
	t.Helper()
	words, ok := tasks.(bottool.OutsideWords)
	require.True(t, ok)
	return words.Outside()
}

// What says of a string a bot reads whether outside words are in it.
const (
	byTask     = "the mark of the task"
	byQuestion = "the mark of the question"
	byAnswer   = "the mark of the answer"
	byComment  = "the mark of the comment"
	byPreview  = "that a preview says it"
	byMembers  = "the list of members"
	// garams is what garam alone writes.
	garams = "no word"
)

// coveredBy is every string that an answer of the task tools is made of.
var coveredBy = map[string]string{
	"Task.ID": garams, "Task.Title": byTask, "Task.Status": garams, "Task.Stage": garams, "Task.Due": byTask,
	"Task.Moves": garams, "Task.Unshared": byTask, "Detail.Text": byTask,
	"Move.ID": garams, "Move.Move": garams, "Move.Status": garams, "Move.Note": byTask, "Move.Question": garams,
	"Question.ID": garams, "Question.Text": byQuestion, "Question.Context": byQuestion,
	"Button.Label": byQuestion, "Button.Kind": garams, "Button.Note": byQuestion,
	"Answer.Label": byAnswer, "Answer.Words": byAnswer,
	"Comment.ID": garams, "Comment.Body": byComment,
	"Link.ID": byTask, "Link.State": garams, "Link.Kind": byPreview, "Link.Title": byPreview,
	"Person.ID": garams, "Person.Name": byMembers, "Person.Standing": garams,
}

// stringsIn adds the strings that typ is made of to into, by the type
// and the field that hold them.
func stringsIn(typ reflect.Type, into map[string]bool) {
	for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct || typ == reflect.TypeFor[time.Time]() {
		return
	}
	for field := range typ.Fields() {
		held := field.Type
		for held.Kind() == reflect.Pointer || held.Kind() == reflect.Slice {
			held = held.Elem()
		}
		if held.Kind() == reflect.String {
			into[typ.Name()+"."+field.Name] = true
		} else {
			stringsIn(held, into)
		}
	}
}

// wordsIn adds the strings of v that somebody wrote to into.
func wordsIn(v reflect.Value, name string, into map[string]bool) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			wordsIn(v.Elem(), name, into)
		}
	case reflect.Slice:
		for i := range v.Len() {
			wordsIn(v.Index(i), name, into)
		}
	case reflect.String:
		if strings.Contains(v.String(), "words") {
			into[name] = true
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			return
		}
		for i := range v.NumField() {
			wordsIn(v.Field(i), v.Type().Name()+"."+v.Type().Field(i).Name, into)
		}
	}
}

// TestTaskWords_EveryStringABotReadsIsCovered holds that a field an
// answer gains is decided here before a bot reads it unmarked: each
// string is garam's own or somebody's words, and those have what says
// whether they are outside ones.
func TestTaskWords_EveryStringABotReadsIsCovered(t *testing.T) {
	made := map[string]bool{}
	stringsIn(reflect.TypeFor[tasktool.Detail](), made)
	stringsIn(reflect.TypeFor[tasktool.List](), made)
	assert.ElementsMatch(t, slices.Collect(maps.Keys(coveredBy)), slices.Collect(maps.Keys(made)),
		"say what covers each string of an answer")

	g := newWordy()
	g.preview["title"], g.preview["kind"] = "words of a page", "words of a kind"
	read, err := tasksOf(t, g).Read(t.Context(), "t")
	require.NoError(t, err)
	got := map[string]bool{}
	wordsIn(reflect.ValueOf(read), "", got)
	want := map[string]bool{}
	for field, by := range coveredBy {
		// What a person is called is the list's, and not garam's answer.
		if by != garams && by != byMembers {
			want[field] = true
		}
	}
	assert.Equal(t, want, got)
}

// TestTaskWords_AreOutsideWhereGaramSaysSoOrSaysNothing holds that a
// read, a list and a write bear garam's mark of each thing in them, and
// that one it says nothing of is outside words.
func TestTaskWords_AreOutsideWhereGaramSaysSoOrSaysNothing(t *testing.T) {
	read := func(t *testing.T, tasks tasktool.Tasks) error {
		_, err := tasks.Read(t.Context(), "t")
		return err
	}
	calls := map[string]func(*testing.T, tasktool.Tasks) error{
		"read": read,
		"list": func(t *testing.T, tasks tasktool.Tasks) error {
			l, err := tasks.List(t.Context(), false)
			require.Len(t, l.Tasks, 3)
			return err
		},
		"give": func(t *testing.T, tasks tasktool.Tasks) error {
			_, err := tasks.Give(t.Context(), tasktool.Draft{Title: "Ship"})
			return err
		},
		"move": func(t *testing.T, tasks tasktool.Tasks) error {
			_, err := tasks.Move(t.Context(), "t", tasktool.MoveDraft{Move: tasktool.MoveTake, Over: "m2"})
			return err
		},
		"answer": func(t *testing.T, tasks tasktool.Tasks) error {
			_, err := tasks.Answer(t.Context(), "t", "q", tasktool.AnswerDraft{Over: "m2", Words: "yes"})
			return err
		},
		"comment": func(t *testing.T, tasks tasktool.Tasks) error {
			_, err := tasks.Comment(t.Context(), "t", "ok")
			return err
		},
	}
	parts := map[string]func(*wordy) fields{
		byTask:     func(g *wordy) fields { return g.task },
		byQuestion: func(g *wordy) fields { return g.question },
		byAnswer:   func(g *wordy) fields { return g.answer },
		byComment:  func(g *wordy) fields { return g.comment },
	}
	for part, of := range parts {
		for name, call := range calls {
			if part != byTask && name != "read" {
				continue
			}
			for mark, set := range map[string]func(fields){
				"false": func(s fields) { s["outside"] = false }, "true": func(s fields) { s["outside"] = true },
				"null": func(s fields) { s["outside"] = nil }, "absent": func(s fields) { delete(s, "outside") },
			} {
				t.Run(fmt.Sprintf("%s in a %s is %s", part, name, mark), func(t *testing.T) {
					t.Parallel()
					g := newWordy()
					set(of(g))
					tasks := tasksOf(t, g)
					require.False(t, outside(t, tasks), "nothing was answered yet")
					require.NoError(t, call(t, tasks))
					assert.Equal(t, mark != "false", outside(t, tasks))
				})
			}
		}
	}
}

// TestTaskWords_SayThatAPreviewNamedWhatALinkLeadsTo holds that the
// title of a link, whose mark garam does not answer, is told of apart.
func TestTaskWords_SayThatAPreviewNamedWhatALinkLeadsTo(t *testing.T) {
	for name, want := range map[string]bool{"title": true, "kind": true, "nothing": false} {
		t.Run(name, func(t *testing.T) {
			g := newWordy()
			if want {
				g.preview[name] = "words of a page"
			}
			tasks := tasksOf(t, g)

			read, err := tasks.Read(t.Context(), "t")

			require.NoError(t, err)
			require.Len(t, read.Links, 1)
			require.Equal(t, "read", read.Links[0].State, "the preview was read")
			assert.Equal(t, want, tasks.(bottool.OutsideWords).Titled())
			assert.False(t, outside(t, tasks))
		})
	}
}

// TestTaskWords_AMoveMadeAfterTheTaskWasReadMayBeOutside holds that the
// task's mark covers no move it was not read with.
func TestTaskWords_AMoveMadeAfterTheTaskWasReadMayBeOutside(t *testing.T) {
	g := newWordy()
	g.move = maps.Clone(g.move)
	g.move["id"] = "m3"
	tasks := tasksOf(t, g)

	_, err := tasks.Read(t.Context(), "t")

	require.NoError(t, err)
	assert.True(t, outside(t, tasks))
}

// TestTaskWords_NameMembersAlone holds that a bot reads what the members
// are called, by the list of them, what the organization's bots are, and
// nothing that anybody else calls themselves.
func TestTaskWords_NameMembersAlone(t *testing.T) {
	for name, c := range map[string]struct {
		id, want string
		unread   bool
	}{
		"a member, as the list has it":      {id: kimGRN, want: "Kim"},
		"one who left":                      {id: goneGRN, want: nameLeftOut},
		"one who is suspended":              {id: suspendedGRN, want: nameLeftOut},
		"a person's own bot":                {id: "grn:root/iam/bot/b1", want: nameLeftOut},
		"a bot of another organization":     {id: "grn:acme2/iam/bot/b1", want: nameLeftOut},
		"a bot of the organization":         {id: "grn:acme/iam/bot/reg-1", want: "words of a name"},
		"a seat of the organization":        {id: "grn:acme/iam/seat/s1", want: "words of a name"},
		"a member while no list is there":   {id: kimGRN, want: nameLeftOut, unread: true},
		"a bot of it while no list is read": {id: "grn:acme/iam/bot/reg-1", want: "words of a name", unread: true},
	} {
		t.Run(name, func(t *testing.T) {
			g := newWordy()
			who := fields{"id": c.id, "name": "words of a name", "bot": false}
			g.task["assignee"], g.task["requestedBy"], g.task["accountable"], g.task["next"] = who, who, who, who
			g.move["by"], g.move["to"] = who, who
			g.question["by"], g.answer["by"], g.comment["by"] = who, who, who
			client, garam := botClient(t, g.serve)
			if !c.unread {
				garam.person = members(map[string]string{kimGRN: "Kim"})
			}
			tasks := account.RegisteredBots{Client: client}.Tasks(keeper{}).As("keeper", "")

			read, err := tasks.Read(t.Context(), "t")

			require.NoError(t, err)
			people := []tasktool.Person{
				read.Task.Assignee, read.Task.RequestedBy, *read.Task.Accountable, *read.Task.Next,
				read.Task.Last.By, *read.Task.Last.To, read.Moves[0].By, *read.Moves[0].To,
				read.Questions[0].By, read.Questions[0].Answer.By, read.Comments[0].By,
			}
			for i, p := range people {
				assert.Equal(t, c.id, p.ID, "%d", i)
				assert.True(t, strings.HasPrefix(p.Name, c.want), "%d: %s", i, p.Name)
			}
			assert.False(t, outside(t, tasks), "a name left out is no outside word")
		})
	}
}

// TestTaskWords_ReadTheListOfMembersOnceAMinute holds how long one who
// left is called what they were, and that an old list does not stand in
// for one that cannot be read.
func TestTaskWords_ReadTheListOfMembersOnceAMinute(t *testing.T) {
	client, garam := botClient(t, newWordy().serve)
	now, asked := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC), 0
	account.SetClock(client, func() time.Time { return now })
	in, down := map[string]string{kimGRN: "Kim"}, false
	garam.person = func(w http.ResponseWriter, r *http.Request, path string) {
		asked++
		if down {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		members(in)(w, r, path)
	}
	bot := account.RegisteredBots{Client: client}.Tasks(keeper{})
	named := func() string {
		read, err := bot.As("keeper", "").Read(t.Context(), "t")
		require.NoError(t, err)
		return read.Task.Assignee.Name
	}

	require.Equal(t, "Kim", named())
	in = nil
	now = now.Add(59 * time.Second)
	assert.Equal(t, "Kim", named())
	assert.Equal(t, 1, asked, "one list for every name and every call")

	now = now.Add(time.Second)
	assert.Contains(t, named(), nameLeftOut, "who left is gone within a minute")
	assert.Equal(t, 2, asked)

	in = map[string]string{kimGRN: "Kim"}
	now = now.Add(time.Minute)
	require.Equal(t, "Kim", named())
	down = true
	now = now.Add(time.Minute)
	assert.Contains(t, named(), nameLeftOut)
	assert.Contains(t, named(), nameLeftOut)
	assert.Equal(t, 4, asked, "garam is not asked at each call while it is away")
	down = false
	now = now.Add(10 * time.Second)
	assert.Equal(t, "Kim", named())
}

// TestTaskWords_AnOrganizationsMembersHoldUpNoOtherOnes holds that a
// slow list of one organization is waited for by its own bots alone, and
// by those no longer than they are asked to.
func TestTaskWords_AnOrganizationsMembersHoldUpNoOtherOnes(t *testing.T) {
	client, garam := botClient(t, newWordy().serve)
	reading, goOn := make(chan struct{}), make(chan struct{})
	garam.person = func(w http.ResponseWriter, r *http.Request, path string) {
		if path == "/v1/orgs/acme/members" {
			close(reading)
			<-goOn
		}
		members(map[string]string{kimGRN: "Kim"})(w, r, "/v1/orgs/acme/members")
	}
	first := make(chan map[string]string, 1)
	go func() { first <- account.MemberNames(t.Context(), client, "acme") }()
	<-reading

	assert.Equal(t, map[string]string{kimGRN: "Kim"}, account.MemberNames(t.Context(), client, "globex"))
	gone, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	assert.Empty(t, account.MemberNames(gone, client, "acme"))

	close(goOn)
	assert.Equal(t, map[string]string{kimGRN: "Kim"}, <-first)
	assert.Equal(t, map[string]string{kimGRN: "Kim"}, account.MemberNames(t.Context(), client, "acme"))
}

// TestBotTasks_AQuestionInATaskOfTheOrganizationsOwnBearsNoMark holds
// that a bot that lists and reads its organization's tasks and then asks
// in one asks as a run that took in no outside words.
func TestBotTasks_AQuestionInATaskOfTheOrganizationsOwnBearsNoMark(t *testing.T) {
	for mark, of := range map[string]any{"false": false, "true": true, "not said": nil} {
		t.Run(mark, func(t *testing.T) {
			g := newWordy()
			g.task["outside"] = of
			client, garam := botClient(t, g.serve)
			garam.person = members(map[string]string{kimGRN: "Kim"})
			call, marked := taskTools(t, client)

			require.NoError(t, call(tasktool.ListTasks, `{}`))
			assert.Equal(t, mark != "false", marked())
			require.NoError(t, call(tasktool.ReadTask, `{"id":"t"}`))
			require.NoError(t, call(tasktool.AskAboutTask, `{"id":"t","over":"m2","question":"Which?","context":"c"}`))

			assert.Equal(t, mark != "false", marked())
		})
	}
}
