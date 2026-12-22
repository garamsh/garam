package claudeadapter

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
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

		return end.Outcome, end.Reason
	}
	if id := kept.Session(); id != "" {
		end := s.runClaude(ctx, task, id, true, emit)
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

// What Claude Code says where it cannot continue a conversation, read from release 2.1.329: one it
// holds no transcript of, one its own compaction could not bring within the model's context, and one
// the model's API refuses as malformed.
const (
	saysNotFound  = "No conversation found with session ID"
	saysTooLong   = "Prompt is too long"
	saysMalformed = "API Error: 400"
)

// unresumable is whether a run that continued a conversation failed for the conversation, and not for
// the account, the model's service or the caller. A harness that ended with no word at all counts, as
// one that dies reading its transcript does.
func (o outcome) unresumable() bool {
	if o.Outcome != v1alpha1.OutcomeFailed {
		return false
	}
	if !o.Seen {
		return !o.Answered
	}
	for _, says := range []string{saysNotFound, saysTooLong, saysMalformed} {
		if strings.HasPrefix(o.Reason, says) {
			return true
		}
	}

	return false
}

// forgetTimeout bounds the harness's own removal of a conversation.
const forgetTimeout = time.Minute

// saysNothingKept is what `claude project purge` says, failing, where it keeps nothing of a folder.
const saysNothingKept = "No Claude Code project data found"

// Forget removes a conversation (CONV-3): what Claude Code keeps of its worktree, by its own command,
// then the worktree and the record.
func (s *session) Forget(ctx context.Context, name string) error {
	kept := s.conversation(name)
	ctx, cancel := context.WithTimeout(ctx, forgetTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.cfg.Command, "project", "purge", "--yes", kept.Dir())
	cmd.Dir = s.cfg.DefaultDir
	cmd.Env = s.harnessEnv(nil)
	cmd.WaitDelay = 5 * time.Second
	if out, err := cmd.CombinedOutput(); err != nil && !strings.Contains(string(out), saysNothingKept) {
		return fmt.Errorf("the harness did not remove its records: %w", err)
	}

	return kept.Forget()
}
