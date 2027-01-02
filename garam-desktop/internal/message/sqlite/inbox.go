package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// Message implements message.Repository.
func (r *Repository) Message(ctx context.Context, id string) (message.Message, error) {
	var m message.Message
	err := scan(r.db.QueryRowContext(ctx, "SELECT "+columns+" FROM messages m WHERE m.id = ?", id), &m)
	if errors.Is(err, sql.ErrNoRows) {
		return message.Message{}, message.ErrUnknown
	}
	if err != nil {
		return message.Message{}, errorx.Wrap(err, "read the message")
	}
	return m, nil
}

// Received implements message.Repository, and with MailsSince the
// history permission reads.
func (r *Repository) Received(ctx context.Context, recipient, id string) (string, bool, error) {
	var sender string
	var replied bool
	err := r.db.QueryRowContext(ctx,
		"SELECT m.sender, EXISTS (SELECT 1 FROM messages a WHERE a.replied_to = m.id AND a.sender = m.recipient "+
			"AND a.recipient = m.sender AND a.state = 'sent' AND a.result = 0) "+
			"FROM messages m WHERE m.id = ? AND m.recipient = ? AND m.state = 'sent'", id, recipient).
		Scan(&sender, &replied)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, errorx.Wrap(err, "read the received message")
	}
	return sender, replied, nil
}

// betweenBots holds for a mail m whose sender and recipient are bots.
const betweenBots = "EXISTS (SELECT 1 FROM participants f, participants g " +
	"WHERE f.id = m.sender AND f.kind = 'bot' AND g.id = m.recipient AND g.kind = 'bot')"

// MailsSince counts the mails sender has sent after since, the held and
// the refused ones too, so that neither piles up past the limit, and
// what it sent others in tasks. A letter between bots is not among them.
func (r *Repository) MailsSince(ctx context.Context, sender string, since time.Time) (int, error) {
	return r.count(ctx, "SELECT (SELECT COUNT(*) FROM messages m "+
		"WHERE m.kind = 'mail' AND m.result = 0 AND m.sender = ?1 AND m.sent_at > ?2 AND NOT "+betweenBots+") + "+
		"(SELECT COUNT(*) FROM task_sends WHERE sender = ?1 AND sent_at > ?2)", sender, since.UnixMilli())
}

// LettersSince implements permission.History.
func (r *Repository) LettersSince(ctx context.Context, sender string, since time.Time) (int, error) {
	return r.count(ctx, "SELECT COUNT(*) FROM messages m LEFT JOIN queued_letters q ON q.message = m.id "+
		"WHERE m.kind = 'mail' AND m.result = 0 AND m.sender = ?1 AND "+betweenBots+" "+
		"AND (q.message IS NULL AND m.sent_at > ?2 OR q.released_at > ?2)", sender, since.UnixMilli())
}

// Queued implements message.Repository.
func (r *Repository) Queued(ctx context.Context) (all []message.Message, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+columns+" FROM messages m "+
		"JOIN queued_letters q ON q.message = m.id WHERE m.state = 'held' AND q.released_at IS NULL ORDER BY m.seq")
	if err != nil {
		return nil, errorx.Wrap(err, "list the letters that wait")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var m message.Message
		if err := scan(rows, &m); err != nil {
			return nil, errorx.Wrap(err, "list the letters that wait")
		}
		all = append(all, m)
	}
	return all, rows.Err()
}

// Queues implements message.Repository.
func (r *Repository) Queues(ctx context.Context, sender string) (bool, error) {
	n, err := r.count(ctx, "SELECT COUNT(*) FROM queued_letters q JOIN messages m ON m.id = q.message "+
		"WHERE q.released_at IS NULL AND m.state = 'held' AND m.sender = ?", sender)
	if err != nil {
		return false, errorx.Wrap(err, "read whether a letter waits")
	}
	return n > 0, nil
}

// DropQueued implements message.Repository.
func (r *Repository) DropQueued(ctx context.Context, id string, at time.Time) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"UPDATE messages SET state = 'refused' WHERE id = ? AND state = 'held'", id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			"UPDATE queued_letters SET released_at = ?, dropped = 1 WHERE message = ?", at.UnixMilli(), id)
		return err
	})
	if err != nil {
		return errorx.Wrap(err, "drop the letter that waited")
	}
	return nil
}

// SendQueued implements message.Repository.
func (r *Repository) SendQueued(ctx context.Context, id string, at time.Time) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE messages SET state = 'sent' WHERE id = ? AND state = 'held'", id); err != nil {
			return err
		}
		if err := noteLetter(ctx, tx, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE queued_letters SET released_at = ? WHERE message = ?", at.UnixMilli(), id)
		return err
	})
	if err != nil {
		return errorx.Wrap(err, "send the letter that waited")
	}
	return nil
}

// Unqueue implements message.Repository.
func (r *Repository) Unqueue(ctx context.Context, id string, at time.Time) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE queued_letters SET released_at = ? WHERE message = ?",
		at.UnixMilli(), id); err != nil {
		return errorx.Wrap(err, "stop a letter's waiting")
	}
	return nil
}

// AddTaskSend implements message.Repository.
func (r *Repository) AddTaskSend(ctx context.Context, bot string, at time.Time) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO task_sends (sender, sent_at) VALUES (?, ?)", bot, at.UnixMilli())
	if err != nil {
		return errorx.Wrap(err, "count what was sent in a task")
	}
	return nil
}

// Inbox implements message.Repository.
func (r *Repository) Inbox(ctx context.Context, recipient string) (all []message.Mail, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+columns+", m.read, COALESCE(l.task, '') FROM messages m "+
		"LEFT JOIN turn_letters l ON l.message = m.id "+
		"WHERE m.kind = 'mail' AND m.state = 'sent' AND m.recipient = ? ORDER BY m.seq", recipient)
	if err != nil {
		return nil, errorx.Wrap(err, "read the inbox")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var mail message.Mail
		if err := scan(rows, &mail.Message, &mail.Read, &mail.Turn); err != nil {
			return nil, errorx.Wrap(err, "read the inbox")
		}
		all = append(all, mail)
	}
	return all, rows.Err()
}

// Exchanged implements message.Repository.
func (r *Repository) Exchanged(ctx context.Context, participant string) (all []message.Mail, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+columns+", CASE WHEN m.recipient = ? THEN m.read ELSE 1 END "+
		"FROM messages m WHERE m.kind = 'mail' AND m.state = 'sent' AND (m.recipient = ? OR m.sender = ?) "+
		"ORDER BY m.seq", participant, participant, participant)
	if err != nil {
		return nil, errorx.Wrap(err, "read the mail exchanged")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var mail message.Mail
		if err := scan(rows, &mail.Message, &mail.Read); err != nil {
			return nil, errorx.Wrap(err, "read the mail exchanged")
		}
		all = append(all, mail)
	}
	return all, rows.Err()
}

// Unread implements message.Repository.
func (r *Repository) Unread(ctx context.Context, recipient string) (int, error) {
	return r.count(ctx, "SELECT COUNT(*) FROM messages "+
		"WHERE kind = 'mail' AND state = 'sent' AND read = 0 AND recipient = ?", recipient)
}

// Read implements message.Repository.
func (r *Repository) Read(ctx context.Context, recipient, id string) (bool, error) {
	return r.changed(ctx, "UPDATE messages SET read = 1 "+
		"WHERE id = ? AND recipient = ? AND kind = 'mail' AND state = 'sent'", id, recipient)
}

// Held implements message.Repository.
func (r *Repository) Held(ctx context.Context) (all []message.Message, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+" FROM messages m WHERE m.state = 'held' AND NOT EXISTS "+
			"(SELECT 1 FROM queued_letters q WHERE q.message = m.id AND q.released_at IS NULL) ORDER BY m.seq")
	if err != nil {
		return nil, errorx.Wrap(err, "list the held messages")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var m message.Message
		if err := scan(rows, &m); err != nil {
			return nil, errorx.Wrap(err, "list the held messages")
		}
		all = append(all, m)
	}
	return all, rows.Err()
}

// Release implements message.Repository.
func (r *Repository) Release(ctx context.Context, id string) (bool, error) {
	released := false
	err := r.write(ctx, func(tx *sql.Tx) (err error) {
		released, err = ReleaseIn(ctx, tx, id, 0)
		return err
	})
	if err != nil {
		return false, errorx.Wrap(err, "send the held message")
	}
	return released, nil
}

// ReleaseIn sends the held message id in tx, with marks besides its own,
// noting that it may wake its recipient, and reports false where it is
// not held. An answer to a card sends it in one transaction with the
// answer.
func ReleaseIn(ctx context.Context, tx *sql.Tx, id string, marks message.Marks) (bool, error) {
	result, err := tx.ExecContext(ctx, "UPDATE messages SET state = 'sent', marks = marks | ? WHERE id = ? AND state = 'held'", marks, id)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	return true, noteLetter(ctx, tx, id)
}

// Refuse implements message.Repository.
func (r *Repository) Refuse(ctx context.Context, id string) (bool, error) {
	return r.changed(ctx, "UPDATE messages SET state = 'refused' WHERE id = ? AND state = 'held'", id)
}

// RefusedMail implements permission.History.
func (r *Repository) RefusedMail(ctx context.Context, sender, recipient string) (bool, error) {
	n, err := r.count(ctx,
		"SELECT COUNT(*) FROM messages WHERE kind = 'mail' AND state = 'refused' AND sender = ? AND recipient = ? "+
			"AND id NOT IN (SELECT message FROM queued_letters WHERE dropped = 1)",
		sender, recipient)
	if err != nil {
		return false, errorx.Wrap(err, "read what was refused")
	}
	return n > 0, nil
}

// BegunOutside implements message.Repository.
func (r *Repository) BegunOutside(ctx context.Context, chain string) (bool, error) {
	n, err := r.count(ctx, "SELECT COUNT(*) FROM messages m LEFT JOIN tasks t ON t.message = m.id "+
		"WHERE m.chain = ? AND ("+messageMarks+" | COALESCE(t.marks, 0)) & ? <> 0",
		chain, message.MarkOutside)
	if err != nil {
		return false, errorx.Wrap(err, "read where the chain began")
	}
	return n > 0, nil
}

// Running implements message.Repository.
func (r *Repository) Running(ctx context.Context, bot string) (message.Task, bool, error) {
	all, err := r.tasks(ctx, "t.bot = ? AND "+head, bot)
	if err != nil || len(all) == 0 {
		return message.Task{}, false, err
	}
	return all[0], true, nil
}

// AllRunning implements message.Repository.
func (r *Repository) AllRunning(ctx context.Context, bot string) ([]message.Task, error) {
	return r.tasks(ctx, "t.bot = ? AND (t.state = 'given' OR "+head+")", bot)
}

// Unended implements message.Repository.
func (r *Repository) Unended(ctx context.Context, automation string) (bool, error) {
	n, err := r.count(ctx,
		"SELECT COUNT(*) FROM tasks t JOIN messages m ON m.id = t.message "+
			"WHERE m.automation = ? AND t.state IN ('pending', 'given')", automation)
	return n > 0, err
}

// GivenTasks implements message.Repository.
func (r *Repository) GivenTasks(ctx context.Context) (int, error) {
	return r.count(ctx, "SELECT COUNT(*) FROM tasks WHERE state = 'given'")
}

// Wakes implements message.Repository. The wakes by workers are counted
// apart (WorkerWakes).
func (r *Repository) Wakes(ctx context.Context, chain string) (int, error) {
	return r.count(ctx,
		"SELECT COUNT(*) FROM tasks t JOIN messages m ON m.id = t.message WHERE m.chain = ? "+
			"AND m.id NOT IN (SELECT wake FROM worker_wakes)", chain)
}

func (r *Repository) count(ctx context.Context, query string, args ...any) (int, error) {
	var n int
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		return 0, errorx.Wrap(err, "count the messages")
	}
	return n, nil
}

// changed runs query and reports whether it changed a row.
func (r *Repository) changed(ctx context.Context, query string, args ...any) (bool, error) {
	result, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, errorx.Wrap(err, "change the message")
	}
	n, err := result.RowsAffected()
	return n > 0, err
}
