package document

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// CreateViewOptions configures a new named presentation view.
type CreateViewOptions struct {
	Slug       string
	Name       string
	IsDefault  bool
	ConfigJSON string
}

// UpdateViewOptions specifies optional fields to update on an existing view.
type UpdateViewOptions struct {
	Name       *string
	IsDefault  *bool
	ConfigJSON *string
}

func (d *Document) ViewByID(id int64) (View, error) {
	var v View
	var isDef int
	err := d.db.QueryRow(
		`SELECT id, slug, name, is_default, config_json FROM views WHERE id = ?`,
		id,
	).Scan(&v.ID, &v.Slug, &v.Name, &isDef, &v.ConfigJSON)
	if err != nil {
		return View{}, err
	}
	v.IsDefault = isDef == 1
	return v, nil
}

func (d *Document) CreateView(opts CreateViewOptions) (View, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		return View{}, errors.New("view name is required")
	}
	cfg := strings.TrimSpace(opts.ConfigJSON)
	if cfg == "" {
		cfg = `{"visible":[],"opacity":{}}`
	}
	if !json.Valid([]byte(cfg)) {
		return View{}, errors.New("config_json must be valid JSON")
	}

	tx, err := d.db.Begin()
	if err != nil {
		return View{}, err
	}

	slug := slugify(opts.Slug)
	if slug == "" {
		slug = slugify(name)
	}
	if slug == "" {
		slug = "view"
	}
	slug, err = uniqueViewSlug(tx, slug)
	if err != nil {
		_ = tx.Rollback()
		return View{}, err
	}

	isDef := 0
	if opts.IsDefault {
		isDef = 1
		if _, err := tx.Exec(`UPDATE views SET is_default = 0`); err != nil {
			_ = tx.Rollback()
			return View{}, err
		}
	}

	res, err := tx.Exec(
		`INSERT INTO views (slug, name, is_default, config_json) VALUES (?, ?, ?, ?)`,
		slug, name, isDef, cfg,
	)
	if err != nil {
		_ = tx.Rollback()
		return View{}, fmt.Errorf("insert view: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		return View{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return View{}, err
	}
	if err := tx.Commit(); err != nil {
		return View{}, err
	}

	return View{
		ID:         id,
		Slug:       slug,
		Name:       name,
		IsDefault:  opts.IsDefault,
		ConfigJSON: cfg,
	}, nil
}

func (d *Document) UpdateView(id int64, opts UpdateViewOptions) (View, error) {
	existing, err := d.ViewByID(id)
	if err != nil {
		return View{}, err
	}

	if opts.Name != nil {
		trimmed := strings.TrimSpace(*opts.Name)
		if trimmed == "" {
			return View{}, errors.New("view name cannot be empty")
		}
		existing.Name = trimmed
	}
	if opts.ConfigJSON != nil {
		cfg := strings.TrimSpace(*opts.ConfigJSON)
		if !json.Valid([]byte(cfg)) {
			return View{}, errors.New("config_json must be valid JSON")
		}
		existing.ConfigJSON = cfg
	}
	if opts.IsDefault != nil {
		existing.IsDefault = *opts.IsDefault
	}

	tx, err := d.db.Begin()
	if err != nil {
		return View{}, err
	}

	isDef := 0
	if existing.IsDefault {
		isDef = 1
		if _, err := tx.Exec(`UPDATE views SET is_default = 0 WHERE id != ?`, id); err != nil {
			_ = tx.Rollback()
			return View{}, err
		}
	}

	if _, err := tx.Exec(
		`UPDATE views SET name = ?, is_default = ?, config_json = ? WHERE id = ?`,
		existing.Name, isDef, existing.ConfigJSON, id,
	); err != nil {
		_ = tx.Rollback()
		return View{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return View{}, err
	}
	if err := tx.Commit(); err != nil {
		return View{}, err
	}
	return existing, nil
}

func (d *Document) DeleteView(id int64) error {
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM views WHERE id = ?`, id)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if affected == 0 {
		_ = tx.Rollback()
		return sql.ErrNoRows
	}
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func uniqueViewSlug(tx *sql.Tx, base string) (string, error) {
	for i := 1; i < 1000; i++ {
		candidate := base
		if i > 1 {
			candidate = fmt.Sprintf("%s_%d", base, i)
		}
		var exists int
		err := tx.QueryRow(`SELECT 1 FROM views WHERE slug = ?`, candidate).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", errors.New("could not allocate unique view slug")
}
