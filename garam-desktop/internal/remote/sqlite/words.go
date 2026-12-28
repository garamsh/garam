package sqlite

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// SetWeb implements remote.Repository.
func (r *Repository) SetWeb(ctx context.Context, on bool) error {
	return errorx.Wrap(r.use(ctx, "web = ?", flag(on)), "keep whether browsers are served")
}

// Agreed implements remote.Repository.
func (r *Repository) Agreed(ctx context.Context, now int64) error {
	return errorx.Wrap(r.use(ctx, "agreed_at = max(agreed_at, ?)", now), "keep that the clocks agree")
}

// StopBy implements remote.Repository.
func (r *Repository) StopBy(ctx context.Context, by format.Hash) error {
	_, err := r.db.ExecContext(ctx, "UPDATE remote_use SET stopped = ?, stopped_by = ? WHERE id = 1 AND stopped = ''", remote.StoppedEntry, by[:])
	return errorx.Wrap(err, "keep that remote use is stopped")
}

func (r *Repository) use(ctx context.Context, set string, args ...any) error {
	_, err := r.db.ExecContext(ctx, "UPDATE remote_use SET "+set+" WHERE id = 1", args...)
	return err
}

// queryer is the database or a transaction of it.
type queryer interface {
	execer
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func peer(ctx context.Context, to execer, folder string, id format.Hash) error {
	_, err := to.ExecContext(ctx, "INSERT INTO remote_peers (folder, device) VALUES (?, ?) ON CONFLICT DO NOTHING", folder, id[:])
	return err
}

// Peer implements remote.Repository.
func (r *Repository) Peer(ctx context.Context, folder string, id format.Hash) (remote.Peer, error) {
	p := remote.Peer{Oldest: 1}
	err := r.db.QueryRowContext(ctx, "SELECT through, known, live, latest, received, kept, "+
		"coalesce((SELECT min(number) FROM remote_outbox o WHERE o.folder = p.folder AND o.device = p.device), kept + 1), "+
		"asked_at, opened_at, void, limited_at, erase, "+
		"EXISTS (SELECT 1 FROM remote_erases e WHERE e.folder = p.folder AND e.device = p.device AND e.number = 0) OR "+
		"EXISTS (SELECT 1 FROM remote_said s WHERE s.device = p.device AND s.state = 'undelivered' AND s.erase = 0) "+
		"FROM remote_peers p WHERE folder = ? AND device = ?", folder, id[:]).
		Scan(&p.Marks.Through, &p.Marks.Known, &p.Marks.Live, &p.Marks.Latest, &p.Marks.Received, &p.Kept,
			&p.Oldest, &p.AskedAt, &p.OpenedAt, &p.Void, &p.LimitedAt, &p.Erase, &p.Unsaid)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return p, errorx.Wrap(err, "read what is counted for a device")
}

func randomID(b []byte) *format.RandomID {
	if b == nil {
		return nil
	}
	var id format.RandomID
	copy(id[:], b)
	return &id
}

func idBytes(id *format.RandomID) []byte {
	if id == nil {
		return nil
	}
	return id[:]
}

// Used implements remote.Repository.
func (r *Repository) Used(ctx context.Context, folder string, id format.Hash) ([]format.Row, error) {
	return collect(ctx, r.db, "read the numbers a device used", func(scan func(...any) error) (format.Row, error) {
		var row format.Row
		var word []byte
		err := scan(&row.Number, &word, &row.Until, &row.Ended)
		row.ID = randomID(word)
		return row, err
	}, "SELECT number, word, until, ended FROM remote_used WHERE folder = ? AND device = ?", folder, id[:])
}

// Take implements remote.Repository.
func (r *Repository) Take(ctx context.Context, folder string, t remote.Took) error {
	return r.within(ctx, "keep what an envelope did", func(tx *sql.Tx) error {
		device, m := t.From[:], t.Change.Marks
		if err := peer(ctx, tx, folder, t.From); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE remote_peers SET through = ?1, known = ?2, live = ?3, latest = ?4, received = ?5, asked_at = iif(?6 > 0, ?6, asked_at), "+
			"opened_at = max(opened_at, ?7), void = max(void, ?8) WHERE folder = ?9 AND device = ?10",
			m.Through, m.Known, m.Live, m.Latest, m.Received, t.Now, t.Opened, flag(t.Void), folder, device); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM remote_outbox WHERE folder = ? AND device = ? AND number <= ?", folder, device, m.Received); err != nil {
			return err
		}
		for _, row := range t.Change.Put {
			if _, err := tx.ExecContext(ctx, "INSERT INTO remote_used (folder, device, number, word, until, ended) VALUES (?, ?, ?, ?, ?, ?) "+
				"ON CONFLICT DO UPDATE SET word = excluded.word, until = excluded.until, ended = excluded.ended",
				folder, device, row.Number, idBytes(row.ID), row.Until, flag(row.Ended)); err != nil {
				return err
			}
		}
		if t.Receipt != nil {
			if err := queue(ctx, tx, folder, t.From, *t.Receipt); err != nil {
				return err
			}
			said, err := json.Marshal(t.Receipt)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "UPDATE remote_used SET receipt = ? WHERE folder = ? AND device = ? AND number = ?",
				string(said), folder, device, t.Number); err != nil {
				return err
			}
		}
		for _, number := range t.Change.Forget {
			if _, err := tx.ExecContext(ctx, "DELETE FROM remote_used WHERE folder = ? AND device = ? AND number = ?", folder, device, number); err != nil {
				return err
			}
		}
		if t.Answered != nil {
			if err := answered(ctx, tx, folder, t.From, *t.Answered); err != nil {
				return err
			}
		}
		if t.Erased > 0 {
			if err := erased(ctx, tx, folder, t.From, t.Erased); err != nil {
				return err
			}
		}
		if t.TakeBack != nil {
			if err := takeBack(ctx, tx, folder, t.From, *t.TakeBack, t.Now); err != nil {
				return err
			}
		}
		if t.Said == nil {
			return nil
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO remote_said (message, device, name, number, word, bot, body, replies_to, state) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			t.Said.Message, device, t.Said.Name, t.Said.Number, t.Said.Word[:], t.Said.Bot, t.Said.Text, t.Said.RepliesTo, remote.SaidWaiting)
		return err
	})
}

// takenFor is how long a taken back word is kept: past it no word that
// could be it is still in force.
const takenFor = 8 * 24 * time.Hour

func takeBack(ctx context.Context, tx *sql.Tx, folder string, id format.Hash, word format.RandomID, now int64) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM remote_taken_back WHERE at < ?", now-takenFor.Milliseconds()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO remote_taken_back (folder, device, word, at) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING",
		folder, id[:], word[:], now); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM remote_said WHERE device = ? AND word = ? AND state = 'waiting'", id[:], word[:])
	return err
}

// Word implements remote.Repository.
func (r *Repository) Word(ctx context.Context, folder string, from format.Hash, word format.RandomID) (state remote.WordState, err error) {
	err = r.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM remote_used WHERE folder = ?1 AND device = ?2 AND word = ?3), "+
		"coalesce((SELECT state FROM remote_said WHERE device = ?2 AND word = ?3), ''), "+
		"coalesce((SELECT message FROM remote_said WHERE device = ?2 AND word = ?3), ''), "+
		"coalesce((SELECT bot FROM remote_said WHERE device = ?2 AND word = ?3), ''), "+
		"EXISTS (SELECT 1 FROM remote_taken_back WHERE folder = ?1 AND device = ?2 AND word = ?3)",
		folder, from[:], word[:]).Scan(&state.Used, &state.Said, &state.Message, &state.Bot, &state.TakenBack)
	return state, errorx.Wrap(err, "read how far a word is")
}

// erased drops what a device deleted by the word number, and no more.
func erased(ctx context.Context, tx *sql.Tx, folder string, id format.Hash, number int64) error {
	for _, query := range []string{
		"DELETE FROM remote_erases WHERE folder = ?1 AND device = ?2 AND number = ?3",
		"DELETE FROM remote_said WHERE device = ?2 AND state = 'undelivered' AND erase = ?3 AND ?1 <> ''",
		"UPDATE remote_peers SET erase = 0 WHERE folder = ?1 AND device = ?2 AND erase = ?3",
	} {
		if _, err := tx.ExecContext(ctx, query, folder, id[:], number); err != nil {
			return err
		}
	}
	return nil
}

// Receipt implements remote.Repository.
func (r *Repository) Receipt(ctx context.Context, folder string, id format.Hash, number int64) (*remote.Queued, error) {
	var said string
	err := r.db.QueryRowContext(ctx, "SELECT receipt FROM remote_used WHERE folder = ? AND device = ? AND number = ?", folder, id[:], number).Scan(&said)
	if errors.Is(err, sql.ErrNoRows) || err == nil && said == "" {
		return nil, nil
	}
	var q remote.Queued
	if err == nil {
		err = json.Unmarshal([]byte(said), &q)
	}
	return &q, errorx.Wrap(err, "read a receipt")
}

// Queue implements remote.Repository.
func (r *Repository) Queue(ctx context.Context, folder string, to format.Hash, word remote.Queued) error {
	return r.within(ctx, "keep a word for a device", func(tx *sql.Tx) error {
		if err := peer(ctx, tx, folder, to); err != nil {
			return err
		}
		return queue(ctx, tx, folder, to, word)
	})
}

// Tell implements remote.Repository.
func (r *Repository) Tell(ctx context.Context, folder string, words map[format.Hash]remote.Queued, met *format.Hash, now int64) error {
	return r.within(ctx, "keep a news for the phones", func(tx *sql.Tx) error {
		for to, word := range words {
			if err := peer(ctx, tx, folder, to); err != nil {
				return err
			}
			if err := queue(ctx, tx, folder, to, word); err != nil {
				return err
			}
		}
		if met == nil {
			return nil
		}
		_, err := tx.ExecContext(ctx, "UPDATE remote_peers SET limited_at = ? WHERE folder = ? AND device = ?", now, folder, met[:])
		return err
	})
}

func queue(ctx context.Context, tx *sql.Tx, folder string, to format.Hash, word remote.Queued) error {
	if _, err := tx.ExecContext(ctx, "UPDATE remote_peers SET kept = kept + 1 WHERE folder = ? AND device = ?", folder, to[:]); err != nil {
		return err
	}
	names, err := json.Marshal(append([]string{}, word.Names...))
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO remote_outbox (folder, device, number, word, name, answers, data, names, until) "+
		"SELECT folder, device, kept, ?, ?, ?, ?, ?, ? FROM remote_peers WHERE folder = ? AND device = ?",
		word.ID[:], word.Name, idBytes(word.Answers), string(word.Data), string(names), word.Until, folder, to[:])
	return err
}

// Outbox implements remote.Repository.
func (r *Repository) Outbox(ctx context.Context, folder string, to format.Hash) ([]remote.Queued, error) {
	return collect(ctx, r.db, "read the words that wait for a device", func(scan func(...any) error) (remote.Queued, error) {
		var q remote.Queued
		var id, answers []byte
		var data string
		err := scan(&q.Number, &id, &q.Name, &answers, &data, &q.Until)
		copy(q.ID[:], id)
		q.Answers = randomID(answers)
		if data != "" {
			q.Data = json.RawMessage(data)
		}
		return q, err
	}, "SELECT number, word, name, answers, data, until FROM remote_outbox WHERE folder = ? AND device = ? ORDER BY number", folder, to[:])
}

// Ends implements remote.Repository.
func (r *Repository) Ends(ctx context.Context, folder string, to format.Hash, number, until int64) error {
	_, err := r.db.ExecContext(ctx, "UPDATE remote_outbox SET until = ? WHERE folder = ? AND device = ? AND number = ?", until, folder, to[:], number)
	return errorx.Wrap(err, "keep when a word ends")
}

// Expire implements remote.Repository.
func (r *Repository) Expire(ctx context.Context, folder string, to format.Hash, before int64) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM remote_outbox WHERE folder = ? AND device = ? AND until <> 0 AND until < ?", folder, to[:], before)
	return errorx.Wrap(err, "drop the words that ended")
}

// Renew implements remote.Repository.
func (r *Repository) Renew(ctx context.Context, folder string, to format.Hash, until int64) error {
	_, err := r.db.ExecContext(ctx, "UPDATE remote_outbox SET until = ? WHERE folder = ? AND device = ? AND until <> 0", until, folder, to[:])
	return errorx.Wrap(err, "have the words end anew")
}

// Stamp implements remote.Repository.
func (r *Repository) Stamp(ctx context.Context, folder string, to format.Hash, class format.Class, now int64) (number, at int64, again bool, err error) {
	err = r.within(ctx, "give a word its number", func(tx *sql.Tx) error {
		if err := peer(ctx, tx, folder, to); err != nil {
			return err
		}
		var last int64
		if err := tx.QueryRowContext(ctx, "SELECT sent_at FROM remote_peers WHERE folder = ? AND device = ?", folder, to[:]).Scan(&last); err != nil {
			return err
		}
		at, again = format.NextAt(last, now)
		return tx.QueryRowContext(ctx, "UPDATE remote_peers SET sent_at = ?1, given_live = given_live + (?2 = 'live'), given_latest = given_latest + (?2 = 'latest') "+
			"WHERE folder = ?3 AND device = ?4 RETURNING CASE ?2 WHEN 'live' THEN given_live WHEN 'latest' THEN given_latest ELSE 0 END",
			at, class, folder, to[:]).Scan(&number)
	})
	return number, at, again, err
}

const saidColumns = "message, device, name, number, word, bot, body, replies_to"

func scanSaid(scan func(...any) error) (remote.Said, error) {
	var s remote.Said
	var device, word []byte
	err := scan(&s.Message, &device, &s.Name, &s.Number, &word, &s.Bot, &s.Text, &s.RepliesTo)
	copy(s.Device[:], device)
	copy(s.Word[:], word)
	return s, err
}

// Said implements remote.Repository.
func (r *Repository) Said(ctx context.Context, state remote.SaidState) ([]remote.Said, error) {
	return collect(ctx, r.db, "read the words from other devices", scanSaid,
		"SELECT "+saidColumns+" FROM remote_said WHERE state = ? ORDER BY rowid", state)
}

// SetSaid implements remote.Repository.
func (r *Repository) SetSaid(ctx context.Context, message string, state remote.SaidState) error {
	_, err := r.db.ExecContext(ctx, "UPDATE remote_said SET state = ?1, body = CASE ?1 WHEN 'waiting' THEN body ELSE '' END WHERE message = ?2 AND state = 'waiting'", state, message)
	return errorx.Wrap(err, "keep how far the words from another device are")
}

// Began implements remote.Repository.
func (r *Repository) Began(ctx context.Context) ([]string, error) {
	return collect(ctx, r.db, "read which words from other devices began", func(scan func(...any) error) (string, error) {
		var id string
		return id, scan(&id)
	}, "SELECT message FROM remote_said WHERE state = ?", remote.SaidBegun)
}

// Drop implements remote.Repository.
func (r *Repository) Drop(ctx context.Context, kept []string) error {
	all, err := json.Marshal(slices.Concat([]string{}, kept))
	if err == nil {
		_, err = r.db.ExecContext(ctx, "DELETE FROM remote_said WHERE state = 'begun' AND message NOT IN (SELECT value FROM json_each(?)) "+
			"OR state = 'undelivered' AND NOT EXISTS (SELECT 1 FROM remote_peers p WHERE p.device = remote_said.device)", string(all))
	}
	return errorx.Wrap(err, "forget the words from other devices")
}

// SaidIn implements remote.Repository.
func (r *Repository) SaidIn(ctx context.Context, messages []string) (map[string]remote.Said, error) {
	asked, err := json.Marshal(messages)
	if err != nil {
		return nil, err
	}
	all, err := collect(ctx, r.db, "read which messages came from other devices", scanSaid,
		"SELECT "+saidColumns+" FROM remote_said WHERE message IN (SELECT value FROM json_each(?))", string(asked))
	found := make(map[string]remote.Said, len(all))
	for _, one := range all {
		found[one.Message] = one
	}
	return found, err
}

// Name implements remote.Repository.
func (r *Repository) Name(ctx context.Context, now remote.Shown, at int64) (names remote.Names, withdrawn bool, err error) {
	names = remote.Names{Bot: map[string]string{}, Chat: map[string]string{}, Spans: map[string][]remote.Span{}}
	shown := make([]string, len(now.Bots))
	for i, one := range now.Bots {
		shown[i] = one.ID
	}
	err = r.within(ctx, "name the bots for the devices", func(tx *sql.Tx) error {
		all, err := json.Marshal(slices.Concat([]string{}, shown))
		if err != nil {
			return err
		}
		const hidden = "(SELECT bot FROM remote_names EXCEPT SELECT value FROM json_each(?1))"
		for _, query := range []string{
			"INSERT INTO remote_erases (folder, device, kind, id) SELECT c.folder, c.device, n.kind, n.id " +
				"FROM remote_chats c JOIN remote_names n ON n.bot = c.bot WHERE n.bot IN " + hidden + " ON CONFLICT DO NOTHING",
			"UPDATE remote_said SET state = 'undelivered', body = '' WHERE state = 'waiting' AND bot IN " + hidden,
			"UPDATE remote_outbox SET name = '" + format.SayTakenBack + "', answers = NULL, data = '' WHERE name IN ('" + format.SayReceipt +
				"', '" + format.SayNews + "') AND (json_extract(data, '$.chat') IN (SELECT id FROM remote_names WHERE bot IN " + hidden + ") " +
				"OR EXISTS (SELECT 1 FROM json_each(names) WHERE value IN " + hidden + "))",
			"UPDATE remote_used SET receipt = json_remove(receipt, '$.data.chat', '$.data.message', '$.data.entry') WHERE receipt <> '' " +
				"AND (json_extract(receipt, '$.data.chat') IN (SELECT id FROM remote_names WHERE bot IN " + hidden + ") " +
				"OR EXISTS (SELECT 1 FROM json_each(receipt, '$.names') WHERE value IN " + hidden + "))",
			"DELETE FROM remote_chats WHERE bot IN " + hidden,
			"DELETE FROM remote_spans WHERE bot IN " + hidden,
			"DELETE FROM remote_names WHERE bot IN " + hidden,
		} {
			done, err := tx.ExecContext(ctx, query, string(all))
			if err != nil {
				return err
			}
			changed, err := done.RowsAffected()
			if err != nil {
				return err
			}
			withdrawn = withdrawn || changed > 0
		}
		for _, bot := range shown {
			for _, kind := range []string{"bot", "chat"} {
				if _, err := tx.ExecContext(ctx, "INSERT INTO remote_names (id, kind, bot) VALUES (?, ?, ?) ON CONFLICT (bot, kind) DO NOTHING", rand.Text(), kind, bot); err != nil {
					return err
				}
			}
		}
		if err := look(ctx, tx, now, at, names.Spans); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, "SELECT id, kind, bot FROM remote_names")
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id, kind, bot string
			if err := rows.Scan(&id, &kind, &bot); err != nil {
				return err
			}
			if kind == "bot" {
				names.Bot[bot] = id
			} else {
				names.Chat[bot] = id
			}
		}
		return rows.Err()
	})
	return names, withdrawn, err
}

// look has the spans of the bots that are shown reach to now, and reads
// them.
func look(ctx context.Context, tx *sql.Tx, shown remote.Shown, at int64, spans map[string][]remote.Span) error {
	seen := map[string]bool{}
	if err := scanAll(ctx, tx, func(rows *sql.Rows) error {
		var bot string
		err := rows.Scan(&bot)
		seen[bot] = true
		return err
	}, "SELECT bot FROM remote_bots"); err != nil {
		return err
	}
	if err := scanAll(ctx, tx, func(rows *sql.Rows) error {
		var bot string
		var one remote.Span
		err := rows.Scan(&bot, &one.ID, &one.After, &one.Through, &one.Began, &one.Till, &one.Looked, &one.Run)
		spans[bot] = append(spans[bot], one)
		return err
	}, "SELECT bot, id, after, through, began, till, looked, run FROM remote_spans ORDER BY id"); err != nil {
		return err
	}
	var before remote.Look
	if err := tx.QueryRowContext(ctx, "SELECT looked_at, looked_place, looked_run FROM remote_use").Scan(&before.At, &before.Place, &before.Run); err != nil {
		return err
	}
	now := remote.Look{At: at, Place: shown.Place, Run: shown.Run}
	for _, bot := range shown.Bots {
		has := spans[bot.ID]
		var last *remote.Span
		if len(has) > 0 {
			last = &has[len(has)-1]
		}
		// One that was not there at the last look came since.
		came := &before
		if before.At == 0 || seen[bot.ID] {
			came = nil
		}
		one := now.Sees(bot, last, came)
		if one.ID != 0 {
			if _, err := tx.ExecContext(ctx, "UPDATE remote_spans SET through = ?, till = ? WHERE id = ?", one.Through, one.Till, one.ID); err != nil {
				return err
			}
			has[len(has)-1] = one
			continue
		}
		if err := tx.QueryRowContext(ctx, "INSERT INTO remote_spans (bot, after, through, began, till, looked, run) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id",
			bot.ID, one.After, one.Through, one.Began, one.Till, one.Looked, one.Run).Scan(&one.ID); err != nil {
			return err
		}
		spans[bot.ID] = append(has, one)
	}
	all, err := json.Marshal(slices.Concat([]string{}, shown.All))
	if err != nil {
		return err
	}
	for _, query := range []string{
		"DELETE FROM remote_bots WHERE bot NOT IN (SELECT value FROM json_each(?))",
		"INSERT INTO remote_bots (bot) SELECT value FROM json_each(?) WHERE true ON CONFLICT DO NOTHING",
	} {
		if _, err := tx.ExecContext(ctx, query, string(all)); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, "UPDATE remote_use SET looked_at = ?, looked_place = ?, looked_run = ?", now.At, now.Place, now.Run)
	return err
}

func scanAll(ctx context.Context, tx *sql.Tx, read func(*sql.Rows) error, query string) error {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := read(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Chat implements remote.Repository.
func (r *Repository) Chat(ctx context.Context, folder string, to format.Hash, bot string) (told remote.Told, err error) {
	err = r.within(ctx, "read how far a device was told of a chat", func(tx *sql.Tx) error {
		if err := peer(ctx, tx, folder, to); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO remote_chats (folder, device, bot) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", folder, to[:], bot); err != nil {
			return err
		}
		return chat(ctx, tx, folder, to, bot, &told)
	})
	return told, err
}

func chat(ctx context.Context, from queryer, folder string, to format.Hash, bot string, told *remote.Told) error {
	return from.QueryRowContext(ctx, "SELECT through, change, place, shown FROM remote_chats WHERE folder = ? AND device = ? AND bot = ?",
		folder, to[:], bot).Scan(&told.Through, &told.Change, &told.Place, &told.Shown)
}

// Number implements remote.Repository.
func (r *Repository) Number(ctx context.Context, folder string, to format.Hash, bot string, changes []remote.MessageChange, through int64) error {
	return r.within(ctx, "number the changes of a chat for a device", func(tx *sql.Tx) error {
		var told remote.Told
		if err := chat(ctx, tx, folder, to, bot, &told); err != nil {
			return err
		}
		places, stands := map[string]int64{}, map[string]bool{}
		var added []remote.MessageChange
		for _, one := range changes {
			var place int64
			err := tx.QueryRowContext(ctx, "SELECT place FROM remote_items WHERE folder = ? AND device = ? AND bot = ? AND message = ?",
				folder, to[:], bot, one.Message).Scan(&place)
			switch {
			case err == nil:
				places[one.Message], stands[one.Message] = place, true
			case !errors.Is(err, sql.ErrNoRows):
				return err
			case !one.Gone:
				added = append(added, one)
			}
		}
		slices.SortStableFunc(added, func(a, b remote.MessageChange) int { return cmp.Compare(a.Place, b.Place) })
		for _, one := range added {
			if _, known := places[one.Message]; !known {
				told.Place++
				places[one.Message] = told.Place
			}
		}
		for _, one := range changes {
			place, known := places[one.Message]
			if !known {
				// It came and went before the device was told of it.
				continue
			}
			if _, stood := stands[one.Message]; stood && one.Line {
				continue
			}
			told.Change++
			if _, err := tx.ExecContext(ctx, "INSERT INTO remote_items (folder, device, bot, message, change, place, gone, line) VALUES (?, ?, ?, ?, ?, ?, ?, ?) "+
				"ON CONFLICT (folder, device, bot, message) DO UPDATE SET change = excluded.change, gone = excluded.gone",
				folder, to[:], bot, one.Message, told.Change, place, flag(one.Gone), flag(one.Line)); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, "UPDATE remote_chats SET through = ?, change = ?, place = ? WHERE folder = ? AND device = ? AND bot = ?",
			max(through, told.Through), told.Change, told.Place, folder, to[:], bot)
		return err
	})
}

// Preview implements remote.Repository.
func (r *Repository) Preview(ctx context.Context, folder string, to format.Hash, bot, message string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE remote_chats SET shown = ? WHERE folder = ? AND device = ? AND bot = ?", message, folder, to[:], bot)
	return errorx.Wrap(err, "keep which message a browser was given as the last")
}

// ToldOf implements remote.Repository.
func (r *Repository) ToldOf(ctx context.Context, folder string, to format.Hash, bot string, messages []string) (map[string]bool, error) {
	asked, err := json.Marshal(slices.Concat([]string{}, messages))
	if err != nil {
		return nil, err
	}
	all, err := collect(ctx, r.db, "read which messages a device was told of", func(scan func(...any) error) (string, error) {
		var id string
		return id, scan(&id)
	}, "SELECT message FROM remote_items WHERE folder = ? AND device = ? AND bot = ? AND gone = 0 AND message IN (SELECT value FROM json_each(?))",
		folder, to[:], bot, string(asked))
	told := make(map[string]bool, len(all))
	for _, id := range all {
		told[id] = true
	}
	return told, err
}

// Heard implements remote.Repository.
func (r *Repository) Heard(ctx context.Context, folder string, to format.Hash, bot string, change int64) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM remote_items WHERE folder = ? AND device = ? AND bot = ? AND gone = 1 AND change <= ?", folder, to[:], bot, change)
	return errorx.Wrap(err, "forget the messages that are gone")
}

// Items implements remote.Repository.
func (r *Repository) Items(ctx context.Context, folder string, to format.Hash, bot string, q remote.ItemQuery) ([]remote.ToldItem, error) {
	where, order, arg := "gone = 0 AND ?4 IS NULL", "place DESC", any(nil)
	switch {
	case q.Message != "":
		where, arg = "gone = 0 AND message = ?4", q.Message
	case q.After != nil:
		where, order, arg = "change > ?4", "change", *q.After
	case q.Before != nil:
		where, arg = "gone = 0 AND place < ?4", *q.Before
	}
	return collect(ctx, r.db, "read what a device was told of a chat", func(scan func(...any) error) (remote.ToldItem, error) {
		var one remote.ToldItem
		return one, scan(&one.Message, &one.Change, &one.Place, &one.Gone, &one.Line)
	}, "SELECT message, change, place, gone, line FROM remote_items WHERE folder = ?1 AND device = ?2 AND bot = ?3 AND "+where+
		" ORDER BY "+order+" LIMIT ?5", folder, to[:], bot, arg, q.Limit)
}

// Erase implements remote.Repository.
func (r *Repository) Erase(ctx context.Context, folder string, to format.Hash, number int64) (remote.Erase, error) {
	err := r.within(ctx, "number what a device is to delete", func(tx *sql.Tx) error {
		for _, query := range []string{
			"UPDATE remote_peers SET erase = ?3 WHERE folder = ?1 AND device = ?2",
			"UPDATE remote_erases SET number = ?3 WHERE folder = ?1 AND device = ?2",
			"UPDATE remote_said SET erase = ?3 WHERE device = ?2 AND state = 'undelivered' AND ?1 <> ''",
		} {
			if _, err := tx.ExecContext(ctx, query, folder, to[:], number); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return remote.Erase{}, err
	}
	items, err := collect(ctx, r.db, "read what a device is to delete", func(scan func(...any) error) (format.ItemRef, error) {
		var one format.ItemRef
		return one, scan(&one.Kind, &one.ID)
	}, "SELECT kind, id FROM remote_erases WHERE folder = ? AND device = ? ORDER BY kind, id", folder, to[:])
	if err != nil {
		return remote.Erase{}, err
	}
	undelivered, err := collect(ctx, r.db, "read which words of a device will not be done", func(scan func(...any) error) (format.RandomID, error) {
		var b []byte
		var id format.RandomID
		err := scan(&b)
		copy(id[:], b)
		return id, err
	}, "SELECT word FROM remote_said WHERE device = ? AND state = 'undelivered' ORDER BY rowid DESC", to[:])
	return remote.Erase{Items: items, Undelivered: undelivered}, err
}

// Given implements remote.Repository.
func (r *Repository) Given(ctx context.Context, folder string, to format.Hash, since int64) (all int, err error) {
	err = r.db.QueryRowContext(ctx, "SELECT coalesce(sum(messages), 0) FROM remote_given WHERE folder = ? AND device = ? AND at > ?", folder, to[:], since).Scan(&all)
	return all, errorx.Wrap(err, "read how much a browser was given")
}

// Give implements remote.Repository.
func (r *Repository) Give(ctx context.Context, folder string, to format.Hash, now int64, messages int) error {
	return r.within(ctx, "keep how much a browser was given", func(tx *sql.Tx) error {
		// No limit counts what is older than a day.
		if _, err := tx.ExecContext(ctx, "DELETE FROM remote_given WHERE folder = ? AND device = ? AND at <= ?", folder, to[:], now-24*time.Hour.Milliseconds()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO remote_given (folder, device, at, messages) VALUES (?, ?, ?, ?)", folder, to[:], now, messages)
		return err
	})
}

// Approvals implements remote.Repository.
func (r *Repository) Approvals(ctx context.Context, folder string, of format.Hash, since int64) (all int, err error) {
	err = r.db.QueryRowContext(ctx, "SELECT count(*) FROM remote_sends WHERE folder = ? AND device = ? AND at > ?", folder, of[:], since).Scan(&all)
	return all, errorx.Wrap(err, "read how many sends a browser approved")
}

// Approved implements remote.Repository.
func (r *Repository) Approved(ctx context.Context, folder string, of format.Hash, now int64, untold *remote.Untold) (id int64, err error) {
	err = r.within(ctx, "keep that a browser approved a send", func(tx *sql.Tx) error {
		// The limit counts none that is older than a day.
		if _, err := tx.ExecContext(ctx, "DELETE FROM remote_sends WHERE folder = ? AND device = ? AND at <= ?", folder, of[:], now-24*time.Hour.Milliseconds()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO remote_sends (folder, device, at) VALUES (?, ?, ?)", folder, of[:], now); err != nil || untold == nil {
			return err
		}
		send, err := json.Marshal(untold)
		if err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, "INSERT INTO remote_untold (folder, send) VALUES (?, ?) RETURNING id", folder, string(send)).Scan(&id)
	})
	return id, err
}

// Untold implements remote.Repository.
func (r *Repository) Untold(ctx context.Context, folder string) ([]remote.Untold, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT id, send FROM remote_untold WHERE folder = ? ORDER BY id", folder)
	if err != nil {
		return nil, errorx.Wrap(err, "read the sends the person was not told of")
	}
	defer rows.Close()
	var all []remote.Untold
	for rows.Next() {
		var (
			one  remote.Untold
			send string
		)
		if err := rows.Scan(&one.ID, &send); err != nil {
			return nil, errorx.Wrap(err, "read a send the person was not told of")
		}
		if err := json.Unmarshal([]byte(send), &one); err != nil {
			return nil, errorx.Wrap(err, "read a send the person was not told of")
		}
		all = append(all, one)
	}
	return all, errorx.Wrap(rows.Err(), "read the sends the person was not told of")
}

// DropUntold implements remote.Repository.
func (r *Repository) DropUntold(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM remote_untold WHERE id = ?", id)
	return errorx.Wrap(err, "forget that the person was not told of a send")
}
