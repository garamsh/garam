package sqlite

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// ChatConversation implements message.Repository. An app of before the
// name was kept deletes a chat and leaves its name.
func (r *Repository) ChatConversation(ctx context.Context, bot, fresh string) (name string, err error) {
	if _, err := r.db.ExecContext(ctx,
		"INSERT INTO chat_conversations (bot, name) VALUES (?, ?) ON CONFLICT (bot) DO UPDATE SET name = excluded.name "+
			"WHERE NOT EXISTS (SELECT 1 FROM tasks WHERE conversation = chat_conversations.name)", bot, fresh); err != nil {
		return "", fmt.Errorf("name the chat's conversation: %w", err)
	}
	if err := r.db.QueryRowContext(ctx, "SELECT name FROM chat_conversations WHERE bot = ?", bot).Scan(&name); err != nil {
		return "", fmt.Errorf("read the chat's conversation: %w", err)
	}
	return name, nil
}

// ownTurn holds for a message m the owner wrote themselves to the bot ?1,
// and for a wake of it.
const ownTurn = "m.kind = 'chat' AND m.sender = 'owner' AND m.recipient = ?1 AND (m.own = 1 OR m.wake = 1) AND m.automation = '' AND m.outside = ''"

// Turns implements message.Repository.
func (r *Repository) Turns(ctx context.Context, bot, before string, limit int) (all []message.Message, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+" FROM messages m WHERE m.state = 'sent' AND m.seq < (SELECT seq FROM messages WHERE id = ?2) AND ("+
			"("+ownTurn+") OR (m.sender = ?1 AND m.recipient = 'owner' AND (m.kind = 'chat' OR m.result = 1) AND "+
			"(m.chain IN (SELECT m.id FROM messages m WHERE "+ownTurn+") OR "+
			"m.replied_to IN (SELECT m.id FROM messages m WHERE "+ownTurn+")))) "+
			"ORDER BY m.seq DESC LIMIT ?3", bot, before, limit)
	if err != nil {
		return nil, fmt.Errorf("read the chat's turns: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var m message.Message
		if err := scan(rows, &m); err != nil {
			return nil, fmt.Errorf("read the chat's turns: %w", err)
		}
		all = append(all, m)
	}
	return all, rows.Err()
}

// TurnOf implements message.Repository. An engine that goes on with no
// conversation begins every turn anew and forgets nothing more by it.
func (r *Repository) TurnOf(ctx context.Context, id, conversation string, cut bool) error {
	if _, err := r.db.ExecContext(ctx,
		"UPDATE tasks SET conversation = ?2, would_forget = ?3 AND COALESCE((SELECT t.began = 0 FROM tasks t JOIN messages m ON m.id = t.message "+
			"WHERE t.conversation = ?2 AND t.state = 'done' AND t.stop = 0 AND t.message <> ?1 ORDER BY m.seq DESC LIMIT 1), 0) "+
			"WHERE message = ?1", id, conversation, cut); err != nil {
		return fmt.Errorf("keep the conversation of the task: %w", err)
	}
	return nil
}

// Began implements message.Repository.
func (r *Repository) Began(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE tasks SET began = 1 WHERE message = ?", id); err != nil {
		return fmt.Errorf("record that the conversation began: %w", err)
	}
	return nil
}
