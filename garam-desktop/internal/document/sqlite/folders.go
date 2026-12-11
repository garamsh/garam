package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// AddFolder implements document.Repository.
func (r *Repository) AddFolder(ctx context.Context, f document.Folder) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO document_folders (id, name, parent, creator, created_at) VALUES (?, ?, nullif(?, ''), ?, ?)",
		f.ID, f.Name, f.Parent, f.Creator, f.CreatedAt.UnixNano())
	if err != nil {
		return errorx.Wrap(err, "keep the folder")
	}
	return nil
}

// Folders implements document.Repository. It reads no rules.
func (r *Repository) Folders(ctx context.Context) (all []document.Folder, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, name, ifnull(parent, ''), creator, created_at FROM document_folders ORDER BY name, seq")
	if err != nil {
		return nil, errorx.Wrap(err, "list the folders")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var f document.Folder
		if err := scanFolder(rows, &f); err != nil {
			return nil, errorx.Wrap(err, "list the folders")
		}
		all = append(all, f)
	}
	return all, rows.Err()
}

// Rules implements document.Repository.
func (r *Repository) Rules(ctx context.Context) (all []document.Rule, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT folder, participant, level FROM document_rules ORDER BY folder, participant")
	if err != nil {
		return nil, errorx.Wrap(err, "list the rules")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var rule document.Rule
		var level string
		if err := rows.Scan(&rule.Folder, &rule.Participant, &level); err != nil {
			return nil, errorx.Wrap(err, "list the rules")
		}
		rule.Level = document.Level(level)
		all = append(all, rule)
	}
	return all, rows.Err()
}

// ChangeFolder implements document.Repository.
func (r *Repository) ChangeFolder(
	ctx context.Context, id string, change func(*document.Folder) error,
) (document.Folder, error) {
	var f document.Folder
	err := r.inTx(ctx, "change the folder", func(tx *sql.Tx) error {
		err := scanFolder(tx.QueryRowContext(ctx,
			"SELECT id, name, ifnull(parent, ''), creator, created_at FROM document_folders WHERE id = ?", id), &f)
		if errors.Is(err, sql.ErrNoRows) {
			return document.ErrUnknownFolder
		}
		if err != nil {
			return err
		}
		if err := change(&f); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			"UPDATE document_folders SET name = ?, parent = nullif(?, '') WHERE id = ?", f.Name, f.Parent, id)
		return err
	})
	return f, err
}

// RemoveFolder implements document.Repository.
func (r *Repository) RemoveFolder(ctx context.Context, id string) error {
	return r.inTx(ctx, "remove the folder", func(tx *sql.Tx) error {
		var held int
		if err := tx.QueryRowContext(ctx,
			"SELECT (SELECT count(*) FROM documents WHERE folder = ?) + "+
				"(SELECT count(*) FROM document_folders WHERE parent = ?)", id, id).Scan(&held); err != nil {
			return err
		}
		if held > 0 {
			return document.ErrFolderNotEmpty
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM document_rules WHERE folder = ?", id); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, "DELETE FROM document_folders WHERE id = ?", id)
		if err != nil {
			return err
		}
		removed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if removed == 0 {
			return document.ErrUnknownFolder
		}
		return nil
	})
}

// SetRule implements document.Repository.
func (r *Repository) SetRule(ctx context.Context, rule document.Rule) error {
	var err error
	if rule.Level == "" {
		_, err = r.db.ExecContext(ctx,
			"DELETE FROM document_rules WHERE folder = ? AND participant = ?", rule.Folder, rule.Participant)
	} else {
		_, err = r.db.ExecContext(ctx,
			"INSERT INTO document_rules (folder, participant, level) VALUES (?, ?, ?) "+
				"ON CONFLICT (folder, participant) DO UPDATE SET level = excluded.level",
			rule.Folder, rule.Participant, string(rule.Level))
	}
	if err != nil {
		return errorx.Wrap(err, "keep the rule")
	}
	return nil
}

// Move implements document.Repository.
func (r *Repository) Move(ctx context.Context, id, folder string) (document.Summary, error) {
	result, err := r.db.ExecContext(ctx, "UPDATE documents SET folder = nullif(?, '') WHERE id = ?", folder, id)
	if err != nil {
		return document.Summary{}, errorx.Wrap(err, "move the document")
	}
	moved, err := result.RowsAffected()
	if err != nil {
		return document.Summary{}, errorx.Wrap(err, "move the document")
	}
	if moved == 0 {
		return document.Summary{}, document.ErrUnknown
	}
	d, err := r.Get(ctx, id)
	return d.Summary, err
}

func scanFolder(row interface{ Scan(...any) error }, f *document.Folder) error {
	var created int64
	if err := row.Scan(&f.ID, &f.Name, &f.Parent, &f.Creator, &created); err != nil {
		return err
	}
	f.CreatedAt = unix(created)
	return nil
}
