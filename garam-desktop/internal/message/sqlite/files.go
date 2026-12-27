package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// addFiles keeps the files m carries, in order.
func addFiles(ctx context.Context, tx *sql.Tx, m message.Message) error {
	for i, f := range m.Uploads {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO message_files (message, position, name, type, size, data) VALUES (?, ?, ?, ?, ?, ?)",
			m.ID, i, f.Name, f.Type, len(f.Data), f.Data); err != nil {
			return err
		}
	}
	return nil
}

// attach sets the Files of the entries of the chat between a and b, which Conversation read, without reading any file's bytes.
func (r *Repository) attach(ctx context.Context, a, b string, entries []message.Entry) (err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT f.message, f.name, f.type, f.size FROM message_files f JOIN messages m ON m.id = f.message "+
			"WHERE ((m.sender = ?1 AND m.recipient = ?2) OR (m.sender = ?2 AND m.recipient = ?1)) "+
			"AND m.state = 'sent' ORDER BY f.message, f.position", a, b)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	files := map[string][]message.FileInfo{}
	for rows.Next() {
		var id string
		var f message.FileInfo
		if err := rows.Scan(&id, &f.Name, &f.Type, &f.Size); err != nil {
			return err
		}
		files[id] = append(files[id], f)
	}
	for i := range entries {
		entries[i].Files = files[entries[i].ID]
	}
	return rows.Err()
}

// filesOf lists the files of the messages ids, without reading any
// file's bytes.
func (r *Repository) filesOf(ctx context.Context, ids []string) (files map[string][]message.FileInfo, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT message, name, type, size FROM message_files "+
			"WHERE message IN (SELECT value FROM json_each(?)) ORDER BY message, position", list(ids))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	files = map[string][]message.FileInfo{}
	for rows.Next() {
		var id string
		var f message.FileInfo
		if err := rows.Scan(&id, &f.Name, &f.Type, &f.Size); err != nil {
			return nil, err
		}
		files[id] = append(files[id], f)
	}
	return files, rows.Err()
}

// File implements message.Repository.
func (r *Repository) File(ctx context.Context, id string, index int) (message.Upload, error) {
	var f message.Upload
	err := r.db.QueryRowContext(ctx,
		"SELECT name, type, data FROM message_files WHERE message = ? AND position = ?", id, index).
		Scan(&f.Name, &f.Type, &f.Data)
	if errors.Is(err, sql.ErrNoRows) {
		return message.Upload{}, message.ErrNoFile
	}
	if err != nil {
		return message.Upload{}, err
	}
	return f, nil
}
