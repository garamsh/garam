package acpadapter

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
)

func (s *session) conversation(name string) agenthome.Conversation {
	return agenthome.NewConversation(s.cfg.DefaultDir, name)
}

// openConversation opens a's ACP session for the next task of the conversation task names (CONV-1): the
// session the home records, loaded, or a new one where it records none or the agent does not load it.
// It answers the input the conversation is to be given, which for a new one begins with what the caller
// remembers of it (CONV-4), and how the task's events are reported: a new one is recorded and reported
// (CONV-2) with the first, so that one the agent never answered in begins again with the next task.
func (s *session) openConversation(ctx context.Context, a *agent, task v1alpha1.TaskRequest, made agenthome.Task, model string, emit func(v1alpha1.Event)) ([]v1alpha1.Input, func(v1alpha1.Event), error) {
	kept := s.conversation(task.Conversation)
	if id := kept.Session(); id != "" && a.loads {
		err := s.loadSession(ctx, a, id, made, model)
		var refusal *rpcError
		if err == nil || !errors.As(err, &refusal) || refusal.Code == codeAuthRequired {
			return task.Input, emit, err
		}
		s.cfg.Log.Warn("the agent could not continue a conversation; it is started anew", "task", task.ID, "code", refusal.Code)
	}
	if err := s.newSession(ctx, a, made.Dir, made.Prompt, model); err != nil {
		return nil, nil, err
	}
	id, started := a.id, false

	return task.Opening(), func(e v1alpha1.Event) {
		if !started {
			started = true
			if err := kept.Keep(id); err != nil {
				s.cfg.Log.Error("a conversation was not recorded; its next task starts it anew", "task", task.ID, "error", err)
			}
			emit(v1alpha1.Event{Type: v1alpha1.EventConversationStarted})
		}
		emit(e)
	}, nil
}

// loadSession continues the session id. The agent replays it as updates, which are no task's events:
// none is reported while no prompt runs. session/load takes no system prompt, so the SOUL, the
// instructions and the memory, which each task is given afresh (HOME-2), go before the task's input.
func (s *session) loadSession(ctx context.Context, a *agent, id string, made agenthome.Task, model string) error {
	a.systemPrompt, a.instructions, a.model = false, made.Prompt, ""
	a.modelOption, a.defaultModel = "", ""
	var loaded newSessionResult
	if err := a.conn.call(ctx, "session/load", loadSessionParams{SessionID: id, Cwd: made.Dir, MCPServers: s.servers}, &loaded); err != nil {
		return fmt.Errorf("session/load: %w", err)
	}
	a.id = id

	return s.chooseFrom(ctx, a, loaded, model)
}

// Forget removes a conversation (CONV-3): the agent's session, where the agent removes one, then the
// worktree and the record. An agent that removes none is an error, as what it keeps would stay.
func (s *session) Forget(ctx context.Context, name string) error {
	kept := s.conversation(name)
	if id := kept.Session(); id != "" {
		ctx, cancel := context.WithTimeout(ctx, s.cfg.StartTimeout)
		defer cancel()
		// The next task starts the agent again under a home, so this one is the removal's alone.
		a, err := s.startAgent(ctx, nil, "")
		if err != nil {
			return err
		}
		defer a.stop()
		if !a.deletes {
			return fmt.Errorf("the harness %s removes no conversation", s.cfg.Profile.Harness)
		}
		if err := a.conn.call(ctx, "session/delete", deleteSessionParams{SessionID: id}, nil); err != nil {
			return fmt.Errorf("session/delete: %w", err)
		}
	}

	return kept.Forget()
}
