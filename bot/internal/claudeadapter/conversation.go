package claudeadapter

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
	"github.com/garamsh/garam/bot/internal/agentserver"
	"github.com/garamsh/garam/bot/internal/runleft"
)

func (s *session) conversation(name string) agenthome.Conversation {
	return agenthome.NewConversation(s.cfg.DefaultDir, name)
}

// runConversation runs task as the next turn of the conversation it names (CONV-1): continued where
// the home has a record of it, and started anew where it has none or the harness cannot continue it
// (CONV-2). A conversation started anew takes the place of the recorded one only once the model
// answers in it, so a failure that is not the conversation's own, such as an account with no credit,
// loses none.
func (s *session) runConversation(ctx context.Context, task v1alpha1.TaskRequest, emit func(v1alpha1.Event)) (v1alpha1.Outcome, string) {
	kept := s.conversation(task.Conversation)
	ended := func(end outcome) (v1alpha1.Outcome, string) {
		for _, notice := range end.Notices {
			emit(notice)
		}
		agentserver.Caused(ctx, end.Cause)

		return end.Outcome, end.Reason
	}
	if id := kept.Session(); id != "" {
		end := s.runClaude(ctx, task, id, true, emit)
		if end.Silent && !end.Answered && ctx.Err() == nil {
			// It may be the machine's doing and not the conversation's, so the same one is tried again.
			s.cfg.Log.Warn("the harness ended with no word on a conversation; it is continued once more", "task", task.ID, "killed", end.Killed)
			end = s.runClaude(ctx, task, id, true, emit)
		}
		if !end.unresumable() || ctx.Err() != nil {
			return ended(end)
		}
		if end.Answered {
			// The turn did something before it outgrew the model, which a second run would do again. The
			// next task starts the conversation anew instead.
			if err := kept.Drop(); err != nil {
				s.cfg.Log.Error("a conversation that cannot be continued is still recorded", "task", task.ID, "error", err)
			}

			return ended(end)
		}
		s.cfg.Log.Warn("the harness could not continue a conversation; it is started anew", "task", task.ID)
	}
	// The harness holds nothing of the conversation, so it is given what the caller remembers of it (CONV-4).
	task.Input = task.Opening()
	id, started := uuid(), false
	end := s.runClaude(ctx, task, id, false, func(e v1alpha1.Event) {
		if !started {
			started = true
			if err := kept.Keep(id); err != nil {
				s.cfg.Log.Error("a conversation was not recorded; its next task starts it anew", "task", task.ID, "error", err)
			}
			emit(v1alpha1.Event{Type: v1alpha1.EventConversationStarted})
		}
		emit(e)
	})

	return ended(end)
}

// unusable is how what Claude Code says begins where it cannot continue a conversation, read from
// release 2.1.329: one it holds no transcript of, one its own compaction could not bring within the
// model's context, and the three faults of a conversation's form that it tells apart among the model
// API's refusals. Any other refusal, such as an account's limit, which the API also answers 400, says
// nothing of the conversation.
var unusable = []string{
	"No conversation found with session ID",
	"Prompt is too long",
	"API Error: 400 due to tool use concurrency issues",
	"API Error: 400 orphaned tool_result in conversation history",
	"API Error: 400 duplicate tool_use ID in conversation history",
}

// refusedThinking is what Claude Code says where the model API refuses the signature of an earlier
// thinking block, as one made over another route to the model may be. Release 2.1.329 takes the blocks
// out and asks again by itself, and leaves them out of the conversation's later turns, so it says this
// only where that did not help.
var refusedThinking = regexp.MustCompile("^API Error: 400 .*Invalid `signature` in `thinking` block")

// unresumable is whether a run that continued a conversation failed for the conversation, and not for
// the account, the model's service, the machine or the caller. A harness that ended with no word counts,
// as one that dies reading its transcript does, unless a signal ended it.
func (o outcome) unresumable() bool {
	if o.Outcome != v1alpha1.OutcomeFailed {
		return false
	}
	if o.Silent {
		return !o.Killed && !o.Answered
	}

	return refusedThinking.MatchString(o.Reason) ||
		slices.ContainsFunc(unusable, func(says string) bool { return strings.HasPrefix(o.Reason, says) })
}

// forgetTimeout bounds the harness's own removal of a conversation.
const forgetTimeout = time.Minute

// saysNothingKept is what `claude project purge` says, failing, where it keeps nothing of a folder.
const saysNothingKept = "No Claude Code project data found"

// Forget removes a conversation (CONV-3): the todo lists of its sessions, what Claude Code keeps of
// its worktree, by its own command, then the worktree and the record.
func (s *session) Forget(ctx context.Context, name string) error {
	kept := s.conversation(name)
	// git and the harness are both started to forget one.
	runleft.Starting()
	ctx, cancel := context.WithTimeout(ctx, forgetTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.cfg.Command, "project", "purge", "--yes", kept.Dir())
	cmd.Dir = s.cfg.DefaultDir
	cmd.Env = s.harnessEnv(nil)
	cmd.WaitDelay = 5 * time.Second
	// The purge leaves todos/, and takes the transcripts that name the sessions, so these go first.
	if err := removeTodos(harnessFolder(cmd.Env), kept.Dir()); err != nil {
		return fmt.Errorf("remove the conversation's todo lists: %w", err)
	}
	if out, err := cmd.CombinedOutput(); err != nil && !strings.Contains(string(out), saysNothingKept) {
		return fmt.Errorf("the harness did not remove its records: %w", err)
	}

	return kept.Forget()
}

// notInProjectName is what Claude Code writes as "-" in the name of its folder for a working folder.
var notInProjectName = regexp.MustCompile(`[^A-Za-z0-9]`)

// harnessFolder is the configuration folder a harness started with env keeps its state in.
func harnessFolder(env []string) string {
	home, dir := "", ""
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		switch name {
		case "HOME":
			home = value
		case "CLAUDE_CONFIG_DIR":
			dir = value
		}
	}

	return cmp.Or(dir, filepath.Join(home, ".claude"))
}

// removeTodos removes the todo lists in the harness's folder of every session it holds a transcript
// of for the working folder workdir. It follows no link out of the harness's folder.
func removeTodos(harness, workdir string) error {
	root, err := os.OpenRoot(harness)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	read := func(dir string) ([]fs.DirEntry, error) {
		entries, err := fs.ReadDir(root.FS(), dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}

		return entries, err
	}
	sessions, err := read(path.Join("projects", notInProjectName.ReplaceAllString(workdir, "-")))
	if err != nil {
		return err
	}
	todos, err := read("todos")
	if err != nil {
		return err
	}
	for _, entry := range sessions {
		session, ok := strings.CutSuffix(entry.Name(), ".jsonl")
		if !ok {
			continue
		}
		for _, todo := range todos {
			if strings.HasPrefix(todo.Name(), session+"-") {
				if err := root.Remove(path.Join("todos", todo.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
			}
		}
	}

	return nil
}
