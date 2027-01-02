package daemon

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/api/meta"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// workerOf is the declaration of the Bot name that works for lead as a worker.
func workerOf(name, lead string) string {
	return `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"` + name + `","annotations":{"bot.garam.sh/sandbox-required":"true"}},` +
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"},` +
		`"workspaces":[{"name":"main","template":{"lifetime":"Bot"}}],"worksFor":{"bot":"` + lead + `","as":"Worker"}}}`
}

func (p *stopped) puts(name, body string) error {
	_, _, err := p.PutObject(v1alpha1.KindBot, name, []byte(body), Precondition{})

	return err
}

// works puts the worker fix of ada, whose task of the message of its name is in hand at the host child-1.
func (p *stopped) works() {
	p.Helper()
	require.NoError(p, p.puts("fix", workerOf("fix", "ada")))
	_, err := p.GiveMessage("fix", "m", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(p, err)
	_, err = p.MessageEnvironment("fix", "m")
	require.NoError(p, err)
	require.NoError(p, p.ReportTask("child-1", "fix", "t", hosting.Task{Summary: "hello", Message: "m"}))
}

// assignedBot is what the host is assigned of the Bot name, and whether it is.
func (p *stopped) assignedBot(name string) (hosting.AssignedBot, bool) {
	p.Helper()
	answer, _ := p.Assignment()
	for _, b := range answer.Bots {
		if strings.Contains(string(b.Bot), `"name":"`+name+`"`) {
			return b, true
		}
	}

	return hosting.AssignedBot{}, false
}

func (p *stopped) conditionOf(name string) string {
	p.Helper()
	e, err := p.Object(v1alpha1.KindBot, name)
	require.NoError(p, err)
	var bot declaration.Bot
	require.NoError(p, json.Unmarshal(e.Object, &bot))
	condition := meta.FindStatusCondition(bot.Status.Conditions, declaration.ConditionAvailable)
	require.NotNil(p, condition)

	return condition.Reason
}

func TestWorksFor_IsRefusedWhereItMayNotBe_OBJ13(t *testing.T) {
	p := newStopped(t)
	require.NoError(t, p.puts("fix", workerOf("fix", "ada")), "control: a worker of a bot of the place")
	p.mu.Lock()
	p.bindings["garam"] = v1alpha1.Binding{Name: "garam"}
	p.mu.Unlock()
	unmarked := strings.Replace(workerOf("new", "ada"), `"true"`, `"false"`, 1)
	for name, refused := range map[string]struct{ body, why string }{
		"a bot the place does not have":  {workerOf("new", "nobody"), "has no bot nobody"},
		"itself":                         {workerOf("new", "new"), "has no bot new"},
		"a bot that works for another":   {workerOf("new", "fix"), "works for another bot itself"},
		"another owner's bot":            {strings.Replace(workerOf("new", "ada"), `"annotations"`, `"labels":{"bot.garam.sh/managed-by":"garam"},"annotations"`, 1), "another owner's"},
		"a worker with no sandbox asked": {unmarked, "requires a sandbox"},
		"a chat":                         {strings.Replace(workerOf("new", "ada"), `"Worker"`, `"Chat"`, 1), "shares another bot's home"},
	} {
		t.Run(name, func(t *testing.T) {
			err := p.puts("new", refused.body)
			require.ErrorIs(t, err, ErrInvalidObject)
			assert.ErrorContains(t, err, refused.why)
			_, err = p.Object(v1alpha1.KindBot, "new")
			assert.ErrorIs(t, err, ErrNotFound)
		})
	}

	require.NoError(t, p.puts("bob", strings.Replace(workerOf("bob", "ada"), `,"worksFor":{"bot":"ada","as":"Worker"}`, "", 1)))
	for name, body := range map[string]string{
		"another bot to work for":  workerOf("fix", "bob"),
		"none to work for":         strings.Replace(workerOf("fix", "ada"), `,"worksFor":{"bot":"ada","as":"Worker"}`, "", 1),
		"no sandbox asked anymore": strings.Replace(workerOf("fix", "ada"), `"true"`, `"false"`, 1),
	} {
		t.Run("a change to "+name, func(t *testing.T) {
			assert.ErrorIs(t, p.puts("fix", body), ErrInvalidObject)
		})
	}
	assert.ErrorIs(t, p.puts("bob", workerOf("bob", "ada")), ErrInvalidObject, "a bot that worked for none")
}

// A declaration file makes no Bot that works for another, and one of a file may be worked for, until its file goes.
func TestWorksFor_IsNotOfADeclarationFile_OBJ13(t *testing.T) {
	p := newStopped(t)
	files := t.TempDir()
	file := func(name, body string) {
		require.NoError(t, os.WriteFile(filepath.Join(files, name), []byte(body), 0o600))
	}
	p.opts.DeclarationsDir = files
	p.restarts("child-1")
	file("lead.json", strings.Replace(workerOf("lead", "ada"), `,"worksFor":{"bot":"ada","as":"Worker"}`, "", 1))
	file("made.json", workerOf("made", "ada"))
	p.Rescan()
	_, err := p.Object(v1alpha1.KindBot, "made")
	require.ErrorIs(t, err, ErrNotFound)
	require.NoError(t, p.puts("fix", workerOf("fix", "lead")))
	p.restarts("child-2")
	_, runs := p.assignedBot("fix")
	require.True(t, runs, "control: it works for a bot of a file over a restart")

	require.NoError(t, os.Remove(filepath.Join(files, "lead.json")))
	p.Rescan()

	_, err = p.Object(v1alpha1.KindBot, "fix")
	assert.ErrorIs(t, err, ErrNotFound)
}

// A file removed while the daemon is down deletes its Bot as one removed while it runs does.
func TestWorksFor_GoesWithABotWhoseFileWentWhileTheDaemonWasDown_OBJ13(t *testing.T) {
	p := newStopped(t)
	files := t.TempDir()
	p.opts.DeclarationsDir = files
	lead := filepath.Join(files, "lead.json")
	require.NoError(t, os.WriteFile(lead, []byte(strings.Replace(workerOf("lead", "ada"), `,"worksFor":{"bot":"ada","as":"Worker"}`, "", 1)), 0o600))
	p.restarts("child-1")
	require.NoError(t, p.puts("fix", workerOf("fix", "lead")))

	require.NoError(t, os.Remove(lead))
	p.restarts("child-2")

	_, err := p.Object(v1alpha1.KindBot, "fix")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestWorksFor_StopsWithTheBotItWorksForAndGoesOnWithIt_STOP12(t *testing.T) {
	p := newStopped(t)
	p.works()
	_, acquired, err := p.AccessBot("fix")
	require.NoError(t, err)
	require.True(t, acquired)
	uid, _ := p.BotUID("fix")

	_, err = p.SetStopped("ada", true)
	require.NoError(t, err)

	off := func(why string) {
		t.Helper()
		_, runs := p.assignedBot("fix")
		assert.False(t, runs, why)
		_, acquires, err := p.AccessBot("fix")
		require.NoError(t, err)
		assert.False(t, acquires, why)
		assert.False(t, p.KeepsWorkspace("fix", uid), why)
		assert.Equal(t, v1alpha1.ReasonStopped, p.conditionOf("fix"), why)
	}
	off("its bot is stopped")
	assert.False(t, p.Busy("fix"), "its task is cancelled")
	p.restarts("child-2")
	off("the daemon started again")
	_, err = p.SetStopped("fix", false)
	require.NoError(t, err)
	off("a start of its own is not its bot's")

	_, err = p.SetStopped("ada", false)
	require.NoError(t, err)
	_, runs := p.assignedBot("fix")
	assert.True(t, runs)
	assert.NotEqual(t, v1alpha1.ReasonStopped, p.conditionOf("fix"))
	assert.True(t, p.KeepsWorkspace("fix", uid))
}

// A stop of its own stays over a stop and a start of the Bot it works for.
func TestWorksFor_StoppedItselfStaysSoWhereItsBotStarts_STOP12(t *testing.T) {
	p := newStopped(t)
	require.NoError(t, p.puts("fix", workerOf("fix", "ada")))
	for _, stop := range []struct {
		name string
		to   bool
	}{{"fix", true}, {"ada", true}, {"ada", false}} {
		_, err := p.SetStopped(stop.name, stop.to)
		require.NoError(t, err)
	}

	_, runs := p.assignedBot("fix")
	assert.False(t, runs)
}

func TestWorksFor_PausesWithTheBotItWorksFor_STOP12(t *testing.T) {
	p := newStopped(t)
	p.works()

	p.declares(stopWord)

	assigned, runs := p.assignedBot("fix")
	require.True(t, runs, "its task in hand goes on")
	assert.True(t, assigned.Drain)
	assert.Equal(t, "m", assigned.Resume)
	assert.Equal(t, declaration.ReasonPaused, p.conditionOf("fix"))
	require.NoError(t, p.ReportTask("child-1", "fix", "t", hosting.Task{Summary: "hello", Message: "m", Outcome: v1alpha1.OutcomeDone}))
	_, runs = p.assignedBot("fix")
	assert.False(t, runs, "its task has ended")

	p.declares(stopWord + startWord)
	_, runs = p.assignedBot("fix")
	assert.True(t, runs)
	assert.NotEqual(t, declaration.ReasonPaused, p.conditionOf("fix"))
}

// A Bot paused and then stopped ends the task in hand of one that works for it.
func TestWorksFor_AStopOfAPausedBotEndsItsTask_STOP12(t *testing.T) {
	p := newStopped(t)
	p.works()
	p.declares(stopWord)

	_, err := p.SetStopped("ada", true)
	require.NoError(t, err)

	_, runs := p.assignedBot("fix")
	assert.False(t, runs)
	assert.False(t, p.Busy("fix"))
}

// A Bot that stops after its task has those that work for it take no new one meanwhile.
func TestWorksFor_TakesNoNewTaskWhileItsBotIsToStop_STOP12(t *testing.T) {
	p := newStopped(t)
	p.takes("first")
	p.begins("child-1", "first")
	p.works()

	_, err := p.StopAfterCurrent("ada")
	require.NoError(t, err)
	assigned, runs := p.assignedBot("fix")
	require.True(t, runs)
	assert.True(t, assigned.Drain)
	assert.Equal(t, "m", assigned.Resume)

	require.NoError(t, p.ReportTask("child-1", "ada", "t-child-1first", hosting.Task{Summary: "hello", Message: "first", Outcome: v1alpha1.OutcomeDone}))
	_, runs = p.assignedBot("fix")
	assert.False(t, runs)
	assert.False(t, p.Busy("fix"))
}

func TestWorksFor_IsDeletedWithTheBotItWorksFor_OBJ13(t *testing.T) {
	p := newStopped(t)
	p.works()
	_, _, err := p.AccessBot("fix")
	require.NoError(t, err)
	uid, held := p.BotUID("fix")
	require.True(t, held)

	require.NoError(t, p.DeleteObject(v1alpha1.KindBot, "ada", "", Precondition{}))

	gone := func(why string) {
		t.Helper()
		_, err := p.Object(v1alpha1.KindBot, "fix")
		assert.ErrorIs(t, err, ErrNotFound, why)
		_, runs := p.assignedBot("fix")
		assert.False(t, runs, why)
		assert.False(t, p.KeepsWorkspace("fix", uid), why)
	}
	gone("at once")
	p.restarts("child-2")
	gone("after a restart")
	putBotWithEgressHosts(t, p.service)
	gone("its bot is made again under its name")
}

// A delete that is not kept deletes neither.
func TestWorksFor_StaysWhereTheDeleteIsNotKept_OBJ13(t *testing.T) {
	p := newStopped(t)
	require.NoError(t, p.puts("fix", workerOf("fix", "ada")))
	_, err := p.SetStopped("fix", true)
	require.NoError(t, err)
	kept := p.opts.StateDir
	p.service.opts.StateDir = filepath.Join(kept, "none")
	require.ErrorIs(t, p.DeleteObject(v1alpha1.KindBot, "ada", "", Precondition{}), ErrNotKept)
	p.service.opts.StateDir = kept

	for _, name := range []string{"ada", "fix"} {
		_, err := p.Object(v1alpha1.KindBot, name)
		require.NoError(t, err)
	}
	e, err := p.Object(v1alpha1.KindBot, "fix")
	require.NoError(t, err)
	assert.True(t, e.Stopped)
}

// The identity of a Bot that nothing read yet is kept with the name, and another under that name is not worked for.
func TestWorksFor_IsOfTheIdentityOfABotNothingReadYet_OBJ13(t *testing.T) {
	p := newStopped(t)
	p.mu.Lock()
	p.forgetUIDLocked("ada")
	p.mu.Unlock()

	require.NoError(t, p.puts("fix", workerOf("fix", "ada")))

	uid, held := p.BotUID("ada")
	require.True(t, held)
	kept, err := p.load()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"fix": uid}, kept.WorksFor)
	assert.Equal(t, uid, kept.BotUIDs["ada"])

	p.mu.Lock()
	p.botUIDs["ada"] = "another"
	p.mu.Unlock()
	_, runs := p.assignedBot("fix")
	assert.False(t, runs)
}

func TestWorksFor_IsForbiddenWhatTheBotItWorksForIs_OBJ13(t *testing.T) {
	p := newStopped(t)
	require.NoError(t, p.puts("fix", workerOf("fix", "ada")))
	forbidden := func() []string {
		t.Helper()
		bot, runs, err := p.AccessBot("fix")
		require.NoError(t, err)
		require.True(t, runs)

		return bot.Forbidden
	}
	require.Empty(t, forbidden())

	putAdaForbidding(t, p.service, "mail,"+ScreenConnector)
	assert.Equal(t, []string{"mail", ScreenConnector}, forbidden())

	require.NoError(t, p.puts("fix", strings.Replace(workerOf("fix", "ada"), `"annotations":{`, `"annotations":{"`+ForbidAnnotation+`":"calendar, mail",`, 1)))
	assert.Equal(t, []string{"calendar", "mail", ScreenConnector}, forbidden(), "its own among them")
	lead, _, err := p.AccessBot("ada")
	require.NoError(t, err)
	assert.Equal(t, []string{"mail", ScreenConnector}, lead.Forbidden, "and not the other way round")
}

// The workspace of a worker says that it is one, which its share of the CPUs goes by, and another's says nothing.
func TestAccessServer_SaysThatAWorkspaceIsAWorkers(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, ``)
	_, _, err := svc.PutObject(v1alpha1.KindBot, "fix", []byte(workerOf("fix", "ada")), Precondition{})
	require.NoError(t, err)
	worker, _, err := svc.AccessBot("fix")
	require.NoError(t, err)
	key := newKey(t)
	acquired(t, s, place, key)
	place.uids = map[string]string{"fix": worker.UID}
	response := sendFor(t, s, place, key, "fix", http.MethodPut, access.WorkspacesPath+"main")
	require.Equal(t, http.StatusOK, response.Code, "acquire: %s", response.Body)

	made, err := provider.List(t.Context())
	require.NoError(t, err)
	said := map[string]string{}
	for _, w := range made {
		said[w.Spec.Labels[labelBot]] = w.Spec.Labels[hostworkspace.LabelWorker]
	}
	assert.Equal(t, map[string]string{"ada": "", "fix": "true"}, said)
}

// ordinary is workerOf that works for none.
func ordinary(name string) string {
	return strings.Replace(workerOf(name, "ada"), `,"worksFor":{"bot":"ada","as":"Worker"}`, "", 1)
}

// declaring is a place whose declaration directory has the Bot lead, for which the worker fix has a task in hand.
type declaring struct {
	*stopped
	dir string
}

func newDeclaring(t *testing.T) *declaring {
	t.Helper()
	d := &declaring{stopped: newStopped(t), dir: t.TempDir()}
	d.opts.DeclarationsDir = d.dir
	d.writes("lead.json", ordinary("lead"))
	d.restarts("child-1")
	require.NoError(t, d.puts("fix", workerOf("fix", "lead")))
	d.reports("child-1")

	return d
}

func (d *declaring) writes(file, body string) {
	d.Helper()
	require.NoError(d, os.WriteFile(filepath.Join(d.dir, file), []byte(body), 0o600))
}

func (d *declaring) reports(instance string) {
	d.Helper()
	require.NoError(d, d.ReportTask(instance, "fix", "t-"+instance, hosting.Task{Summary: "hello"}))
	require.True(d, d.Busy("fix"))
}

// waits asserts that fix is there and that nothing runs it.
func (d *declaring) waits(why string) {
	d.Helper()
	_, err := d.Object(v1alpha1.KindBot, "fix")
	require.NoError(d, err, why)
	_, runs := d.assignedBot("fix")
	assert.False(d, runs, why)
	assert.False(d, d.Busy("fix"), why)
	assert.Equal(d, v1alpha1.ReasonStopped, d.conditionOf("fix"), why)
}

// A declaration file that cannot be read as its Bot for a while deletes neither the Bot nor one that works for it.
func TestWorksFor_WaitsWhileTheFileOfItsBotCannotBeRead_OBJ13(t *testing.T) {
	for name, broken := range map[string]string{
		"no JSON":                      `{"kind":`,
		"a binding that is not there":  strings.Replace(ordinary("lead"), `"annotations"`, `"labels":{"bot.garam.sh/managed-by":"garam"},"annotations"`, 1),
		"a field no file may carry":    workerOf("lead", "ada"),
		"a name the place cannot have": strings.Replace(ordinary("lead"), `"lead"`, `"No Name"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			d := newDeclaring(t)
			uid, _ := d.BotUID("lead")
			_, err := d.SetStopped("lead", false)
			require.NoError(t, err)

			d.writes("lead.json", broken)
			d.Rescan()
			_, err = d.Object(v1alpha1.KindBot, "lead")
			require.ErrorIs(t, err, ErrNotFound)
			d.waits("its bot's file is broken")
			d.Rescan()
			d.waits("nothing changed")
			d.restarts("child-2")
			d.waits("the daemon started again")

			d.writes("lead.json", ordinary("lead"))
			d.Rescan()
			_, runs := d.assignedBot("fix")
			assert.True(t, runs)
			now, _ := d.BotUID("lead")
			assert.Equal(t, uid, now)

			d.writes("lead.json", broken)
			d.Rescan()
			require.NoError(t, os.Remove(filepath.Join(d.dir, "lead.json")))
			d.Rescan()
			_, err = d.Object(v1alpha1.KindBot, "fix")
			assert.ErrorIs(t, err, ErrNotFound, "the broken file is removed")
			_, held := d.BotUID("lead")
			assert.False(t, held)
		})
	}
}

// A Bot whose own file went is deleted though another file is broken, and one deleted through the API is too.
func TestDeclarations_ABrokenFileKeepsNoOtherBot(t *testing.T) {
	d := newDeclaring(t)
	d.writes("broken.json", `{"kind":`)
	d.Rescan()
	require.NoError(t, d.puts("bob", ordinary("bob")))
	d.restarts("child-2")
	was, _, err := d.AccessBot("bob")
	require.NoError(t, err)

	require.NoError(t, d.DeleteObject(v1alpha1.KindBot, "bob", "", Precondition{}))
	d.restarts("child-3")
	require.NoError(t, os.Remove(filepath.Join(d.dir, "lead.json")))
	d.Rescan()

	_, err = d.Object(v1alpha1.KindBot, "fix")
	assert.ErrorIs(t, err, ErrNotFound)
	require.NoError(t, d.puts("bob", ordinary("bob")))
	is, _, err := d.AccessBot("bob")
	require.NoError(t, err)
	assert.NotEqual(t, was.UID, is.UID)
}

// One made through the API under the name of a Bot whose file is broken is that Bot until it is deleted.
func TestDeclarations_ABotMadeInPlaceOfABrokenFileIsDeletedAsAnother(t *testing.T) {
	d := newDeclaring(t)
	uid, _ := d.BotUID("lead")
	d.writes("lead.json", `{"kind":`)
	d.Rescan()
	require.NoError(t, d.puts("lead", ordinary("lead")))
	now, _ := d.BotUID("lead")
	require.Equal(t, uid, now)

	require.NoError(t, d.DeleteObject(v1alpha1.KindBot, "lead", "", Precondition{}))
	d.restarts("child-2")

	_, held := d.BotUID("lead")
	assert.False(t, held)
}

// The file a Bot is of is the one it was last read from, though nothing else of it changed.
func TestDeclarations_ABrokenFileIsOfTheBotItWasRenamedWith(t *testing.T) {
	d := newDeclaring(t)
	require.NoError(t, os.Rename(filepath.Join(d.dir, "lead.json"), filepath.Join(d.dir, "moved.json")))
	d.Rescan()
	d.writes("moved.json", `{"kind":`)
	d.Rescan()

	d.waits("its bot's file is broken")
}

// A stop and the messages outlive a file that cannot be read for a while, over a restart too.
func TestDeclarations_ABotKeepsItsStopAndMessagesOverABrokenFile(t *testing.T) {
	d := newDeclaring(t)
	_, err := d.GiveMessage("lead", "m", v1alpha1.NewMessage{Content: "hello", Files: []v1alpha1.MessageFile{{Name: "a.txt", Data: []byte("a")}}})
	require.NoError(t, err)
	file := filepath.Join(AttachmentsDir(d.opts.StateDir), "lead", "m")
	require.DirExists(t, file)
	_, err = d.SetStopped("lead", true)
	require.NoError(t, err)
	d.writes("lead.json", `{"kind":`)
	d.Rescan()
	d.restarts("child-2")
	d.writes("lead.json", ordinary("lead"))
	d.Rescan()

	e, err := d.Object(v1alpha1.KindBot, "lead")
	require.NoError(t, err)
	assert.True(t, e.Stopped)
	_, err = d.Message("lead", "m")
	assert.NoError(t, err)
	assert.DirExists(t, file)
}

// unreadable has the declarations directory fail to be read, until the function it answers is called.
func (d *declaring) unreadable() (again func()) {
	d.Helper()
	loop := filepath.Join(d.dir, "loop.json")
	require.NoError(d, os.Symlink(loop, loop))

	return func() { require.NoError(d, os.Remove(loop)) }
}

func TestWorksFor_StaysWhileItsBotIsNotKnownToBeDeleted_OBJ13(t *testing.T) {
	t.Run("the directory cannot be read", func(t *testing.T) {
		d := newDeclaring(t)
		again := d.unreadable()
		d.restarts("child-2")
		_, err := d.Object(v1alpha1.KindBot, "lead")
		require.ErrorIs(t, err, ErrNotFound, "control: nothing was read")
		d.waits("the directory cannot be read")
		again()
		d.Rescan()
		_, runs := d.assignedBot("fix")
		assert.True(t, runs)
	})
	t.Run("its file is held back", func(t *testing.T) {
		d := newDeclaring(t)
		d.writes("lead.json", strings.Replace(ordinary("lead"), `"harness":"claude-code"`, `"harness":"claude-code","confined":true`, 1))
		d.restarts("child-2")
		_, err := d.Object(v1alpha1.KindBot, "lead")
		require.ErrorIs(t, err, ErrNotFound, "control: it was made with another confinement")
		d.waits("its file is held back")
	})
}

// What a Bot was made as holds over a restart, where no object is there to compare with (WORK-1).
func TestWorksFor_IsNotTakenOverByAnotherDeclaration_OBJ13(t *testing.T) {
	t.Run("a file with a worker's name", func(t *testing.T) {
		d := newDeclaring(t)
		_, _, err := d.AccessBot("fix")
		require.NoError(t, err)
		uid, _ := d.BotUID("fix")
		d.writes("fix.json", ordinary("fix"))
		d.restarts("child-2")

		lead := d.WorkingFor("lead")
		assert.Equal(t, map[string]string{"fix": uid}, lead)
		_, err = d.SetStopped("lead", true)
		require.NoError(t, err)
		_, runs := d.assignedBot("fix")
		assert.False(t, runs)
	})
	t.Run("a worker that was never given an identity", func(t *testing.T) {
		d := newDeclaring(t)
		d.mu.Lock()
		delete(d.botUIDs, "fix")
		require.NoError(t, d.saveLocked())
		d.mu.Unlock()
		d.writes("fix.json", ordinary("fix"))
		d.restarts("child-2")
		assert.Contains(t, d.WorkingFor("lead"), "fix")
	})
	t.Run("a worker with the name of a bot of a file that was not read", func(t *testing.T) {
		d := newDeclaring(t)
		again := d.unreadable()
		d.restarts("child-2")
		assert.ErrorIs(t, d.puts("lead", workerOf("lead", "ada")), errWorksForOtherwise)
		again()
		d.Rescan()
		_, err := d.Object(v1alpha1.KindBot, "lead")
		require.NoError(t, err)
		require.NoError(t, d.DeleteObject(v1alpha1.KindBot, "ada", "", Precondition{}))
		_, err = d.Object(v1alpha1.KindBot, "lead")
		assert.NoError(t, err)
	})
	t.Run("a bot with the name of a worker that is not there", func(t *testing.T) {
		d := newDeclaring(t)
		_, _, err := d.AccessBot("fix")
		require.NoError(t, err)
		d.unreadable()
		d.restarts("child-2")
		d.mu.Lock()
		delete(d.objects, v1alpha1.KindBot+"/fix")
		require.NoError(t, d.saveLocked())
		d.mu.Unlock()
		d.restarts("child-3")
		assert.ErrorIs(t, d.puts("fix", ordinary("fix")), errWorksForOtherwise)
		assert.ErrorContains(t, d.puts("fix", workerOf("fix", "ada")), "another bot")
	})
	t.Run("not once it is known to be deleted", func(t *testing.T) {
		d := newDeclaring(t)
		d.mu.Lock()
		d.unread = true
		delete(d.objects, v1alpha1.KindBot+"/fix")
		delete(d.botUIDs, "fix")
		require.NoError(t, d.saveLocked())
		d.mu.Unlock()
		d.restarts("child-2")
		assert.NoError(t, d.puts("fix", ordinary("fix")))
	})
}

// A file that gives its Bot another owner has those that work for it stop, their tasks in hand too.
func TestWorksFor_StopsWhereItsBotIsAnotherOwners_OBJ13(t *testing.T) {
	d := newDeclaring(t)
	d.mu.Lock()
	d.bindings["garam"] = v1alpha1.Binding{Name: "garam", Origin: v1alpha1.OriginAPI}
	d.mu.Unlock()

	d.writes("lead.json", strings.Replace(ordinary("lead"), `"annotations"`, `"labels":{"bot.garam.sh/managed-by":"garam"},"annotations"`, 1))
	d.Rescan()

	e, err := d.Object(v1alpha1.KindBot, "lead")
	require.NoError(t, err)
	require.Equal(t, "garam", e.Owner)
	d.waits("its bot is another owner's")
}

// A worker whose declaration is not kept leaves nothing under its name.
func TestWorksFor_LeavesNothingWhereItIsNotKept_OBJ13(t *testing.T) {
	p := newStopped(t)
	require.NoError(t, p.puts("bob", workerOf("bob", "ada")), "the identity of ada is kept")
	kept := p.opts.StateDir
	p.service.opts.StateDir = filepath.Join(kept, "none")
	require.ErrorIs(t, p.puts("fix", workerOf("fix", "ada")), ErrNotKept)
	p.service.opts.StateDir = kept

	require.NoError(t, p.puts("fix", ordinary("fix")))
	require.NoError(t, p.DeleteObject(v1alpha1.KindBot, "ada", "", Precondition{}))
	_, err := p.Object(v1alpha1.KindBot, "fix")
	assert.NoError(t, err)
}

// The switch that turns a Bot's isolation off turns off none of one that works for it, its own entry neither.
func TestWorksFor_IsIsolatedWhereIsolationIsTurnedOff_OBJ13(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	putBot(t, kept, "fix", `,"annotations":{"bot.garam.sh/sandbox-required":"true"}`, `"harness":"claude-code","auth":"apiKey"`, `,"worksFor":{"bot":"ada","as":"Worker"}`)
	putBot(t, kept, "bob", "", `"harness":"claude-code","auth":"apiKey"`, "")
	kept.opts.Unisolates = func(string) bool { return true }

	for name, unisolated := range map[string]bool{"ada": true, "bob": true, "fix": false} {
		bot, runs, err := kept.AccessBot(name)
		require.NoError(t, err)
		require.True(t, runs)
		assert.Equal(t, unisolated, bot.Unisolated, name)
	}
}
