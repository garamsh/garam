package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// pairOf holds for a message m between ?1 and ?2 that is in no chat, or
// in the chat one of them names where the other is the owner.
const pairOf = "(m.chat = CASE WHEN ?1 = 'owner' THEN ?2 WHEN ?2 = 'owner' THEN ?1 END OR " +
	"(m.chat IS NULL AND ((m.sender = ?1 AND m.recipient = ?2) OR (m.sender = ?2 AND m.recipient = ?1))))"

// inChat holds for the chat between ?1 and ?2: what Conversation shows,
// and what was held or refused of it.
const inChat = "(m.kind = 'chat' OR m.result = 1) AND " + pairOf

const chatColumns = "id, bot, first, name, named_by, archived, side_bot, created_at, turned_at"

// Chats implements message.Repository.
func (r *Repository) Chats(ctx context.Context, bot string) ([]message.Chat, error) {
	return r.chats(ctx, "bot = ? ORDER BY first DESC, created_at, id", bot)
}

// Chat implements message.Repository.
func (r *Repository) Chat(ctx context.Context, id string) (message.Chat, error) {
	all, err := r.chats(ctx, "id = ?", id)
	if err != nil {
		return message.Chat{}, err
	}
	if len(all) == 0 {
		return message.Chat{}, message.ErrUnknownChat
	}
	return all[0], nil
}

func (r *Repository) chats(ctx context.Context, where string, args ...any) (all []message.Chat, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+chatColumns+" FROM chats WHERE "+where, args...)
	if err != nil {
		return nil, fmt.Errorf("read the chats: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var c message.Chat
		var created, turned int64
		if err := rows.Scan(&c.ID, &c.Bot, &c.First, &c.Name, &c.NamedBy, &c.Archived, &c.SideBot, &created, &turned); err != nil {
			return nil, fmt.Errorf("read the chats: %w", err)
		}
		c.CreatedAt = time.UnixMilli(created).UTC()
		if turned != 0 {
			c.TurnedAt = time.UnixMilli(turned).UTC()
		}
		all = append(all, c)
	}
	return all, rows.Err()
}

// SetChat implements message.Repository.
func (r *Repository) SetChat(ctx context.Context, id string, change message.ChatChange) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO chats (id, bot, first, created_at) SELECT ?1, ?1, 1, ?2 "+
				"WHERE NOT EXISTS (SELECT 1 FROM chats WHERE id = ?1)", id, time.Now().UnixMilli()); err != nil {
			return err
		}
		if change.Name != nil {
			// A name the owner takes away leaves the chat to be named again.
			if _, err := tx.ExecContext(ctx,
				"UPDATE chats SET name = ?2, named_by = CASE WHEN ?2 = '' THEN '' ELSE 'owner' END WHERE id = ?1",
				id, *change.Name); err != nil {
				return err
			}
		}
		if change.Archived != nil {
			if _, err := tx.ExecContext(ctx,
				"UPDATE chats SET archived = ? WHERE id = ?", *change.Archived, id); err != nil {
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

// chatSettings answers what each chat is listed with, by its ID.
func (r *Repository) chatSettings(ctx context.Context) (all map[string]message.ChatSettings, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT c.id, c.name, c.named_by, c.archived, "+
			"COALESCE((SELECT t.work_name FROM messages m JOIN tasks t ON t.message = m.id "+
			"WHERE m.chat = c.id AND t.work_name <> '' ORDER BY m.seq LIMIT 1), ''), "+
			"COALESCE((SELECT m.body FROM messages m WHERE m.chat = c.id AND (m.kind = 'chat' OR m.result = 1) "+
			"AND m.woke = '' AND m.state = 'sent' AND trim(m.body) <> '' ORDER BY m.seq LIMIT 1), '') "+
			"FROM chats c")
	if err != nil {
		return nil, fmt.Errorf("list the chats: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = map[string]message.ChatSettings{}
	for rows.Next() {
		var id, name, work, body string
		var by message.ChatNamedBy
		var kept message.ChatSettings
		if err := rows.Scan(&id, &name, &by, &kept.Archived, &work, &body); err != nil {
			return nil, fmt.Errorf("list the chats: %w", err)
		}
		if by == message.NamedByOwner {
			kept.Name = name
		}
		// A further chat keeps the name it was given; a first chat keeps
		// the owner's alone, so the rest is read here.
		kept.Title = cmp.Or(name, work, message.FirstWords(body))
		all[id] = kept
	}
	return all, rows.Err()
}

// ChatMessages implements message.Repository.
func (r *Repository) ChatMessages(ctx context.Context, a, b string) (all []message.ChatMessage, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT m.id, COALESCE(t.bot, ''), COALESCE(t.lane, '') FROM messages m LEFT JOIN tasks t ON t.message = m.id "+
			"WHERE "+inChat+" ORDER BY m.seq", a, b)
	if err != nil {
		return nil, fmt.Errorf("list the chat's messages: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var m message.ChatMessage
		if err := rows.Scan(&m.ID, &m.Bot, &m.Lane); err != nil {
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
func (r *Repository) DeleteMessages(ctx context.Context, ids []string, chat string) error {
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
		// The chat's name is drawn from its words, so its row goes with
		// them, before the log is emptied.
		if _, err := tx.ExecContext(ctx, "UPDATE chats SET conversation = '' WHERE id = ?", chat); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM chats WHERE id = ?1 AND NOT EXISTS (SELECT 1 FROM messages WHERE chat = ?1)", chat); err != nil {
			return err
		}
		// A further chat's waits would wake a chat that is gone.
		_, err := tx.ExecContext(ctx,
			"DELETE FROM wake_events WHERE chat = ?1 AND NOT EXISTS (SELECT 1 FROM chats WHERE id = ?1)", chat)
		return err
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

// ChatOfSide implements message.Repository.
func (r *Repository) ChatOfSide(ctx context.Context, side string) (message.Chat, bool, error) {
	var id string
	err := r.db.QueryRowContext(ctx, "SELECT id FROM chats WHERE side_bot = ? AND side_bot <> ''", side).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return message.Chat{}, false, nil
	}
	if err != nil {
		return message.Chat{}, false, fmt.Errorf("find the chat of a side bot: %w", err)
	}
	chat, err := r.Chat(ctx, id)
	return chat, err == nil, err
}

// ChatSides implements message.Repository.
func (r *Repository) ChatSides(ctx context.Context) (all map[string][]string, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT bot, side_bot FROM chats WHERE side_bot <> '' ORDER BY side_bot")
	if err != nil {
		return nil, fmt.Errorf("list the chats' side bots: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = map[string][]string{}
	for rows.Next() {
		var bot, side string
		if err := rows.Scan(&bot, &side); err != nil {
			return nil, fmt.Errorf("list the chats' side bots: %w", err)
		}
		all[bot] = append(all[bot], side)
	}
	return all, rows.Err()
}

// ChatWaits implements message.Repository.
func (r *Repository) ChatWaits(ctx context.Context, chat, lane string) (bool, error) {
	var waits bool
	err := r.db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM tasks t JOIN messages m ON m.id = t.message "+
			"WHERE m.chat = ? AND t.lane = ? AND t.state IN ('pending', 'given'))", chat, lane).Scan(&waits)
	if err != nil {
		return false, fmt.Errorf("read whether the chat waits on its bot: %w", err)
	}
	return waits, nil
}

// JoinLane implements message.Repository.
func (r *Repository) JoinLane(ctx context.Context, lane, into string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE tasks SET lane = ? WHERE lane = ? AND state = 'pending'", into, lane)
	if err != nil {
		return fmt.Errorf("have the chat's tasks take turns with its bot's: %w", err)
	}
	return nil
}
