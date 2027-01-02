package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// inChat holds for the chat between ?1 and ?2: what Conversation shows,
// and what was held or refused of it.
const inChat = "(kind = 'chat' OR result = 1) AND ((sender = ?1 AND recipient = ?2) OR (sender = ?2 AND recipient = ?1))"

// SetChat implements message.Repository.
func (r *Repository) SetChat(ctx context.Context, with string, change message.ChatChange) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO chat_settings (participant) VALUES (?) ON CONFLICT (participant) DO NOTHING", with); err != nil {
			return err
		}
		if change.Name != nil {
			if _, err := tx.ExecContext(ctx,
				"UPDATE chat_settings SET name = ? WHERE participant = ?", *change.Name, with); err != nil {
				return err
			}
		}
		if change.Archived != nil {
			if _, err := tx.ExecContext(ctx,
				"UPDATE chat_settings SET archived = ? WHERE participant = ?", *change.Archived, with); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("keep the chat's settings: %w", err)
	}
	return nil
}

// chatSettings answers what the owner keeps of each chat, by the other
// side of it.
func (r *Repository) chatSettings(ctx context.Context) (all map[string]message.Conversation, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT participant, name, archived FROM chat_settings")
	if err != nil {
		return nil, fmt.Errorf("read the chats' settings: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = map[string]message.Conversation{}
	for rows.Next() {
		var c message.Conversation
		if err := rows.Scan(&c.With, &c.Name, &c.Archived); err != nil {
			return nil, fmt.Errorf("read the chats' settings: %w", err)
		}
		all[c.With] = c
	}
	return all, rows.Err()
}

// ChatMessages implements message.Repository.
func (r *Repository) ChatMessages(ctx context.Context, a, b string) (all []message.ChatMessage, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT m.id, COALESCE(t.bot, '') FROM messages m LEFT JOIN tasks t ON t.message = m.id "+
			"WHERE m.seq IN (SELECT seq FROM messages WHERE "+inChat+") ORDER BY m.seq", a, b)
	if err != nil {
		return nil, fmt.Errorf("list the chat's messages: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var m message.ChatMessage
		if err := rows.Scan(&m.ID, &m.Bot); err != nil {
			return nil, fmt.Errorf("list the chat's messages: %w", err)
		}
		all = append(all, m)
	}
	return all, rows.Err()
}

// EndChatTasks implements message.Repository.
func (r *Repository) EndChatTasks(ctx context.Context, ids []string) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx,
				"UPDATE tasks SET state = 'failed', taken = 1 WHERE message = ? AND state = 'pending'", id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("end the chat's waiting tasks: %w", err)
	}
	return nil
}

// DeleteMessages implements message.Repository. What points at a message
// from outside the chat stays and points at nothing.
func (r *Repository) DeleteMessages(ctx context.Context, ids []string) error {
	list, err := json.Marshal(ids)
	if err != nil {
		return fmt.Errorf("delete the chat's messages: %w", err)
	}
	err = r.write(ctx, func(tx *sql.Tx) error {
		// A message may answer one deleted after it, so every reference is
		// dropped before any row is. Each statement takes all of them, so
		// that a table is read once.
		for _, drop := range []string{
			// A wake that is deleted has ended: what it announced wakes
			// nobody again, and stays unread.
			"DELETE FROM wake_events WHERE wake IN (SELECT value FROM json_each(?))",
			"DELETE FROM worker_wakes WHERE wake IN (SELECT value FROM json_each(?))",
			"UPDATE messages SET replied_to = NULL WHERE replied_to IN (SELECT value FROM json_each(?))",
			"DELETE FROM registered_bot_mail WHERE message IN (SELECT value FROM json_each(?))",
			"DELETE FROM tool_uses WHERE task IN (SELECT value FROM json_each(?))",
			"DELETE FROM work_steps WHERE message IN (SELECT value FROM json_each(?))",
			"DELETE FROM tasks WHERE message IN (SELECT value FROM json_each(?))",
			// message_files go with their message.
			"DELETE FROM messages WHERE id IN (SELECT value FROM json_each(?))",
		} {
			if _, err := tx.ExecContext(ctx, drop, string(list)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("delete the chat's messages: %w", err)
	}
	r.truncateLog(ctx)
	return nil
}

// truncateLog moves the write-ahead log into the database and empties
// it: the log holds the deleted words until then. The words are deleted
// whether or not it can, so where it cannot, while another reads the
// database, it is tried again with the next read of the tasks.
func (r *Repository) truncateLog(ctx context.Context) {
	var busy, frames, moved int
	err := r.db.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &frames, &moved)
	if r.logHeld.Store(err != nil || busy != 0); err != nil {
		slog.WarnContext(ctx, "the log of deleted messages is not emptied yet", "error", err)
	}
}

// ForgetChat implements message.Repository.
func (r *Repository) ForgetChat(ctx context.Context, with string) error {
	if _, err := r.db.ExecContext(ctx,
		"DELETE FROM chat_settings WHERE participant = ?1 AND NOT EXISTS "+
			"(SELECT 1 FROM messages WHERE (kind = 'chat' OR result = 1) AND (sender = ?1 OR recipient = ?1))", with); err != nil {
		return fmt.Errorf("drop the chat's settings: %w", err)
	}
	if _, err := r.db.ExecContext(ctx, "DELETE FROM chat_conversations WHERE bot = ?", with); err != nil {
		return fmt.Errorf("drop the chat's conversation: %w", err)
	}
	return nil
}

// SetSuggestions implements message.Repository.
func (r *Repository) SetSuggestions(ctx context.Context, bot string, on bool) error {
	query := "INSERT INTO suggestions_off (bot) VALUES (?) ON CONFLICT (bot) DO NOTHING"
	if on {
		query = "DELETE FROM suggestions_off WHERE bot = ?"
	}
	if _, err := r.db.ExecContext(ctx, query, bot); err != nil {
		return fmt.Errorf("keep whether the bot suggests: %w", err)
	}
	return nil
}

// Suggestions implements message.Repository.
func (r *Repository) Suggestions(ctx context.Context, bot string) (bool, error) {
	var off bool
	if err := r.db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM suggestions_off WHERE bot = ?)", bot).Scan(&off); err != nil {
		return false, fmt.Errorf("read whether the bot suggests: %w", err)
	}
	return !off, nil
}
