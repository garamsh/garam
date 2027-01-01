package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// Changes answers the changes after the number after, at most limit, in
// the order of their numbers.
func (r *Repository) Changes(ctx context.Context, after int64, limit int) (message.ChangePage, error) {
	return r.changes(ctx, limit, "number > ?", after)
}

// ChatChanges is Changes of the chat between a and b alone.
func (r *Repository) ChatChanges(ctx context.Context, a, b string, after int64, limit int) (message.ChangePage, error) {
	return r.changes(ctx, limit, "number > ?3 AND (chat = CASE WHEN ?1 = 'owner' THEN ?2 WHEN ?2 = 'owner' THEN ?1 END OR "+
		"(chat = '' AND side_a = min(?1, ?2) AND side_b = max(?1, ?2)))", a, b, after)
}

// changes answers the first limit changes where holds.
func (r *Repository) changes(ctx context.Context, limit int, where string, args ...any) (page message.ChangePage, err error) {
	// One more than a page tells whether there are more.
	page.Changes, err = r.numbered(ctx, limit+1, where, args...)
	if err != nil {
		return message.ChangePage{}, fmt.Errorf("read the changes: %w", err)
	}
	if len(page.Changes) > limit {
		page.Changes, page.More = page.Changes[:limit], true
	}
	if err := r.fill(ctx, page.Changes); err != nil {
		return message.ChangePage{}, fmt.Errorf("read the changes: %w", err)
	}
	return page, nil
}

// numbered answers the changes where holds without their things. Its
// rows are closed before the things are read: the database has one
// connection.
func (r *Repository) numbered(ctx context.Context, limit int, where string, args ...any) (all []message.Change, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT number, kind, item, gone, side_a, side_b, chat FROM changes WHERE "+where+
			" ORDER BY number LIMIT "+strconv.Itoa(limit), args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var c message.Change
		if err := rows.Scan(&c.Number, &c.Kind, &c.ID, &c.Gone, &c.Sides[0], &c.Sides[1], &c.In); err != nil {
			return nil, err
		}
		all = append(all, c)
	}
	return all, rows.Err()
}

// fill gives each change its thing as it now stands. A thing deleted
// since its number was read is gone, and its own change comes later.
func (r *Repository) fill(ctx context.Context, changes []message.Change) error {
	ids := map[message.ChangeKind][]string{}
	for _, c := range changes {
		if !c.Gone {
			ids[c.Kind] = append(ids[c.Kind], c.ID)
		}
	}
	messages, err := r.placed(ctx, "m.id IN (SELECT value FROM json_each(?1))", list(ids[message.ChangeMessage]))
	if err != nil {
		return err
	}
	works, err := r.works(ctx, "t.message IN (SELECT value FROM json_each(?))", list(ids[message.ChangeWork]))
	if err != nil {
		return err
	}
	settings, err := r.chatSettings(ctx)
	if err != nil {
		return err
	}
	entryOf := map[string]*message.PlacedEntry{}
	for i := range messages {
		entryOf[messages[i].ID] = &messages[i]
	}
	workOf := map[string]*message.Work{}
	for i := range works {
		workOf[works[i].Message] = &works[i]
	}
	for i := range changes {
		c := &changes[i]
		if c.Gone {
			continue
		}
		switch c.Kind {
		case message.ChangeMessage:
			c.Message = entryOf[c.ID]
			c.Gone = c.Message == nil
		case message.ChangeWork:
			c.Work = workOf[c.ID]
			c.Gone = c.Work == nil
		case message.ChangeChat:
			// Dropped settings are settings of none.
			kept := settings[c.ID]
			c.Chat = &message.ChatSettings{Name: kept.Name, Archived: kept.Archived}
		}
	}
	return nil
}

// History answers the latest message.HistoryPageSize messages of the
// chat between a and b that stand before before, or the latest ones for
// a before of zero.
func (r *Repository) History(ctx context.Context, a, b string, before int64) (page message.HistoryPage, err error) {
	// Read first, so that what changes while the page is read is asked
	// for again and not passed over.
	if err := r.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(number), 0) FROM changes").Scan(&page.Number); err != nil {
		return message.HistoryPage{}, fmt.Errorf("read the chat's history: %w", err)
	}
	// One more than a page tells whether there are older ones.
	page.Entries, err = r.placed(ctx,
		"m.seq IN (SELECT m.seq FROM messages m WHERE "+inChat+" AND m.state = 'sent' AND (?3 = 0 OR m.seq < ?3) "+
			"ORDER BY m.seq DESC LIMIT ?4)",
		a, b, before, message.HistoryPageSize+1)
	if err != nil {
		return message.HistoryPage{}, fmt.Errorf("read the chat's history: %w", err)
	}
	if len(page.Entries) > message.HistoryPageSize {
		page.Entries = page.Entries[1:]
		page.Older = page.Entries[0].Place
	}
	return page, nil
}

// ChatEntries answers those of ids that are messages of the chat between
// a and b, oldest first.
func (r *Repository) ChatEntries(ctx context.Context, a, b string, ids []string) ([]message.PlacedEntry, error) {
	all, err := r.placed(ctx, inChat+" AND m.id IN (SELECT value FROM json_each(?3))", a, b, list(ids))
	if err != nil {
		return nil, fmt.Errorf("read messages of the chat: %w", err)
	}
	return all, nil
}

// ChatAsked answers the messages ids of the chat between a and b and
// those of it that answer one of them, oldest first.
func (r *Repository) ChatAsked(ctx context.Context, a, b string, ids []string) ([]message.PlacedEntry, error) {
	all, err := r.placed(ctx, inChat+" AND (m.id IN (SELECT value FROM json_each(?3)) "+
		"OR m.replied_to IN (SELECT value FROM json_each(?3)))", a, b, list(ids))
	if err != nil {
		return nil, fmt.Errorf("read messages of the chat: %w", err)
	}
	return all, nil
}

// placed answers the entries of chats where holds, oldest first, as
// Conversation shows each.
func (r *Repository) placed(ctx context.Context, where string, args ...any) (all []message.PlacedEntry, err error) {
	all, err = r.entries(ctx, where, args...)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(all))
	for i := range all {
		ids[i] = all[i].ID
	}
	files, err := r.filesOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range all {
		all[i].Files = files[all[i].ID]
	}
	return all, nil
}

func (r *Repository) entries(ctx context.Context, where string, args ...any) (all []message.PlacedEntry, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+", "+entryColumns+", m.seq, m.read FROM messages m LEFT JOIN tasks t ON t.message = m.id "+
			"WHERE (m.kind = 'chat' OR m.result = 1) AND m.state = 'sent' AND "+where+" ORDER BY m.seq", args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var e message.PlacedEntry
		if err := scan(rows, &e.Message, &e.Task, &e.Reason, &e.MovedTo, &e.Restarted, &e.Forgot, &e.StoppedForMemory,
			&e.Place, &e.Read); err != nil {
			return nil, err
		}
		all = append(all, e)
	}
	return all, rows.Err()
}

// list is ids as json_each reads them.
func list(ids []string) string {
	// Strings and a nil slice always marshal; json_each of null is empty.
	encoded, _ := json.Marshal(ids)
	return string(encoded)
}

// UnreadIn answers which messages of its chat with sender the recipient
// has not read.
func (r *Repository) UnreadIn(ctx context.Context, recipient, sender string) ([]string, error) {
	ids, err := r.ids(ctx, "SELECT m.id FROM messages m WHERE m.recipient = ?1 AND "+from+" AND "+unreadChat, recipient, sender)
	if err != nil {
		return nil, fmt.Errorf("read what is unread in the chat: %w", err)
	}
	return ids, nil
}

// LastChange answers the number of the latest change there is, 0 for
// none.
func (r *Repository) LastChange(ctx context.Context) (number int64, err error) {
	if err := r.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(number), 0) FROM changes").Scan(&number); err != nil {
		return 0, fmt.Errorf("read the last change: %w", err)
	}
	return number, nil
}

// LastPlace answers the place of the last message there is, 0 for none.
func (r *Repository) LastPlace(ctx context.Context) (place int64, err error) {
	if err := r.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(seq), 0) FROM messages").Scan(&place); err != nil {
		return 0, fmt.Errorf("read the last place: %w", err)
	}
	return place, nil
}

// Chains answers those of messages that began a chain some message is of
// still.
func (r *Repository) Chains(ctx context.Context, messages []string) ([]string, error) {
	ids, err := r.ids(ctx, "SELECT value FROM json_each(?) WHERE EXISTS (SELECT 1 FROM messages WHERE chain = value)", list(messages))
	if err != nil {
		return nil, fmt.Errorf("read which chains go on: %w", err)
	}
	return ids, nil
}

// ids answers the one column of a query. It is empty and not nil for
// none.
func (r *Repository) ids(ctx context.Context, query string, args ...any) (all []string, err error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		all = append(all, id)
	}
	return all, rows.Err()
}
