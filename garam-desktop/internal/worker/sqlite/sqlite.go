// Package sqlite keeps the workers in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the worker.Repository over the hub's database.
type Repository struct{ db *sql.DB }

var _ worker.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository { return &Repository{db: db} }

const (
	// asStarted are the columns a new worker is kept with, and columns
	// those it is read by.
	asStarted = "id, bot, chat, side_bot, name, work, model, state, why, why_until, since, marks, " +
		"started_by, beginner_kind, beginner, held_any, isolation, created_at, spoken_at, split_from, kept_bytes, lead_identity"
	columns = asStarted + ", kept_unknown, files_seen_at, removing, idle_from, dismissal_untold"
)

const turnColumns = "place, id, worker, words, state, queued_at, began_at, ended_at, result, failed, told, ran"

// queryer is a database or a transaction of it.
type queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type scanner interface{ Scan(dest ...any) error }

func nanos(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}

func instant(n int64) time.Time {
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n).UTC()
}

// in runs do in one transaction, kept where do answers no error.
func (r *Repository) in(ctx context.Context, what string, do func(tx *sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, what)
	}
	defer func() { _ = tx.Rollback() }()
	if err := do(tx); err != nil {
		return errorx.Wrap(err, what)
	}
	if err := tx.Commit(); err != nil {
		return errorx.Wrap(err, what)
	}
	return nil
}

// list answers every row of query as read reads it.
func list[T any](ctx context.Context, q queryer, read func(scanner) (T, error), query string, args ...any) (all []T, err error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		one, err := read(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, one)
	}
	return all, rows.Err()
}

func scanWorker(s scanner) (worker.Worker, error) {
	var (
		w                             worker.Worker
		until, since, created, spoken int64
		seen, idle                    int64
		kept                          sql.NullInt64
	)
	err := s.Scan(&w.ID, &w.Bot, &w.Chat, &w.SideBot, &w.Name, &w.Work, &w.Model, &w.State, &w.Why, &until, &since, &w.Marks,
		&w.StartedBy, &w.Beginner.Kind, &w.Beginner.ID, &w.HeldAny, &w.Isolation, &created, &spoken, &w.SplitFrom, &kept,
		&w.LeadIdentity, &w.Unread, &seen, &w.Removing, &idle, &w.Untold)
	if err != nil {
		return worker.Worker{}, err
	}
	w.Until, w.Since, w.Created, w.Spoken = instant(until), instant(since), instant(created), instant(spoken)
	w.FilesSeen, w.IdleFrom = instant(seen), instant(idle)
	if kept.Valid {
		w.Kept = &kept.Int64
	}
	return w, nil
}

// handed fills in what w was given and its clones.
func handed(ctx context.Context, q queryer, w *worker.Worker) error {
	var err error
	w.Given, err = list(ctx, q, func(s scanner) (i worker.Item, err error) {
		return i, s.Scan(&i.Kind, &i.ID, &i.Name)
	}, "SELECT kind, item, name FROM worker_given WHERE worker = ? ORDER BY kind, item", w.ID)
	if err != nil {
		return err
	}
	w.Clones, err = list(ctx, q, func(s scanner) (c worker.Clone, err error) {
		return c, s.Scan(&c.Folder, &c.Name, &c.Branch, &c.Base, &c.Taken)
	}, "SELECT folder, name, branch, base, taken FROM worker_clones WHERE worker = ? ORDER BY name", w.ID)
	return err
}

func load(ctx context.Context, q queryer, id string) (worker.Worker, error) {
	w, err := scanWorker(q.QueryRowContext(ctx, "SELECT "+columns+" FROM workers WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return worker.Worker{}, worker.ErrUnknown
	}
	if err != nil {
		return worker.Worker{}, err
	}
	return w, handed(ctx, q, &w)
}

// Create implements worker.Repository.
func (r *Repository) Create(ctx context.Context, w worker.Worker, first worker.Turn) error {
	if err := w.Check(); err != nil {
		return err
	}
	if first.ID == "" || first.Worker != w.ID || first.Words == "" {
		return errorx.Wrap(worker.ErrInvalid, "a worker starts with a turn of its own")
	}
	return r.in(ctx, "keep a new worker", func(tx *sql.Tx) error {
		var taken bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM workers WHERE bot = ? AND chat = ? AND name = ? AND state != ?)",
			w.Bot, w.Chat, w.Name, worker.StateDismissed).Scan(&taken)
		if err != nil {
			return err
		}
		if taken {
			return worker.ErrNameTaken
		}
		why := worker.WhyRoom
		if w.Uncopied() {
			why = worker.WhyCopying
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO workers ("+asStarted+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?)",
			w.ID, w.Bot, w.Chat, w.SideBot, w.Name, w.Work, w.Model, worker.StateWaiting, why, 0, nanos(w.Created), w.Marks,
			w.StartedBy, w.Beginner.Kind, w.Beginner.ID, len(w.Given) > 0, w.Isolation, nanos(w.Created), nanos(w.Created),
			w.SplitFrom, w.LeadIdentity)
		if err != nil {
			return err
		}
		if w.Uncopied() {
			if _, err := tx.ExecContext(ctx, "INSERT INTO worker_making (side_bot) VALUES (?)", w.SideBot); err != nil {
				return err
			}
		}
		for _, i := range w.Given {
			if _, err := tx.ExecContext(ctx, "INSERT INTO worker_given (worker, kind, item, name) VALUES (?, ?, ?, ?)",
				w.ID, i.Kind, i.ID, i.Name); err != nil {
				return err
			}
		}
		for _, c := range w.Clones {
			if err := keepClone(ctx, tx, w.ID, c); err != nil {
				return err
			}
		}
		return queue(ctx, tx, first)
	})
}

// Worker implements worker.Repository.
func (r *Repository) Worker(ctx context.Context, id string) (w worker.Worker, err error) {
	err = r.in(ctx, "read a worker", func(tx *sql.Tx) error {
		w, err = load(ctx, tx, id)
		return err
	})
	return w, err
}

// BySideBot implements worker.Repository.
func (r *Repository) BySideBot(ctx context.Context, name string) (w worker.Worker, found bool, err error) {
	err = r.in(ctx, "read a side Bot's worker", func(tx *sql.Tx) error {
		var id string
		err := tx.QueryRowContext(ctx, "SELECT id FROM workers WHERE side_bot = ?", name).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		w, err = load(ctx, tx, id)
		found = err == nil
		return err
	})
	return w, found, err
}

// Workers implements worker.Repository.
func (r *Repository) Workers(ctx context.Context, bot string) (all []worker.Worker, err error) {
	err = r.in(ctx, "list the workers", func(tx *sql.Tx) error {
		all, err = list(ctx, tx, scanWorker, "SELECT "+columns+" FROM workers WHERE ? = '' OR bot = ? ORDER BY created_at, id", bot, bot)
		if err != nil {
			return err
		}
		for i := range all {
			if err := handed(ctx, tx, &all[i]); err != nil {
				return err
			}
		}
		return nil
	})
	return all, err
}

// apply keeps what e does to the worker id, and nothing else writes a
// state.
func apply(ctx context.Context, tx *sql.Tx, id string, e worker.Event, at time.Time) error {
	w, err := load(ctx, tx, id)
	if err != nil {
		return err
	}
	to, err := worker.Next(w.Status, e, at)
	if err != nil {
		return errorx.Wrap(err, string(e.Kind)+" of a worker that is "+string(w.State))
	}
	if _, err := tx.ExecContext(ctx, "UPDATE workers SET state = ?, why = ?, why_until = ?, since = ? WHERE id = ?",
		to.State, to.Why, nanos(to.Until), nanos(to.Since), id); err != nil {
		return err
	}
	if e.Kind != worker.EventStopped && e.Kind != worker.EventDismissed {
		return nil
	}
	// The lead is told that the worker was stopped, and of no turn.
	_, err = tx.ExecContext(ctx, "UPDATE worker_turns SET state = CASE state WHEN ? THEN ? ELSE ? END, told = 1, ended_at = ? "+
		"WHERE worker = ? AND state IN (?, ?)",
		worker.TurnQueued, worker.TurnDropped, worker.TurnEnded, nanos(at), id, worker.TurnQueued, worker.TurnGiven)
	return err
}

// change runs do and answers the worker as it left it.
func (r *Repository) change(ctx context.Context, what string, do func(tx *sql.Tx) (id string, err error)) (w worker.Worker, err error) {
	err = r.in(ctx, what, func(tx *sql.Tx) error {
		id, err := do(tx)
		if err != nil {
			return err
		}
		w, err = load(ctx, tx, id)
		return err
	})
	return w, err
}

// Apply implements worker.Repository.
func (r *Repository) Apply(ctx context.Context, id string, e worker.Event, at time.Time) (worker.Worker, error) {
	return r.change(ctx, "change a worker's state", func(tx *sql.Tx) (string, error) {
		if err := apply(ctx, tx, id, e, at); err != nil {
			return id, err
		}
		if e.Kind != worker.EventDismissed {
			return id, nil
		}
		// A dismissed worker's folder stands until SetKept says it is
		// gone, whatever ends the app in between.
		_, err := tx.ExecContext(ctx, "UPDATE workers SET kept_bytes = 0, kept_unknown = 1, dismissal_untold = ? WHERE id = ?",
			e.Why == worker.WhyIdle, id)
		return id, err
	})
}

// one runs an update of a single row, and answers missing where there is
// none.
func one(ctx context.Context, q queryer, missing error, query string, args ...any) error {
	result, err := q.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return missing
	}
	return nil
}

// Mark implements worker.Repository.
func (r *Repository) Mark(ctx context.Context, id string, marks message.Marks) error {
	if err := one(ctx, r.db, worker.ErrUnknown, "UPDATE workers SET marks = marks | ? WHERE id = ?", marks, id); err != nil {
		return errorx.Wrap(err, "mark a worker")
	}
	return nil
}

// SetKept implements worker.Repository.
func (r *Repository) SetKept(ctx context.Context, id string, bytes *int64) error {
	if err := one(ctx, r.db, worker.ErrUnknown, "UPDATE workers SET kept_bytes = ?, kept_unknown = 0 WHERE id = ?",
		bytes, id); err != nil {
		return errorx.Wrap(err, "keep the size of a worker's files")
	}
	return nil
}

// set runs an update of the worker id.
func (r *Repository) set(ctx context.Context, what, query string, args ...any) error {
	if err := one(ctx, r.db, worker.ErrUnknown, query, args...); err != nil {
		return errorx.Wrap(err, what)
	}
	return nil
}

// SawFiles implements worker.Repository.
func (r *Repository) SawFiles(ctx context.Context, id string, at time.Time) error {
	return r.set(ctx, "keep when a worker's files were found",
		"UPDATE workers SET files_seen_at = CASE files_seen_at WHEN 0 THEN ? ELSE files_seen_at END WHERE id = ?",
		nanos(at), id)
}

// SetRemoving implements worker.Repository.
func (r *Repository) SetRemoving(ctx context.Context, id string, removing bool) error {
	return r.set(ctx, "keep that a worker's folder is being removed", "UPDATE workers SET removing = ? WHERE id = ?", removing, id)
}

// Rest implements worker.Repository.
func (r *Repository) Rest(ctx context.Context, id string, at time.Time) error {
	return r.set(ctx, "keep that a worker is held", "UPDATE workers SET idle_from = ? WHERE id = ?", nanos(at), id)
}

// ToldDismissed implements worker.Repository.
func (r *Repository) ToldDismissed(ctx context.Context, id string) error {
	return r.set(ctx, "keep that a chat was told of a dismissal", "UPDATE workers SET dismissal_untold = 0 WHERE id = ?", id)
}

// Copied implements worker.Repository.
func (r *Repository) Copied(ctx context.Context, sideBot string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM worker_making WHERE side_bot = ?", sideBot)
	return errorx.Wrap(err, "keep that a worker's copies are no longer owed")
}

// Uncopied implements worker.Repository.
func (r *Repository) Uncopied(ctx context.Context) ([]string, error) {
	all, err := list(ctx, r.db, func(s scanner) (name string, err error) { return name, s.Scan(&name) },
		"SELECT side_bot FROM worker_making ORDER BY side_bot")
	return all, errorx.Wrap(err, "list the side Bots that are owed copies")
}

// Leaving implements worker.Repository.
func (r *Repository) Leaving(ctx context.Context, bot string) error {
	_, err := r.db.ExecContext(ctx, "INSERT OR IGNORE INTO worker_leaving (bot) VALUES (?)", bot)
	return errorx.Wrap(err, "keep that a lead is being deleted")
}

// Departing implements worker.Repository.
func (r *Repository) Departing(ctx context.Context) ([]string, error) {
	all, err := list(ctx, r.db, func(s scanner) (bot string, err error) { return bot, s.Scan(&bot) },
		"SELECT bot FROM worker_leaving ORDER BY bot")
	return all, errorx.Wrap(err, "list the leads being deleted")
}

// Stayed implements worker.Repository.
func (r *Repository) Stayed(ctx context.Context, bot string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM worker_leaving WHERE bot = ?", bot)
	return errorx.Wrap(err, "keep that a lead was not deleted")
}

// Leads implements worker.Repository.
func (r *Repository) Leads(ctx context.Context) ([]worker.LeadRecord, error) {
	all, err := list(ctx, r.db, func(s scanner) (l worker.LeadRecord, err error) { return l, s.Scan(&l.Bot, &l.Identity) },
		"SELECT DISTINCT bot, lead_identity FROM workers ORDER BY bot, lead_identity")
	return all, errorx.Wrap(err, "list the leads workers were started for")
}

// ForgetOthers implements worker.Repository. What was to be told a lead
// of the name goes too: it is of the bot before.
func (r *Repository) ForgetOthers(ctx context.Context, bot, identity string) error {
	return r.in(ctx, "remove the workers of a bot made again", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM worker_making WHERE side_bot IN "+
			"(SELECT side_bot FROM workers WHERE bot = ? AND lead_identity NOT IN ('', ?))", bot, identity); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM workers WHERE bot = ? AND lead_identity NOT IN ('', ?)", bot, identity); err != nil {
			return err
		}
		for _, q := range []string{
			"DELETE FROM worker_told WHERE bot = ?",
			"DELETE FROM worker_wakes WHERE bot = ?",
			"DELETE FROM worker_leaving WHERE bot = ?",
		} {
			if _, err := tx.ExecContext(ctx, q, bot); err != nil {
				return err
			}
		}
		return nil
	})
}

// Forget implements worker.Repository. What hangs off a worker goes with
// its row.
func (r *Repository) Forget(ctx context.Context, bot string) (err error) {
	defer func() { err = errorx.Wrap(err, "remove a deleted lead's workers") }()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		"DELETE FROM worker_making WHERE side_bot IN (SELECT side_bot FROM workers WHERE bot = ?)",
		"DELETE FROM workers WHERE bot = ?",
		"DELETE FROM worker_told WHERE bot = ?",
		"DELETE FROM worker_wakes WHERE bot = ?",
		"DELETE FROM worker_leaving WHERE bot = ?",
	} {
		if _, err := tx.ExecContext(ctx, q, bot); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func keepClone(ctx context.Context, q queryer, id string, c worker.Clone) error {
	_, err := q.ExecContext(ctx, "INSERT INTO worker_clones (worker, folder, name, branch, base, taken) VALUES (?, ?, ?, ?, ?, ?) "+
		"ON CONFLICT (worker, name) DO UPDATE SET folder = excluded.folder, branch = excluded.branch, "+
		"base = excluded.base, taken = excluded.taken", id, c.Folder, c.Name, c.Branch, c.Base, c.Taken)
	return err
}

// KeepClone implements worker.Repository.
func (r *Repository) KeepClone(ctx context.Context, id string, c worker.Clone) error {
	if err := keepClone(ctx, r.db, id, c); err != nil {
		return errorx.Wrap(err, "keep a worker's clone")
	}
	return nil
}

func queue(ctx context.Context, tx *sql.Tx, t worker.Turn) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO worker_turns (id, worker, words, state, queued_at) VALUES (?, ?, ?, ?, ?)",
		t.ID, t.Worker, t.Words, worker.TurnQueued, nanos(t.Queued))
	return err
}

// QueueTurn implements worker.Repository.
func (r *Repository) QueueTurn(ctx context.Context, t worker.Turn) (worker.Worker, error) {
	if t.ID == "" || t.Words == "" {
		return worker.Worker{}, errorx.Wrap(worker.ErrInvalid, "a turn has an ID and words")
	}
	return r.change(ctx, "queue a worker's turn", func(tx *sql.Tx) (string, error) {
		if err := apply(ctx, tx, t.Worker, worker.Event{Kind: worker.EventQueued}, t.Queued); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE worker_questions SET answer = ?, answered_at = ? WHERE worker = ? AND answered_at = 0 "+
			"AND turn NOT IN (SELECT id FROM worker_turns WHERE worker = ? AND state IN (?, ?))",
			t.Words, nanos(t.Queued), t.Worker, t.Worker, worker.TurnQueued, worker.TurnGiven); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE workers SET spoken_at = ? WHERE id = ?", nanos(t.Queued), t.Worker); err != nil {
			return "", err
		}
		return t.Worker, queue(ctx, tx, t)
	})
}

// turnOf answers the worker of the turn where the turn is in state.
func turnOf(ctx context.Context, tx *sql.Tx, turn string, state worker.TurnState) (string, error) {
	var (
		id string
		is worker.TurnState
	)
	err := tx.QueryRowContext(ctx, "SELECT worker, state FROM worker_turns WHERE id = ?", turn).Scan(&id, &is)
	if errors.Is(err, sql.ErrNoRows) {
		return "", worker.ErrUnknown
	}
	if err != nil {
		return "", err
	}
	if is != state {
		return "", errorx.Wrap(worker.ErrState, "the turn is "+string(is))
	}
	return id, nil
}

// BeginTurn implements worker.Repository.
func (r *Repository) BeginTurn(ctx context.Context, turn string, at time.Time) (worker.Worker, error) {
	return r.change(ctx, "begin a worker's turn", func(tx *sql.Tx) (string, error) {
		id, err := turnOf(ctx, tx, turn, worker.TurnQueued)
		if err != nil {
			return "", err
		}
		var given bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM worker_turns WHERE worker = ? AND state = ?)",
			id, worker.TurnGiven).Scan(&given); err != nil {
			return "", err
		}
		if given {
			return "", errorx.Wrap(worker.ErrState, "the worker has a turn given")
		}
		if err := apply(ctx, tx, id, worker.Event{Kind: worker.EventBegan}, at); err != nil {
			return "", err
		}
		_, err = tx.ExecContext(ctx, "UPDATE worker_turns SET state = ?, began_at = ? WHERE id = ?", worker.TurnGiven, nanos(at), turn)
		return id, err
	})
}

// FailTurn implements worker.Repository.
func (r *Repository) FailTurn(ctx context.Context, turn string, why worker.Why, at time.Time) (worker.Worker, error) {
	return r.change(ctx, "fail a worker's turn", func(tx *sql.Tx) (string, error) {
		id, err := turnOf(ctx, tx, turn, worker.TurnQueued)
		if err != nil {
			return "", err
		}
		if err := apply(ctx, tx, id, worker.Event{Kind: worker.EventFailed, Why: why}, at); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE worker_turns SET state = ?, ended_at = ?, failed = ? WHERE id = ?",
			worker.TurnEnded, nanos(at), why, turn); err != nil {
			return "", err
		}
		_, err = tx.ExecContext(ctx, "UPDATE worker_turns SET state = ?, ended_at = ? WHERE worker = ? AND state = ?",
			worker.TurnDropped, nanos(at), id, worker.TurnQueued)
		return id, err
	})
}

// EndTurn implements worker.Repository.
func (r *Repository) EndTurn(ctx context.Context, turn, result string, failed worker.Why, at time.Time) (worker.Worker, error) {
	return r.change(ctx, "end a worker's turn", func(tx *sql.Tx) (string, error) {
		id, err := turnOf(ctx, tx, turn, worker.TurnGiven)
		if err != nil {
			return "", err
		}
		var asked, queued bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM worker_questions WHERE turn = ? AND answered_at = 0), "+
			"EXISTS (SELECT 1 FROM worker_turns WHERE worker = ? AND state = ?)",
			turn, id, worker.TurnQueued).Scan(&asked, &queued); err != nil {
			return "", err
		}
		if err := apply(ctx, tx, id, worker.Ending(failed, asked), at); err != nil {
			return "", err
		}
		if queued {
			if err := apply(ctx, tx, id, worker.Event{Kind: worker.EventQueued}, at); err != nil {
				return "", err
			}
		}
		_, err = tx.ExecContext(ctx, "UPDATE worker_turns SET state = ?, ended_at = ?, result = ?, failed = ? WHERE id = ?",
			worker.TurnEnded, nanos(at), result, failed, turn)
		return id, err
	})
}

// RequeueTurn implements worker.Repository.
func (r *Repository) RequeueTurn(ctx context.Context, turn string, held worker.Event, at time.Time) (worker.Worker, error) {
	if held.Kind != worker.EventHeld {
		return worker.Worker{}, errorx.Wrap(worker.ErrInvalid, "a turn is taken back by what holds it")
	}
	return r.change(ctx, "take a worker's turn back", func(tx *sql.Tx) (string, error) {
		id, err := turnOf(ctx, tx, turn, worker.TurnGiven)
		if err != nil {
			return "", err
		}
		if err := apply(ctx, tx, id, held, at); err != nil {
			return "", err
		}
		_, err = tx.ExecContext(ctx, "UPDATE worker_turns SET state = ?, ran = ran + MAX(? - began_at, 1), began_at = 0 WHERE id = ?",
			worker.TurnQueued, nanos(at), turn)
		return id, err
	})
}

func scanTurn(s scanner) (worker.Turn, error) {
	var (
		t                    worker.Turn
		queued, began, ended int64
	)
	if err := s.Scan(&t.Place, &t.ID, &t.Worker, &t.Words, &t.State, &queued, &began, &ended, &t.Result, &t.Failed, &t.Told, &t.Ran); err != nil {
		return worker.Turn{}, err
	}
	t.Queued, t.Began, t.Ended = instant(queued), instant(began), instant(ended)
	return t, nil
}

// Turn implements worker.Repository.
func (r *Repository) Turn(ctx context.Context, id string) (worker.Turn, bool, error) {
	t, err := scanTurn(r.db.QueryRowContext(ctx, "SELECT "+turnColumns+" FROM worker_turns WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return worker.Turn{}, false, nil
	}
	if err != nil {
		return worker.Turn{}, false, errorx.Wrap(err, "read a worker's turn")
	}
	return t, true, nil
}

// Turns implements worker.Repository.
func (r *Repository) Turns(ctx context.Context, id string) ([]worker.Turn, error) {
	all, err := list(ctx, r.db, scanTurn, "SELECT "+turnColumns+" FROM worker_turns WHERE worker = ? ORDER BY place", id)
	if err != nil {
		return nil, errorx.Wrap(err, "list a worker's turns")
	}
	return all, nil
}

// TurnsIn implements worker.Repository.
func (r *Repository) TurnsIn(ctx context.Context, state worker.TurnState) ([]worker.Turn, error) {
	all, err := list(ctx, r.db, scanTurn, "SELECT "+turnColumns+" FROM worker_turns WHERE state = ? ORDER BY place", state)
	if err != nil {
		return nil, errorx.Wrap(err, "list the workers' turns")
	}
	return all, nil
}

// Untold implements worker.Repository.
func (r *Repository) Untold(ctx context.Context) ([]worker.Turn, error) {
	all, err := list(ctx, r.db, scanTurn, "SELECT "+turnColumns+" FROM worker_turns WHERE state = ? AND told = 0 ORDER BY ended_at, place",
		worker.TurnEnded)
	if err != nil {
		return nil, errorx.Wrap(err, "list the turns no lead was told of")
	}
	return all, nil
}

// Told implements worker.Repository.
func (r *Repository) Told(ctx context.Context, turn string) error {
	if err := one(ctx, r.db, worker.ErrUnknown, "UPDATE worker_turns SET told = 1 WHERE id = ?", turn); err != nil {
		return errorx.Wrap(err, "keep that the lead was told")
	}
	return nil
}

// Ask implements worker.Repository.
func (r *Repository) Ask(ctx context.Context, q worker.Question) error {
	if q.ID == "" || q.Text == "" {
		return errorx.Wrap(worker.ErrInvalid, "a question has an ID and words")
	}
	return r.in(ctx, "keep a worker's question", func(tx *sql.Tx) error {
		id, err := turnOf(ctx, tx, q.Turn, worker.TurnGiven)
		if err != nil {
			return err
		}
		if id != q.Worker {
			return errorx.Wrap(worker.ErrInvalid, "the turn is another worker's")
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO worker_questions (id, worker, turn, question, asked_at) VALUES (?, ?, ?, ?, ?)",
			q.ID, q.Worker, q.Turn, q.Text, nanos(q.Asked))
		return err
	})
}

// Questions implements worker.Repository.
func (r *Repository) Questions(ctx context.Context, id string) ([]worker.Question, error) {
	all, err := list(ctx, r.db, func(s scanner) (worker.Question, error) {
		var (
			q               worker.Question
			asked, answered int64
		)
		err := s.Scan(&q.ID, &q.Worker, &q.Turn, &q.Text, &asked, &q.Answer, &answered)
		q.Asked, q.Answered = instant(asked), instant(answered)
		return q, err
	}, "SELECT id, worker, turn, question, asked_at, answer, answered_at FROM worker_questions WHERE worker = ? ORDER BY asked_at, id", id)
	if err != nil {
		return nil, errorx.Wrap(err, "list a worker's questions")
	}
	return all, nil
}
