// Package sqlite keeps messages and tasks in the hub's database.
package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	domain "github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the message.Repository over the hub's database.
type Repository struct {
	db *sql.DB
	// logHeld says the log still holds deleted words.
	logHeld atomic.Bool
}

var _ message.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const insert = "INSERT INTO messages " +
	"(id, kind, sender, recipient, group_id, body, replied_to, sent_at, state, chain, depth, result, automation, standing, own, for_organization, outside, outside_cut, card, card_note, by_itself, marks, wake, status_only, woke, pressed, here, beginner_kind, beginner, about_worker, chat, writers, of_given) " +
	"VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?)"

// answered has insert make a kept message the reply that has its
// identifier: what the bot chatted in the turn and then answered with.
const answered = " ON CONFLICT (id) DO UPDATE SET replied_to = excluded.replied_to, result = 1"

// TurnChats implements message.Repository.
func (r *Repository) TurnChats(ctx context.Context, id, recipient string) (all []message.Message, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+" FROM turn_chats c JOIN messages m ON m.id = c.message "+
			"WHERE c.task = ? AND m.recipient = ? AND m.state = 'sent' AND m.group_id = '' ORDER BY m.seq",
		id, recipient)
	if err != nil {
		return nil, fmt.Errorf("read what the turn chatted: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var m message.Message
		if err := scan(rows, &m); err != nil {
			return nil, fmt.Errorf("read what the turn chatted: %w", err)
		}
		all = append(all, m)
	}
	return all, rows.Err()
}

// messageMarks is the marks of the message m: the ones kept with it,
// and the outside mark, bit 1, for a request from outside or what the
// message server carried, which a release before the marks were kept
// kept with none.
const messageMarks = "m.marks | (m.outside <> '' OR m.standing <> '')"

const columns = "m.id, m.kind, m.sender, m.recipient, m.group_id, m.body, COALESCE(m.replied_to, ''), " +
	"m.sent_at, m.state, m.chain, m.depth, m.result, m.automation, m.standing, m.own, m.for_organization, " +
	"m.outside, m.outside_cut, m.card, m.card_note, m.by_itself, m.wake, m.status_only, m.woke, m.pressed, m.here, m.beginner_kind, m.beginner, m.about_worker, COALESCE(m.chat, ''), " + messageMarks + ", m.writers, m.of_given"

// entryColumns are what an entry says of its message's task.
const entryColumns = "COALESCE(t.state, ''), COALESCE(t.reason, ''), COALESCE(t.moved_to, ''), " +
	"COALESCE(t.restarted, 0), COALESCE(t.began AND t.would_forget, 0), " +
	"COALESCE(t.stopped_for_memory, 0)"

// Add implements message.Repository.
func (r *Repository) Add(ctx context.Context, m message.Message, bot string) error {
	err := r.write(ctx, func(tx *sql.Tx) error { return add(ctx, tx, m, bot) })
	if err != nil {
		return fmt.Errorf("keep the message: %w", err)
	}
	return nil
}

// AddToNewChat implements message.Repository.
func (r *Repository) AddToNewChat(ctx context.Context, name, sideBot string, m message.Message, bot string) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		namedBy := message.NamedByMessage
		if name == "" {
			namedBy = ""
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO chats (id, bot, first, name, named_by, side_bot, created_at) VALUES (?, ?, 0, ?, ?, ?, ?)",
			m.Chat, m.Recipient, name, namedBy, sideBot, m.SentAt.UnixMilli()); err != nil {
			return err
		}
		return add(ctx, tx, m, bot)
	})
	if err != nil {
		return fmt.Errorf("keep the first message of a chat: %w", err)
	}
	return nil
}

// add keeps m and what it begins.
func add(ctx context.Context, tx *sql.Tx, m message.Message, bot string) error {
	if err := insertMessage(ctx, tx, m, ""); err != nil {
		return err
	}
	if err := addFiles(ctx, tx, m); err != nil {
		return err
	}
	if m.Waits {
		if _, err := tx.ExecContext(ctx, "INSERT INTO queued_letters (message) VALUES (?)", m.ID); err != nil {
			return err
		}
	}
	if m.Untold {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO untold_mail (bot, sender) VALUES (?, ?)",
			m.Recipient, m.Sender); err != nil {
			return err
		}
	}
	if m.Turn != "" {
		into := "turn_chats"
		if m.Kind == message.KindMail {
			into = "turn_letters"
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO "+into+" (message, task) VALUES (?, ?)",
			m.ID, m.Turn); err != nil {
			return err
		}
	}
	if err := noteLetter(ctx, tx, m.ID); err != nil {
		return err
	}
	return addTask(ctx, tx, m.ID, bot)
}

// addTask gives bot a pending task for the message id, unless bot is
// empty.
func addTask(ctx context.Context, tx *sql.Tx, id, bot string) error {
	if bot == "" {
		return nil
	}
	// The task runs in the lane of its message's chat, which for a first
	// chat and for a message of none is the bot's own.
	_, err := tx.ExecContext(ctx,
		"INSERT INTO tasks (message, bot, state, lane) VALUES (?1, ?2, ?3, COALESCE("+
			"(SELECT NULLIF(c.side_bot, '') FROM messages m JOIN chats c ON c.id = m.chat WHERE m.id = ?1 AND c.bot = ?2), ?2))",
		id, bot, message.TaskPending)
	return err
}

// Conversation implements message.Repository. It shows chat, and a
// task's result, which to a bot is mail (ADR-0219 decision 11).
func (r *Repository) Conversation(ctx context.Context, a, b string) (all []message.Entry, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+", "+entryColumns+" FROM messages m LEFT JOIN tasks t ON t.message = m.id "+
			"WHERE "+inChat+" AND m.state = 'sent' ORDER BY m.seq", a, b)
	if err != nil {
		return nil, fmt.Errorf("read the conversation: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var e message.Entry
		if err := scan(rows, &e.Message, &e.Task, &e.Reason, &e.MovedTo, &e.Restarted, &e.Forgot, &e.StoppedForMemory); err != nil {
			return nil, fmt.Errorf("read the conversation: %w", err)
		}
		all = append(all, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.attach(ctx, a, b, all); err != nil {
		return nil, fmt.Errorf("read the conversation: %w", err)
	}
	return all, nil
}

// Conversations implements message.Repository. A conversation's last
// message may be a task's result to a bot, as Conversation shows it,
// and is never a wake's line, which no one said.
func (r *Repository) Conversations(
	ctx context.Context, participant string,
) (all []message.Conversation, err error) {
	unread, err := r.unreadChats(ctx, participant)
	if err != nil {
		return nil, errorx.Wrap(err, "list the conversations")
	}
	settings, err := r.chatSettings(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "list the conversations")
	}
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+" FROM messages m WHERE m.seq IN (SELECT MAX(seq) FROM messages "+
			"WHERE (kind = 'chat' OR result = 1) AND woke = '' AND state = 'sent' "+
			"AND (sender = ?1 OR recipient = ?1) "+
			"GROUP BY COALESCE(chat, CASE WHEN sender = ?1 THEN recipient ELSE sender END)) ORDER BY m.seq DESC",
		participant)
	if err != nil {
		return nil, errorx.Wrap(err, "list the conversations")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var c message.Conversation
		if err := scan(rows, &c.Last); err != nil {
			return nil, errorx.Wrap(err, "list the conversations")
		}
		c.With = c.Last.Sender
		if c.With == participant {
			c.With = c.Last.Recipient
		}
		c.Chat = c.Last.Chat
		c.Unread = unread[cmp.Or(c.Chat, c.With)]
		if participant == domain.OwnerID {
			c.Name, c.Archived = settings[c.Chat].Name, settings[c.Chat].Archived
		}
		all = append(all, c)
	}
	return all, rows.Err()
}

// unreadChat is a chat's message that its recipient has not read.
const unreadChat = "kind = 'chat' AND state = 'sent' AND read = 0"

// unreadChats counts the messages recipient has not read, by chat and
// else by sender. It
// is read before the conversations: the database has one connection,
// which their open rows hold.
func (r *Repository) unreadChats(
	ctx context.Context, recipient string,
) (unread map[string]int, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT COALESCE(chat, sender), COUNT(*) FROM messages WHERE recipient = ? AND "+unreadChat+" GROUP BY 1",
		recipient)
	if err != nil {
		return nil, fmt.Errorf("count the unread chats: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	unread = map[string]int{}
	for rows.Next() {
		var sender string
		var count int
		if err := rows.Scan(&sender, &count); err != nil {
			return nil, fmt.Errorf("count the unread chats: %w", err)
		}
		unread[sender] = count
	}
	return unread, rows.Err()
}

// from holds for a message m that the recipient ?1 got from the sender ?2.
// Beside the owner, the other of the two names a chat; a message of no chat
// is one between the two themselves.
const from = "((?2 <> 'owner' AND m.recipient = ?1 AND (m.chat = ?2 OR (m.chat IS NULL AND m.sender = ?2))) OR " +
	"(?2 = 'owner' AND m.sender = 'owner' AND (m.chat = ?1 OR (m.chat IS NULL AND m.recipient = ?1))))"

// ReadChat implements message.Repository.
func (r *Repository) ReadChat(ctx context.Context, recipient, sender string) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE messages AS m SET read = 1 WHERE "+unreadChat+" AND "+from, recipient, sender)
	if err != nil {
		return errorx.Wrap(err, "mark the chat read")
	}
	return nil
}

// ReadChatThrough is ReadChat of the messages up to a place alone.
func (r *Repository) ReadChatThrough(ctx context.Context, recipient, sender string, place int64) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE messages AS m SET read = 1 WHERE "+unreadChat+" AND "+from+" AND m.seq <= ?3",
		recipient, sender, place)
	return errorx.Wrap(err, "mark the chat read")
}

// Heads implements message.Repository.
func (r *Repository) Heads(ctx context.Context) ([]message.Task, error) {
	if r.logHeld.Load() {
		r.truncateLog(ctx)
	}
	return r.tasks(ctx, head)
}

// Waiting implements message.Repository.
func (r *Repository) Waiting(ctx context.Context, bot string) ([]message.Task, error) {
	return r.tasks(ctx, "t.bot = ? AND t.state = 'pending'", bot)
}

// head holds for each bot's one task that has not ended: the given one,
// or else the oldest pending one.
const head = "t.message = (SELECT n.message FROM tasks n JOIN messages o ON o.id = n.message " +
	"WHERE n.bot = t.bot AND n.state IN ('pending', 'given') ORDER BY n.state = 'pending', o.seq LIMIT 1)"

// Untaken implements message.Repository.
func (r *Repository) Untaken(ctx context.Context) ([]message.Task, error) {
	return r.tasks(ctx, "t.state IN ('done', 'failed') AND t.taken = 0")
}

// tasks answers the tasks where holds, oldest first.
func (r *Repository) tasks(ctx context.Context, where string, args ...any) (all []message.Task, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+", t.bot, t.state, t.started_at IS NOT NULL, t.reason, t.moved_to, t.restarted, t.began, t.stop, COALESCE(t.news_at, 0), t.marks, t.stopped_for_memory, t.isolation, t.lane, t.writers FROM tasks t JOIN messages m ON m.id = t.message "+
			"WHERE "+where+" ORDER BY m.seq", args...)
	if err != nil {
		return nil, fmt.Errorf("list the tasks: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var t message.Task
		var news int64
		var under sql.NullString
		if err := scan(rows, &t.Message, &t.Bot, &t.State, &t.Started, &t.Reason, &t.MovedTo, &t.Restarted, &t.Began, &t.StopAsked, &news, &t.Marks, &t.StoppedForMemory, &under, &t.Lane, &t.Writers); err != nil {
			return nil, fmt.Errorf("list the tasks: %w", err)
		}
		t.Under, t.UnderKept = under.String, under.Valid
		if news != 0 {
			t.NewsAt = time.UnixMilli(news).UTC()
		}
		all = append(all, t)
	}
	return all, rows.Err()
}

// Given implements message.Repository.
func (r *Repository) Given(ctx context.Context, id string) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE tasks SET state = 'given', reason = '' WHERE message = ? AND state = 'pending'", id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE wake_events SET given = 1 WHERE wake = ?", id)
		return err
	})
	if err != nil {
		return fmt.Errorf("record the given task: %w", err)
	}
	return nil
}

// KeepTurnUnder implements message.Repository.
func (r *Repository) KeepTurnUnder(ctx context.Context, id, isolation string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE tasks SET isolation = ? WHERE message = ? AND isolation IS NULL", isolation, id); err != nil {
		return fmt.Errorf("record the isolation of the turn: %w", err)
	}
	return nil
}

// Started implements message.Repository.
func (r *Repository) Started(ctx context.Context, id string, at time.Time) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE tasks SET started_at = ? WHERE message = ? AND started_at IS NULL", at.UnixMilli(), id); err != nil {
		return fmt.Errorf("record the task's start: %w", err)
	}
	return nil
}

// Reason implements message.Repository.
func (r *Repository) Reason(ctx context.Context, id, reason string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE tasks SET reason = ? WHERE message = ? AND state IN ('pending', 'given')", reason, id); err != nil {
		return fmt.Errorf("record why the task waits: %w", err)
	}
	return nil
}

// Moved implements message.Repository.
func (r *Repository) Moved(ctx context.Context, id, account string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE tasks SET moved_to = ? WHERE message = ?", account, id); err != nil {
		return fmt.Errorf("record the account the task moved to: %w", err)
	}
	return nil
}

// Restarted implements message.Repository.
func (r *Repository) Restarted(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE tasks SET restarted = 1 WHERE message = ?", id); err != nil {
		return fmt.Errorf("record that the task ran again: %w", err)
	}
	return nil
}

// StoppedForMemory implements message.Repository.
func (r *Repository) StoppedForMemory(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE tasks SET stopped_for_memory = 1 WHERE message = ?", id); err != nil {
		return fmt.Errorf("record that a command was stopped for memory: %w", err)
	}
	return nil
}

// Finish implements message.Repository.
func (r *Repository) Finish(ctx context.Context, id string, state message.TaskState, reason string, reply *message.Message) (bool, error) {
	var ended int64
	err := r.write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			"UPDATE tasks SET state = ?, reason = ? WHERE message = ? AND state IN ('pending', 'given')", state, reason, id)
		if err != nil {
			return err
		}
		if ended, err = result.RowsAffected(); err != nil || ended == 0 {
			return err
		}
		if err := closeSteps(ctx, tx, id); err != nil || reply == nil {
			return err
		}
		// A result is of the chat its task's message is in.
		if reply.Chat == "" && chatSide(*reply) != "" {
			if err := tx.QueryRowContext(ctx,
				"SELECT COALESCE((SELECT c.id FROM messages m JOIN chats c ON c.id = m.chat WHERE m.id = ? AND c.bot = ?), '')",
				id, chatSide(*reply)).Scan(&reply.Chat); err != nil {
				return err
			}
		}
		if err := insertMessage(ctx, tx, *reply, answered); err != nil {
			return err
		}
		if err := noteLetter(ctx, tx, reply.ID); err != nil {
			return err
		}
		// The turn may have been marked since the task was read.
		_, err = tx.ExecContext(ctx,
			"UPDATE messages SET marks = marks | (SELECT marks FROM tasks WHERE message = ?) WHERE id = ?",
			id, reply.ID)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("end the task: %w", err)
	}
	return ended > 0, nil
}

// Taken implements message.Repository.
func (r *Repository) Taken(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE tasks SET taken = 1 WHERE message = ?", id); err != nil {
		return fmt.Errorf("record the taken task: %w", err)
	}
	return nil
}

// write runs change in one transaction.
func (r *Repository) write(ctx context.Context, change func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func values(m message.Message) []any {
	return []any{
		m.ID, m.Kind, m.Sender, m.Recipient, m.Group, m.Body, m.RepliedTo, m.SentAt.UnixMilli(),
		m.State, m.Chain, m.Depth, m.Result, m.Automation, m.Standing, m.Own, m.ForOrganization,
		m.Outside, m.OutsideCut, m.Card, m.CardNote, m.ByItself, m.Marks, m.Wake, m.StatusOnly,
		wokeText(m.Woke), m.Pressed, m.Here, m.Beginner.Kind, m.Beginner.ID, m.AboutWorker,
	}
}

// scan reads the columns of one message, and then more.
func scan(row interface{ Scan(...any) error }, m *message.Message, more ...any) error {
	var sentAt int64
	var woke string
	into := append([]any{
		&m.ID, &m.Kind, &m.Sender, &m.Recipient, &m.Group, &m.Body, &m.RepliedTo, &sentAt,
		&m.State, &m.Chain, &m.Depth, &m.Result, &m.Automation, &m.Standing, &m.Own, &m.ForOrganization,
		&m.Outside, &m.OutsideCut, &m.Card, &m.CardNote, &m.ByItself, &m.Wake, &m.StatusOnly, &woke, &m.Pressed, &m.Here,
		&m.Beginner.Kind, &m.Beginner.ID, &m.AboutWorker, &m.Chat, &m.Marks, &m.Writers, &m.OfGiven,
	}, more...)
	if err := row.Scan(into...); err != nil {
		return err
	}
	m.SentAt = time.UnixMilli(sentAt).UTC()
	if woke != "" {
		if err := json.Unmarshal([]byte(woke), &m.Woke); err != nil {
			return fmt.Errorf("read what a wake was for: %w", err)
		}
	}
	return nil
}

// wokeText is w as its column keeps it, empty for none.
func wokeText(w *message.Woke) string {
	if w == nil {
		return ""
	}
	// Numbers and strings always marshal.
	text, _ := json.Marshal(w)
	return string(text)
}
