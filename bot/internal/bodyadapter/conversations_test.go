package bodyadapter_test

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bodyadapter"
	"github.com/garamsh/garam/bot/internal/conversationfolder"
)

// otherChat names a conversation beside chat.
const otherChat = "conversation-chat-2"

// turn gives a task, waits until nothing of it is left and returns its events.
func (r *rig) turn(id, conversation, text string) ([]v1alpha1.Event, v1alpha1.Event) {
	r.t.Helper()
	r.give("s", id, conversation, text)
	events, end := r.done("s", id)
	r.idle("s")

	return events, end
}

func (r *rig) forget(conversation string) int {
	r.t.Helper()

	return r.call(http.MethodPost, "sessions/s/conversations/"+conversation+"/forget", nil, nil)
}

func begins(events []v1alpha1.Event) bool {
	return len(events) > 0 && events[0].Type == v1alpha1.EventConversationStarted
}

// folderOf is the path of a conversation's folder.
func (r *rig) folderOf(conversation string) string {
	return filepath.Join(r.folder, conversationfolder.Of(conversation))
}

// holds is the names of the files under folder that hold word.
func holds(t *testing.T, folder, word string) []string {
	t.Helper()
	var found []string
	require.NoError(t, filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		content, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(content), word) {
			found = append(found, path)
		}

		return err
	}))

	return found
}

func TestConversations_GoesOnWithEachAndKeepsThemApart(t *testing.T) {
	r := newRig(t)
	r.session("s")

	first, end := r.turn("one", chat, "say plum")
	require.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	second, end := r.turn("two", otherChat, "say kiwi")
	require.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	heardOfOther := r.heard()
	third, end := r.turn("three", chat, "say again")
	require.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)

	assert.True(t, begins(first))
	assert.True(t, begins(second))
	assert.False(t, begins(third), "a conversation that goes on does not begin")
	require.Len(t, heardOfOther, 1)
	assert.Contains(t, heardOfOther[0], "kiwi")
	heard := r.heard()
	require.Len(t, heard, 2)
	assert.Contains(t, heard[0], "plum")
	assert.Contains(t, heard[1], "again")
	assert.Empty(t, holds(t, r.folderOf(chat), "kiwi"))
	assert.Empty(t, holds(t, r.folderOf(otherChat), "plum"))
	assert.NotEmpty(t, holds(t, r.folderOf(chat), "plum"), "the control: what was said is where it was said")
	assert.Equal(t, []string{conversationfolder.Of(chat), conversationfolder.Of(otherChat), conversationfolder.Of(chat)}, r.hold.started())
}

func TestConversations_StaysOnTheOpenOneWithoutAStart(t *testing.T) {
	r := newRig(t)
	r.session("s")

	r.turn("one", chat, "say hello")
	r.turn("two", chat, "say again")

	assert.Len(t, r.hold.started(), 1)
}

func TestConversations_GivesATaskWithoutANameOneOfItsOwn(t *testing.T) {
	r := newRig(t)
	r.session("s")

	events, one := r.turn("one", "", "say plum")
	_, two := r.turn("two", "", "say kiwi")

	assert.Equal(t, v1alpha1.OutcomeCompleted, one.Outcome, one.Reason)
	assert.Equal(t, v1alpha1.OutcomeCompleted, two.Outcome, two.Reason)
	assert.False(t, begins(events), "only a conversation with a name is said to begin")
	require.Len(t, r.heard(), 1)
	assert.Contains(t, r.heard()[0], "kiwi")
}

// What was said earlier is given where the conversation begins, and not where it goes on (CONV-4).
func TestConversations_GivesWhatWasSaidEarlierOnlyAsOneBegins(t *testing.T) {
	r := newRig(t)
	r.session("s")
	for _, id := range []string{"one", "two"} {
		task := v1alpha1.TaskRequest{ID: id, Conversation: chat, Earlier: "We talked before.",
			Input: []v1alpha1.Input{{Text: "say hello", Origin: v1alpha1.OriginPerson}}}
		require.Equal(t, http.StatusAccepted, r.call(http.MethodPost, "sessions/s/tasks", task, nil))
		_, end := r.done("s", id)
		require.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
		r.idle("s")
	}

	says := r.seen.requests()
	require.Len(t, says, 2)
	assert.Len(t, says[0].GetHeard().GetAttachments(), 1)
	assert.Empty(t, says[1].GetHeard().GetAttachments())
}

func TestConversations_GoesOnWithTheOpenOneAfterTheAdapterStartsAgain(t *testing.T) {
	r := newRig(t)
	r.session("s")
	r.turn("one", chat, "say hello")

	r.serve()
	r.session("s")
	events, end := r.turn("two", chat, "say again")

	assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	assert.False(t, begins(events))
	assert.Len(t, r.hold.started(), 1, "the core that ran goes on")
}

// An adapter that ended while a task ran has not seen its end, so another conversation opens only after the
// task's processes are ended.
func TestConversations_EndsARunItDidNotSeeEndBeforeAnotherOpens(t *testing.T) {
	r := newRig(t)
	r.session("s")
	started, after := filepath.Join(r.work, "started"), filepath.Join(r.work, "after")
	r.give("s", "one", chat, "run touch "+started+"; sleep 2\nrun touch "+after)
	require.Eventually(t, func() bool { _, err := os.Stat(started); return err == nil }, 10*time.Second, 10*time.Millisecond)

	r.serve()
	r.session("s")
	ends := len(r.computer.ends())
	_, other := r.turn("two", otherChat, "say hello")
	_, back := r.turn("three", chat, "say back")

	assert.Equal(t, v1alpha1.OutcomeCompleted, other.Outcome, other.Reason)
	assert.Equal(t, v1alpha1.OutcomeCompleted, back.Outcome, back.Reason)
	assert.NoFileExists(t, after, "the task before took no step more")
	assert.Greater(t, len(r.computer.ends()), ends+2, "once for each task and once for the run left")
}

func TestConversations_FailsOnlyTheTurnWhereTheCoreDoesNotStart(t *testing.T) {
	r := newRig(t, func(c *bodyadapter.Config) { c.ChangeWithin = time.Second })
	r.session("s")
	r.turn("one", chat, "say plum")
	r.turn("two", otherChat, "say kiwi")

	r.hold.stop()
	_, end := r.turn("three", chat, "say again")
	open, err := conversationfolder.Current(r.folder)
	require.NoError(t, err)
	r.hold.start()
	events, next := r.turn("four", chat, "say again")

	assert.Equal(t, v1alpha1.OutcomeFailed, end.Outcome)
	assert.Contains(t, end.Reason, "the body did not open the conversation within 1s")
	assert.Empty(t, open, "what did not open is not tried on and on")
	assert.Equal(t, v1alpha1.OutcomeCompleted, next.Outcome, next.Reason)
	assert.False(t, begins(events), "the folder stayed as it was")
	assert.Len(t, r.heard(), 2)
}

func TestConversations_BeginsAnewWhereTheFolderDoesNotCheck(t *testing.T) {
	for name, damage := range map[string]func(t *testing.T, r *rig){
		"the record is cut off": func(t *testing.T, r *rig) {
			require.NoError(t, os.WriteFile(filepath.Join(r.folderOf(chat), "adapter.json"), []byte(`{"kind":`), 0o600))
		},
		"the record is gone": func(t *testing.T, r *rig) {
			require.NoError(t, os.Remove(filepath.Join(r.folderOf(chat), "adapter.json")))
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.session("s")
			r.turn("one", chat, "say plum")

			damage(t, r)
			events, end := r.turn("two", chat, "say again")

			assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
			assert.True(t, begins(events))
			require.Len(t, r.heard(), 1)
			assert.Empty(t, holds(t, r.folder, "plum"), "the folder set aside is deleted")
		})
	}
}

func TestConversations_LeavesAFolderItCannotReadForNow(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	r := newRig(t)
	r.session("s")
	r.turn("one", chat, "say plum")
	path := filepath.Join(r.folderOf(chat), "adapter.json")

	require.NoError(t, os.Chmod(path, 0))
	_, end := r.turn("two", chat, "say again")
	require.NoError(t, os.Chmod(path, 0o600))
	events, next := r.turn("three", chat, "say again")

	assert.Equal(t, v1alpha1.OutcomeFailed, end.Outcome)
	assert.Equal(t, v1alpha1.OutcomeCompleted, next.Outcome, next.Reason)
	assert.False(t, begins(events))
	assert.Len(t, r.heard(), 2)
}

func TestConversations_ForgetsOneAndDeletesItsFolder(t *testing.T) {
	r := newRig(t)
	r.session("s")
	r.turn("one", chat, "say plum")
	r.turn("two", otherChat, "say kiwi")

	require.Equal(t, http.StatusNoContent, r.forget("never-held-conversation"))
	require.DirExists(t, r.folderOf(chat))
	require.Equal(t, http.StatusNoContent, r.forget(chat))

	assert.NoDirExists(t, r.folderOf(chat))
	assert.Empty(t, holds(t, r.folder, "plum"))
	assert.NotEmpty(t, holds(t, r.folderOf(otherChat), "kiwi"), "the other conversation stays")
	assert.Equal(t, http.StatusNoContent, r.forget(chat))
	events, end := r.turn("three", chat, "say again")
	assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	assert.True(t, begins(events))
	assert.Len(t, r.heard(), 1)
}

func TestConversations_FailsAForgetWhileAUnitKeepsSomethingAndAsksAgainUnderTheSameKey(t *testing.T) {
	r := newRig(t, func(c *bodyadapter.Config) { c.ConnectWithin = time.Second })
	r.session("s")
	r.turn("one", chat, "say hello")

	r.seen.keep("computer")
	assert.Equal(t, http.StatusInternalServerError, r.forget(chat))
	assert.DirExists(t, r.folderOf(chat))
	r.seen.keep()
	assert.Equal(t, http.StatusNoContent, r.forget(chat))

	assert.NoDirExists(t, r.folderOf(chat))
	keys := r.seen.forgotten()
	require.Greater(t, len(keys), 1)
	for _, key := range keys {
		assert.Equal(t, keys[0], key)
	}
}

func TestConversations_KeepsAChatAndRemovesWorkOfThirtyDaysAgo(t *testing.T) {
	r := newRig(t)
	r.session("s")
	r.turn("one", chat, "say plum")
	const work = "conversation-of-work"
	give := func(id string) ([]v1alpha1.Event, v1alpha1.Event) {
		task := v1alpha1.TaskRequest{ID: id, Conversation: work,
			Input: []v1alpha1.Input{{Text: "say kiwi", Origin: v1alpha1.OriginController}}}
		require.Equal(t, http.StatusAccepted, r.call(http.MethodPost, "sessions/s/tasks", task, nil))
		events, end := r.done("s", id)
		r.idle("s")

		return events, end
	}
	// The body's spec of this rig trusts a person alone, and hears garam all the same.
	_, end := give("two")
	require.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	age := func(conversation string, days int) {
		path := filepath.Join(r.folderOf(conversation), "adapter.json")
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		var held map[string]any
		require.NoError(t, json.Unmarshal(raw, &held))
		held["last"] = time.Now().Add(-time.Duration(days) * 24 * time.Hour)
		raw, err = json.Marshal(held)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, raw, 0o600))
	}

	age(chat, 400)
	age(work, 29)
	goesOn, _ := give("three")
	age(work, 31)
	anew, _ := give("four")
	events, end := r.turn("five", chat, "say again")

	assert.False(t, begins(goesOn), "the control: 29 days are not 30")
	assert.True(t, begins(anew))
	assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	assert.False(t, begins(events))
}
