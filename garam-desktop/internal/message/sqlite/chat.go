package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// pairOf holds for a message m between ?1 and ?2 that is in no chat, or
// in the chat one of them names where the other is the owner.
const pairOf = "(m.chat = CASE WHEN ?1 = 'owner' THEN ?2 WHEN ?2 = 'owner' THEN ?1 END OR " +
	"(m.chat IS NULL AND ((m.sender = ?1 AND m.recipient = ?2) OR (m.sender = ?2 AND m.recipient = ?1))))"

// inChat holds for the chat between ?1 and ?2: what Conversation shows,
// and what was held or refused of it.
const inChat = "(m.kind = 'chat' OR m.result = 1) AND " + pairOf

const chatColumns = "id, bot, first, name, named_by, archived, side_bot, created_at, turned_at, named_at"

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
		var created, turned, named int64
		if err := rows.Scan(&c.ID, &c.Bot, &c.First, &c.Name, &c.NamedBy, &c.Archived, &c.SideBot, &created, &turned, &named); err != nil {
			return nil, fmt.Errorf("read the chats: %w", err)
		}
		c.CreatedAt = time.UnixMilli(created).UTC()
		if turned != 0 {
			c.TurnedAt = time.UnixMilli(turned).UTC()
		}
		if named != 0 {
			c.NamedAt = time.UnixMilli(named).UTC()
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
		"SELECT c.id, c.name, c.named_by, c.named_at, c.archived, "+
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
		var named int64
		if err := rows.Scan(&id, &name, &by, &named, &kept.Archived, &work, &body); err != nil {
			return nil, fmt.Errorf("list the chats: %w", err)
		}
		if by == message.NamedByOwner {
			kept.Name = name
		}
		// A further chat keeps the name it was given; a first chat keeps
		// the owner's alone, so the rest is read here.
		kept.Title = cmp.Or(name, work, message.FirstWords(body))
		kept.Given = name
		if named != 0 {
			kept.NamedAt = time.UnixMilli(named).UTC()
		}
		all[id] = kept
	}
	return all, rows.Err()
}

// ChatMessages implements message.Repository.
func (r *Repository) ChatMessages(ctx context.Context, a, b string) ([]message.ChatMessage, error) {
	return r.chatMessages(ctx, "", a, b)
}

// chatMessages is ChatMessages of those bound holds for too.
func (r *Repository) chatMessages(ctx context.Context, bound string, args ...any) (all []message.ChatMessage, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT m.id, COALESCE(t.bot, ''), COALESCE(t.lane, '') FROM messages m LEFT JOIN tasks t ON t.message = m.id "+
			"WHERE "+inChat+bound+" ORDER BY m.seq", args...)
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

// deleteMessages deletes the messages of answers with their files, tasks,
// tool uses and work, and runs after in the same transaction. What points
// at a message from outside the chat stays and points at nothing.
func (r *Repository) deleteMessages(
	ctx context.Context, of func(*sql.Tx) ([]string, error), after func(*sql.Tx) error,
) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		ids, err := of(tx)
		if err != nil {
			return err
		}
		list, err := json.Marshal(ids)
		if err != nil {
			return err
		}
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
		return after(tx)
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

// BeginDeletion implements message.Repository.
func (r *Repository) BeginDeletion(ctx context.Context, id string, at time.Time) (message.ChatCut, error) {
	var cut message.ChatCut
	err := r.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE chats SET conversation = '' WHERE id = ?", id); err != nil {
			return err
		}
		// The last of the chat's own: a later message gets a higher number
		// as long as that one is there, and DeleteCut drops the bound with
		// it.
		var upto int64
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(m.seq), 0) FROM messages m WHERE "+inChat,
			participant.OwnerID, id).Scan(&upto); err != nil {
			return err
		}
		var err error
		cut, err = scanCut(tx.QueryRowContext(ctx,
			"INSERT INTO chat_deletions (chat, bot, asked_at, upto) "+
				"VALUES (?1, COALESCE((SELECT bot FROM chats WHERE id = ?1), ?1), ?2, ?3) "+
				"ON CONFLICT (chat) DO UPDATE SET asked_at = excluded.asked_at, upto = excluded.upto, "+
				"tries = 0, next_at = 0 RETURNING "+cutColumns, id, at.UnixMilli(), upto))
		return err
	})
	if err != nil {
		return message.ChatCut{}, fmt.Errorf("keep that the chat is being deleted: %w", err)
	}
	return cut, nil
}

const cutColumns = "chat, bot, asked_at, upto, tries, next_at"

func scanCut(row interface{ Scan(...any) error }) (message.ChatCut, error) {
	var c message.ChatCut
	var asked, next int64
	if err := row.Scan(&c.Chat, &c.Bot, &asked, &c.UpTo, &c.Tries, &next); err != nil {
		return message.ChatCut{}, err
	}
	c.AskedAt = time.UnixMilli(asked).UTC()
	if next != 0 {
		c.NextAt = time.UnixMilli(next).UTC()
	}
	return c, nil
}

// CutMessages implements message.Repository.
func (r *Repository) CutMessages(ctx context.Context, cut message.ChatCut) ([]message.ChatMessage, error) {
	return r.chatMessages(ctx, " AND m.seq <= ?3", participant.OwnerID, cut.Chat, cut.UpTo)
}

// DeleteCut implements message.Repository.
func (r *Repository) DeleteCut(ctx context.Context, cut message.ChatCut, ids []string) error {
	return r.deleteMessages(ctx, func(tx *sql.Tx) ([]string, error) {
		var kept bool
		if err := tx.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM chat_deletions WHERE chat = ? AND asked_at = ? AND upto = ?)",
			cut.Chat, cut.AskedAt.UnixMilli(), cut.UpTo).Scan(&kept); err != nil {
			return nil, err
		}
		if !kept {
			return nil, message.ErrDeletedAgain
		}
		answers, err := answersTo(ctx, tx, ids)
		return append(slices.Clone(ids), answers...), err
	}, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"UPDATE chats SET name = '', named_by = '' WHERE id = ? AND named_by <> 'owner'", cut.Chat); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM chats WHERE id = ?1 AND NOT EXISTS (SELECT 1 FROM messages WHERE chat = ?1)", cut.Chat); err != nil {
			return err
		}
		// A further chat's waits would wake a chat that is gone.
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM wake_events WHERE chat = ?1 AND NOT EXISTS (SELECT 1 FROM chats WHERE id = ?1)", cut.Chat); err != nil {
			return err
		}
		// The messages are gone, and their numbers may be given again.
		_, err := tx.ExecContext(ctx, "UPDATE chat_deletions SET upto = 0 WHERE chat = ?", cut.Chat)
		return err
	})
}

// answersTo are what bots wrote to the owner in the turns of the messages
// ids: what they chatted there, and the turns' results.
func answersTo(ctx context.Context, tx *sql.Tx, ids []string) (answers []string, err error) {
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx,
		"SELECT message FROM turn_chats WHERE task IN (SELECT value FROM json_each(?1)) "+
			"UNION SELECT id FROM messages WHERE result = 1 AND sender <> ?2 "+
			"AND replied_to IN (SELECT value FROM json_each(?1))", string(list), participant.OwnerID)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		answers = append(answers, id)
	}
	return answers, rows.Err()
}

// DeferDeletion implements message.Repository.
func (r *Repository) DeferDeletion(ctx context.Context, id string, next time.Time) error {
	if _, err := r.db.ExecContext(ctx,
		"UPDATE chat_deletions SET tries = tries + 1, next_at = ? WHERE chat = ?", next.UnixMilli(), id); err != nil {
		return fmt.Errorf("keep when the deletion is tried again: %w", err)
	}
	return nil
}

// EndDeletion implements message.Repository.
func (r *Repository) EndDeletion(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM chat_deletions WHERE chat = ?", id); err != nil {
		return fmt.Errorf("keep that the chat's deletion ended: %w", err)
	}
	r.truncateLog(ctx)
	return nil
}

// Deletions implements message.Repository.
func (r *Repository) Deletions(ctx context.Context) (all []message.ChatCut, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+cutColumns+" FROM chat_deletions ORDER BY asked_at")
	if err != nil {
		return nil, fmt.Errorf("list the deletions that were cut off: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		c, err := scanCut(rows)
		if err != nil {
			return nil, fmt.Errorf("list the deletions that were cut off: %w", err)
		}
		all = append(all, c)
	}
	return all, rows.Err()
}

// KeepLeft implements message.Repository.
func (r *Repository) KeepLeft(ctx context.Context, cut message.ChatCut, left message.Deletion) error {
	if _, err := r.db.ExecContext(ctx,
		"INSERT INTO chat_left (chat, bot, kept_by, missing, retries, bot_removed) VALUES (?, ?, ?, ?, ?, ?) "+
			"ON CONFLICT (chat) DO NOTHING",
		cut.Chat, cut.Bot, left.KeptBy, left.Missing, left.Retries, left.BotRemoved); err != nil {
		return fmt.Errorf("keep what the deletion left: %w", err)
	}
	return nil
}

// TakeLeft implements message.Repository.
func (r *Repository) TakeLeft(ctx context.Context, bot string) (message.Deletion, error) {
	var left message.Deletion
	err := r.write(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx,
			"SELECT COALESCE(MAX(kept_by), ''), COALESCE(MAX(missing), ''), COALESCE(MAX(retries), 0), "+
				"COALESCE(MAX(bot_removed), 0) FROM chat_left WHERE bot = ?", bot).
			Scan(&left.KeptBy, &left.Missing, &left.Retries, &left.BotRemoved); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM chat_left WHERE bot = ?", bot)
		return err
	})
	if err != nil {
		return message.Deletion{}, fmt.Errorf("read what the deletions left: %w", err)
	}
	return left, nil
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

// RestingChats implements message.Repository.
func (r *Repository) RestingChats(ctx context.Context, before time.Time) (all []message.RestingChat, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT c.bot, c.side_bot, max(c.turned_at, c.created_at) FROM chats c "+
			"WHERE c.side_bot <> '' AND max(c.turned_at, c.created_at) <= ? "+
			// A turn of the chat to come, in its side Bot or as its bot.
			"AND NOT EXISTS (SELECT 1 FROM tasks t JOIN messages m ON m.id = t.message "+
			"WHERE m.chat = c.id AND t.state IN ('pending', 'given')) "+
			"AND NOT EXISTS (SELECT 1 FROM cards WHERE chat = c.id AND state = 'open') "+
			// A wait, and what is yet to wake the chat.
			"AND NOT EXISTS (SELECT 1 FROM wake_events WHERE chat = c.id AND wake = '') "+
			"ORDER BY c.side_bot", before.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("list the resting chats: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var chat message.RestingChat
		var since int64
		if err := rows.Scan(&chat.Bot, &chat.Side, &since); err != nil {
			return nil, fmt.Errorf("list the resting chats: %w", err)
		}
		chat.Since = time.UnixMilli(since).UTC()
		all = append(all, chat)
	}
	return all, rows.Err()
}

// JoinLane implements message.Repository.
func (r *Repository) JoinLane(ctx context.Context, lane, into string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE tasks SET lane = ? WHERE lane = ? AND state = 'pending'", into, lane)
	if err != nil {
		return fmt.Errorf("have the chat's tasks take turns with its bot's: %w", err)
	}
	return nil
}
