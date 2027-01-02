package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// Task implements message.Repository.
func (r *Repository) Task(ctx context.Context, id string) (message.Task, error) {
	all, err := r.tasks(ctx, "t.message = ?", id)
	if err != nil {
		return message.Task{}, err
	}
	if len(all) == 0 {
		return message.Task{}, message.ErrUnknown
	}
	return all[0], nil
}

// NameWork implements message.Repository. The first name a bot gives work
// of a further chat is the chat's too, unless the owner named it.
func (r *Repository) NameWork(ctx context.Context, id, name string, done, total *int) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE tasks SET work_name = ?, work_done = ?, work_total = ? WHERE message = ?",
			name, done, total, id); err != nil {
			return err
		}
		if name == "" {
			return nil
		}
		_, err := tx.ExecContext(ctx,
			"UPDATE chats SET name = substr(?1, 1, ?2), named_by = ?3 WHERE first = 0 AND named_by IN ('', ?4) "+
				"AND id = (SELECT chat FROM messages WHERE id = ?5)",
			name, message.MaxChatName, message.NamedByBot, message.NamedByMessage, id)
		return err
	})
	if err != nil {
		return fmt.Errorf("name the work: %w", err)
	}
	return nil
}

// News implements message.Repository.
func (r *Repository) News(ctx context.Context, id string, at time.Time) error {
	return r.set(ctx, "record the task's news", "UPDATE tasks SET news_at = ? WHERE message = ?", at.UnixMilli(), id)
}

// AskStop implements message.Repository.
func (r *Repository) AskStop(ctx context.Context, id string, asked bool) error {
	return r.set(ctx, "record the stop", "UPDATE tasks SET stop = ?, stop_owed = ? WHERE message = ?", asked, asked, id)
}

// StopSent implements message.Repository.
func (r *Repository) StopSent(ctx context.Context, id string) error {
	return r.set(ctx, "record the sent stop", "UPDATE tasks SET stop_owed = 0 WHERE message = ?", id)
}

// StopsOwed implements message.Repository.
func (r *Repository) StopsOwed(ctx context.Context) ([]message.Task, error) {
	return r.tasks(ctx, "t.stop_owed = 1 AND t.state IN ('pending', 'given')")
}

// Ended implements message.Repository.
func (r *Repository) Ended(ctx context.Context, id string, at time.Time) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		ended, err := tx.ExecContext(ctx, "UPDATE tasks SET ended_at = ? WHERE message = ? AND ended_at IS NULL",
			at.UnixMilli(), id)
		if err != nil {
			return err
		}
		if n, err := ended.RowsAffected(); err != nil || n == 0 {
			return err
		}
		_, err = tx.ExecContext(ctx,
			"UPDATE chats SET turned_at = max(turned_at, ?) WHERE id = (SELECT chat FROM messages WHERE id = ?)",
			at.UnixMilli(), id)
		return err
	})
	if err != nil {
		return fmt.Errorf("record the task's end: %w", err)
	}
	return nil
}

// set runs one statement that keeps something of a task.
func (r *Repository) set(ctx context.Context, what, statement string, args ...any) error {
	if _, err := r.db.ExecContext(ctx, statement, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// Revision implements message.Repository.
func (r *Repository) Revision(ctx context.Context, id string) (revision int64, err error) {
	err = r.db.QueryRowContext(ctx, "SELECT steps_revision FROM tasks WHERE message = ?", id).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, message.ErrUnknown
	}
	if err != nil {
		return 0, fmt.Errorf("read the steps' revision: %w", err)
	}
	return revision, nil
}

// KeepSteps implements message.Repository. A task that is gone, as a
// chat deleted meanwhile takes it, keeps nothing.
func (r *Repository) KeepSteps(ctx context.Context, id string, changes message.StepChanges) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		kept, err := tx.ExecContext(ctx,
			"UPDATE tasks SET steps_revision = ?, steps_total = ? WHERE message = ?", changes.Revision, changes.Total, id)
		if err != nil {
			return err
		}
		if n, err := kept.RowsAffected(); err != nil || n == 0 {
			return err
		}
		for _, step := range changes.Steps {
			if err := keepStep(ctx, tx, id, step); err != nil {
				return err
			}
		}
		// A read that began before the task ended may bring a step the
		// daemon had not yet closed.
		if err := closeSteps(ctx, tx, id); err != nil {
			return err
		}
		return bound(ctx, tx, id)
	})
	if err != nil {
		return fmt.Errorf("keep the work's steps: %w", err)
	}
	return nil
}

func keepStep(ctx context.Context, tx *sql.Tx, id string, step message.Step) error {
	output, bytes := step.Output, len(step.Output)
	if step.OutputCut != nil {
		bytes = step.OutputCut.Bytes
	}
	step.Output = ""
	body, err := json.Marshal(step)
	if err != nil {
		return err
	}
	var ended any
	if step.EndedAt != nil {
		ended = step.EndedAt.UnixMilli()
	}
	_, err = tx.ExecContext(ctx,
		"INSERT INTO work_steps (message, step, started_at, ended_at, body, output, output_bytes) VALUES (?, ?, ?, ?, ?, ?, ?) "+
			"ON CONFLICT (message, step) DO UPDATE SET ended_at = excluded.ended_at, body = excluded.body, "+
			"output = excluded.output, output_bytes = excluded.output_bytes",
		id, step.ID, step.StartedAt.UnixMilli(), ended, string(body), output, bytes)
	return err
}

// closeSteps closes as cancelled, at the task's end, the steps of an
// ended task that had not ended. It changes nothing of a task that has
// not ended.
func closeSteps(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx,
		"UPDATE work_steps SET ended_at = t.ended_at, body = json_set(work_steps.body, '$.state', 'cancelled', "+
			"'$.endedAt', strftime('%Y-%m-%dT%H:%M:%fZ', t.ended_at / 1000.0, 'unixepoch')) "+
			"FROM tasks t WHERE t.message = work_steps.message AND work_steps.message = ? "+
			"AND work_steps.ended_at IS NULL AND t.state IN ('done', 'failed') AND t.ended_at IS NOT NULL",
		id)
	return err
}

// bound holds the kept steps of id to a work's sizes, as the daemon
// does: the hub merges what changed, so it holds more than the daemon
// once the daemon dropped a step.
func bound(ctx context.Context, tx *sql.Tx, id string) error {
	// Oldest first: past the most steps, the oldest ended go, and past
	// the most output, the oldest ended lose theirs.
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM work_steps WHERE message = ?1 AND rowid IN (SELECT rowid FROM work_steps WHERE message = ?1 "+
			"ORDER BY ended_at IS NULL, started_at, rowid "+
			"LIMIT max(0, (SELECT COUNT(*) FROM work_steps WHERE message = ?1) - ?2))",
		id, message.MaxWorkSteps); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx,
		"UPDATE work_steps SET output = '' WHERE message = ?1 AND ended_at IS NOT NULL AND rowid IN ("+
			"SELECT rowid FROM (SELECT rowid, SUM(length(CAST(output AS BLOB))) OVER (ORDER BY ended_at IS NULL DESC, started_at DESC, rowid DESC) AS held "+
			"FROM work_steps WHERE message = ?1) WHERE held > ?2)",
		id, message.MaxWorkOutput)
	return err
}

// Steps implements message.Repository.
func (r *Repository) Steps(ctx context.Context, id string) (all []message.Step, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT body, output, output_bytes FROM work_steps WHERE message = ? ORDER BY started_at, rowid", id)
	if err != nil {
		return nil, fmt.Errorf("read the work's steps: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []message.Step{}
	for rows.Next() {
		var body, output string
		var bytes int
		if err := rows.Scan(&body, &output, &bytes); err != nil {
			return nil, fmt.Errorf("read the work's steps: %w", err)
		}
		var step message.Step
		if err := json.Unmarshal([]byte(body), &step); err != nil {
			return nil, fmt.Errorf("read a step of %s: %w", id, err)
		}
		step.Output = output
		if output == "" && bytes > 0 {
			step.OutputCut = &message.Cut{Bytes: bytes}
		}
		all = append(all, step)
	}
	return all, rows.Err()
}

// DropOutputs implements message.Repository. The write-ahead log holds
// the dropped words until it is emptied.
func (r *Repository) DropOutputs(ctx context.Context, before time.Time) error {
	result, err := r.db.ExecContext(ctx,
		"UPDATE work_steps SET output = '' WHERE output <> '' AND ended_at < ?", before.UnixMilli())
	if err != nil {
		return fmt.Errorf("drop the outputs past their time: %w", err)
	}
	if n, err := result.RowsAffected(); err == nil && n > 0 {
		r.truncateLog(ctx)
	}
	return nil
}

// Works implements message.Repository.
func (r *Repository) Works(ctx context.Context, since time.Time) ([]message.Work, error) {
	return r.works(ctx, "t.state IN ('pending', 'given') OR t.ended_at > ?", since.UnixMilli())
}

// ChatWorks implements message.Repository.
func (r *Repository) ChatWorks(ctx context.Context, id string) ([]message.Work, error) {
	return r.works(ctx, "m.chat = ?1 OR (m.chat IS NULL AND t.bot = ?1)", id)
}

// WorksOf implements message.Repository.
func (r *Repository) WorksOf(ctx context.Context, messages []string) ([]message.Work, error) {
	ids, err := json.Marshal(messages)
	if err != nil {
		return nil, fmt.Errorf("list the works: %w", err)
	}
	return r.works(ctx, "t.message IN (SELECT value FROM json_each(?))", string(ids))
}

// works answers the works where holds, in the order of their messages.
func (r *Repository) works(ctx context.Context, where string, args ...any) (all []message.Work, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT t.message, t.bot, COALESCE(m.chat, ''), t.state, t.stop, t.started_at, t.ended_at, t.news_at, "+
			"t.work_name, t.work_done, t.work_total, t.steps_total "+
			"FROM tasks t JOIN messages m ON m.id = t.message WHERE "+where+" ORDER BY m.seq", args...)
	if err != nil {
		return nil, fmt.Errorf("list the works: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []message.Work{}
	for rows.Next() {
		var w message.Work
		var state message.TaskState
		var stop bool
		var started, ended, news sql.NullInt64
		if err := rows.Scan(&w.Message, &w.Bot, &w.Chat, &state, &stop, &started, &ended, &news,
			&w.Name, &w.Done, &w.Total, &w.Steps); err != nil {
			return nil, fmt.Errorf("list the works: %w", err)
		}
		w.State = workState(state, stop, started.Valid)
		w.StartedAt, w.EndedAt, w.NewsAt = moment(started), moment(ended), moment(news)
		all = append(all, w)
	}
	return all, rows.Err()
}

// workState is how the work of a task stands. A given task whose bot
// has not begun waits as one the hub holds does.
func workState(state message.TaskState, stop, started bool) message.WorkState {
	switch {
	case state == message.TaskFailed:
		return message.WorkFailed
	case state == message.TaskDone && stop:
		return message.WorkStopped
	case state == message.TaskDone:
		return message.WorkDone
	case stop:
		return message.WorkStopping
	case state == message.TaskGiven && started:
		return message.WorkRunning
	}
	return message.WorkWaiting
}

// moment is the time kept as at, none for none.
func moment(at sql.NullInt64) *time.Time {
	if !at.Valid {
		return nil
	}
	t := time.UnixMilli(at.Int64).UTC()
	return &t
}

// KeepCall implements message.Repository.
func (r *Repository) KeepCall(ctx context.Context, task, call string) error {
	return r.set(ctx, "keep the call",
		"INSERT OR IGNORE INTO chat_calls (call, chat) SELECT ?1, chat FROM messages WHERE id = ?2 AND chat IS NOT NULL",
		call, task)
}

// CallChat implements message.Repository.
func (r *Repository) CallChat(ctx context.Context, bot string, calls []string) (string, error) {
	ids, err := json.Marshal(calls)
	if err != nil {
		return "", fmt.Errorf("find the chat of the calls: %w", err)
	}
	var chat string
	err = r.db.QueryRowContext(ctx,
		"SELECT c.id FROM chat_calls a JOIN chats c ON c.id = a.chat "+
			"WHERE c.bot = ? AND a.call IN (SELECT value FROM json_each(?)) LIMIT 1", bot, string(ids)).Scan(&chat)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find the chat of the calls: %w", err)
	}
	return chat, nil
}
