// Package sqlite keeps the person's own skills in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/skill"
)

// Repository is the skill.Repository over the hub's database. No error
// of it holds a skill's words.
type Repository struct {
	db *sql.DB
}

var _ skill.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// List implements skill.Repository.
func (r *Repository) List(ctx context.Context) (_ []skill.Skill, err error) {
	// One transaction, so that no change falls between the two reads.
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("read the skills: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	bots, err := botsOf(ctx, tx, "SELECT skill, bot FROM skill_bots ORDER BY skill, bot")
	if err != nil {
		return nil, fmt.Errorf("read the bots of the skills: %w", err)
	}
	off, err := botsOf(ctx, tx, "SELECT skill, bot FROM skill_off ORDER BY skill, bot")
	if err != nil {
		return nil, fmt.Errorf("read what is turned off: %w", err)
	}
	rows, err := tx.QueryContext(ctx,
		"SELECT id, name, summary, body, sha256, kind, source_id, source_url, source_path, source_commit, source_version, "+
			"author, license, license_text, left_out, all_bots, all_off, created_at, changed_at FROM skills ORDER BY created_at, id")
	if err != nil {
		return nil, fmt.Errorf("read the skills: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	list := []skill.Skill{}
	for rows.Next() {
		var s skill.Skill
		var created, changed int64
		if err := rows.Scan(&s.ID, &s.Name, &s.Summary, &s.Body, &s.SHA256, &s.Kind, &s.Source.ID, &s.Source.URL, &s.Source.Path,
			&s.Source.Commit, &s.Source.Version, &s.Source.Author, &s.Source.License, &s.Source.LicenseText,
			&s.Source.Left, &s.AllBots, &s.AllOff, &created, &changed); err != nil {
			return nil, fmt.Errorf("read a skill: %w", err)
		}
		s.Bots, s.Off = bots[s.ID], off[s.ID]
		s.CreatedAt, s.ChangedAt = time.UnixMilli(created).UTC(), time.UnixMilli(changed).UTC()
		list = append(list, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the skills: %w", err)
	}
	return list, nil
}

// botsOf answers the bots query gives for each skill, in their order.
func botsOf(ctx context.Context, tx *sql.Tx, query string) (_ map[string][]string, err error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	bots := map[string][]string{}
	for rows.Next() {
		var id, bot string
		if err := rows.Scan(&id, &bot); err != nil {
			return nil, err
		}
		bots[id] = append(bots[id], bot)
	}
	return bots, rows.Err()
}

// Add implements skill.Repository.
func (r *Repository) Add(ctx context.Context, s skill.Skill) error {
	return r.write(ctx, "keep the skill "+s.ID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO skills (id, name, summary, body, sha256, kind, source_id, source_url, source_path, source_commit, "+
				"source_version, author, license, license_text, left_out, all_bots, created_at, changed_at) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			s.ID, s.Name, s.Summary, s.Body, s.SHA256, s.Kind, s.Source.ID, s.Source.URL, s.Source.Path, s.Source.Commit,
			s.Source.Version, s.Source.Author, s.Source.License, s.Source.LicenseText, s.Source.Left, s.AllBots,
			s.CreatedAt.UnixMilli(), s.ChangedAt.UnixMilli()); err != nil {
			return err
		}
		return choose(ctx, tx, s.ID, s.Bots)
	})
}

// Update implements skill.Repository.
func (r *Repository) Update(ctx context.Context, s skill.Skill) error {
	return r.write(ctx, "change the skill "+s.ID, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx,
			"UPDATE skills SET name = ?, summary = ?, body = ?, sha256 = ?, source_id = ?, source_url = ?, source_path = ?, "+
				"source_commit = ?, source_version = ?, author = ?, license = ?, license_text = ?, left_out = ?, "+
				"changed_at = ? WHERE id = ?",
			s.Name, s.Summary, s.Body, s.SHA256, s.Source.ID, s.Source.URL, s.Source.Path, s.Source.Commit,
			s.Source.Version,
			s.Source.Author, s.Source.License, s.Source.LicenseText, s.Source.Left, s.ChangedAt.UnixMilli(), s.ID))
	})
}

// SetTarget implements skill.Repository.
func (r *Repository) SetTarget(ctx context.Context, id string, t skill.Target) error {
	return r.write(ctx, "give the skill "+id, func(tx *sql.Tx) error {
		if err := one(tx.ExecContext(ctx, "UPDATE skills SET all_bots = ? WHERE id = ?", t.AllBots, id)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM skill_bots WHERE skill = ?", id); err != nil {
			return err
		}
		return choose(ctx, tx, id, t.Bots)
	})
}

// SetSwitches implements skill.Repository.
func (r *Repository) SetSwitches(ctx context.Context, id string, allOff bool, off []string) error {
	return r.write(ctx, "switch the skill "+id, func(tx *sql.Tx) error {
		if err := one(tx.ExecContext(ctx, "UPDATE skills SET all_off = ? WHERE id = ?", allOff, id)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM skill_off WHERE skill = ?", id); err != nil {
			return err
		}
		for _, bot := range off {
			if _, err := tx.ExecContext(ctx, "INSERT INTO skill_off (skill, bot) VALUES (?, ?)", id, bot); err != nil {
				return err
			}
		}
		return nil
	})
}

// Remove implements skill.Repository.
func (r *Repository) Remove(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM skills WHERE id = ?", id); err != nil {
		return fmt.Errorf("remove the skill %s: %w", id, err)
	}
	return nil
}

// RemoveBot implements skill.Repository.
func (r *Repository) RemoveBot(ctx context.Context, bot string) error {
	return r.write(ctx, fmt.Sprintf("forget the skills of %q", bot), func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM skill_bots WHERE bot = ?", bot); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM skill_acceptance_bots WHERE bot = ?", bot); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM skill_off WHERE bot = ?", bot)
		return err
	})
}

// References implements skill.Repository.
func (r *Repository) References(ctx context.Context) (_ []skill.Reference, err error) {
	// One transaction, so that no change falls between the two reads.
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("read the references: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	bots, err := botsOf(ctx, tx,
		"SELECT account || ' ' || org || ' ' || skill, bot FROM skill_acceptance_bots ORDER BY account, org, skill, bot")
	if err != nil {
		return nil, fmt.Errorf("read the bots of the references: %w", err)
	}
	rows, err := tx.QueryContext(ctx,
		"SELECT account, org, skill, version, all_bots, created_at FROM skill_acceptances "+
			"ORDER BY created_at, account, org, skill")
	if err != nil {
		return nil, fmt.Errorf("read the references: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	list := []skill.Reference{}
	for rows.Next() {
		var one skill.Reference
		var created int64
		if err := rows.Scan(&one.Account, &one.Org, &one.Skill, &one.Version, &one.AllBots, &created); err != nil {
			return nil, fmt.Errorf("read a reference: %w", err)
		}
		one.Bots, one.CreatedAt = bots[one.Account+" "+one.Org+" "+one.Skill], time.UnixMilli(created).UTC()
		list = append(list, one)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the references: %w", err)
	}
	return list, nil
}

// PutReference implements skill.Repository.
func (r *Repository) PutReference(ctx context.Context, ref skill.Reference) error {
	return r.write(ctx, "keep the reference to "+ref.Skill, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO skill_acceptances (account, org, skill, version, all_bots, created_at) VALUES (?, ?, ?, ?, ?, ?) "+
				"ON CONFLICT (account, org, skill) DO UPDATE SET version = excluded.version, all_bots = excluded.all_bots",
			ref.Account, ref.Org, ref.Skill, ref.Version, ref.AllBots, ref.CreatedAt.UnixMilli()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM skill_acceptance_bots WHERE account = ? AND org = ? AND skill = ?",
			ref.Account, ref.Org, ref.Skill); err != nil {
			return err
		}
		for _, bot := range ref.Bots {
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO skill_acceptance_bots (account, org, skill, bot) VALUES (?, ?, ?, ?)",
				ref.Account, ref.Org, ref.Skill, bot); err != nil {
				return err
			}
		}
		return nil
	})
}

// RemoveReference implements skill.Repository.
func (r *Repository) RemoveReference(ctx context.Context, account, org, id string) error {
	if _, err := r.db.ExecContext(ctx,
		"DELETE FROM skill_acceptances WHERE account = ? AND org = ? AND skill = ?", account, org, id); err != nil {
		return fmt.Errorf("remove the reference to %s: %w", id, err)
	}
	return nil
}

// RemoveOrganization implements skill.Repository.
func (r *Repository) RemoveOrganization(ctx context.Context, account, org string) error {
	if _, err := r.db.ExecContext(ctx,
		"DELETE FROM skill_acceptances WHERE account = ? AND org = ?", account, org); err != nil {
		return fmt.Errorf("remove the references to %s: %w", org, err)
	}
	return nil
}

func choose(ctx context.Context, tx *sql.Tx, id string, bots []string) error {
	for _, bot := range bots {
		if _, err := tx.ExecContext(ctx, "INSERT INTO skill_bots (skill, bot) VALUES (?, ?)", id, bot); err != nil {
			return err
		}
	}
	return nil
}

// one is ErrUnknown where a statement changed no skill.
func one(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err == nil && changed == 0 {
		return skill.ErrUnknown
	}
	return err
}

// write runs do in a transaction and says what was being done where it
// fails.
func (r *Repository) write(ctx context.Context, doing string, do func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("%s: %w", doing, err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := do(tx); err != nil {
		return fmt.Errorf("%s: %w", doing, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("%s: %w", doing, err)
	}
	return nil
}
