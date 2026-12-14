package document

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Symbol describes an embedded SVG symbol stored in the symbols table.
type Symbol struct {
	ID           int64   `json:"id"`
	Slug         string  `json:"slug"`
	Name         string  `json:"name"`
	Category     string  `json:"category"`
	SVGContent   string  `json:"svg_content"`
	DefaultScale float64 `json:"default_scale"`
	AnchorX      float64 `json:"anchor_x"`
	AnchorY      float64 `json:"anchor_y"`
}

type seedSymbol struct {
	slug         string
	name         string
	category     string
	svg          string
	defaultScale float64
	anchorX      float64
	anchorY      float64
}

var defaultSymbols = []seedSymbol{
	{
		slug:         "capital",
		name:         "Capital City",
		category:     "settlement",
		defaultScale: 1.25,
		anchorX:      0.5,
		anchorY:      0.5,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><circle cx="16" cy="16" r="12" fill="#f59e0b" stroke="#18181b" stroke-width="2.5"/><polygon points="16,6 18.9,12.2 25.6,13 20.6,17.6 22,24.2 16,20.8 10,24.2 11.4,17.6 6.4,13 13.1,12.2" fill="#18181b"/></svg>`,
	},
	{
		slug:         "city",
		name:         "City",
		category:     "settlement",
		defaultScale: 1.1,
		anchorX:      0.5,
		anchorY:      0.5,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><circle cx="16" cy="16" r="10" fill="#fef3c7" stroke="#18181b" stroke-width="2.5"/><circle cx="16" cy="16" r="4.5" fill="#18181b"/></svg>`,
	},
	{
		slug:         "town",
		name:         "Town",
		category:     "settlement",
		defaultScale: 0.95,
		anchorX:      0.5,
		anchorY:      0.5,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><circle cx="16" cy="16" r="8" fill="#fafafa" stroke="#18181b" stroke-width="2.5"/></svg>`,
	},
	{
		slug:         "village",
		name:         "Village",
		category:     "settlement",
		defaultScale: 0.85,
		anchorX:      0.5,
		anchorY:      0.5,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><polygon points="16,6 26,15 23,15 23,25 9,25 9,15 6,15" fill="#f4f4f5" stroke="#18181b" stroke-width="2.2" stroke-linejoin="round"/></svg>`,
	},
	{
		slug:         "castle",
		name:         "Castle / Keep",
		category:     "settlement",
		defaultScale: 1.15,
		anchorX:      0.5,
		anchorY:      0.55,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><path d="M7 26V10h4v4h3V10h4v4h3V10h4v16H7z" fill="#e4e4e7" stroke="#18181b" stroke-width="2.2" stroke-linejoin="round"/><rect x="13.5" y="19" width="5" height="7" rx="2.5" fill="#18181b"/></svg>`,
	},
	{
		slug:         "tower",
		name:         "Watchtower",
		category:     "settlement",
		defaultScale: 1.0,
		anchorX:      0.5,
		anchorY:      0.55,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><path d="M10 7h3v3h2V7h2v3h2V7h3v6l-2 2v11h-8V15l-2-2V7z" fill="#d4d4d8" stroke="#18181b" stroke-width="2" stroke-linejoin="round"/></svg>`,
	},
	{
		slug:         "port",
		name:         "Port / Harbor",
		category:     "settlement",
		defaultScale: 1.05,
		anchorX:      0.5,
		anchorY:      0.5,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><circle cx="16" cy="16" r="12" fill="#0ea5e9" stroke="#18181b" stroke-width="2"/><path d="M16 9v14M12 13h8M10 19a6 6 0 0 0 12 0" fill="none" stroke="#ffffff" stroke-width="2.2" stroke-linecap="round"/></svg>`,
	},
	{
		slug:         "ruins",
		name:         "Ruins",
		category:     "landmark",
		defaultScale: 1.0,
		anchorX:      0.5,
		anchorY:      0.55,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><path d="M6 25h20M9 25V12l4-2v15M17 25V15l4-3v13" fill="none" stroke="#18181b" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round"/><path d="M6 25h20M9 25V12l4-2v15M17 25V15l4-3v13" fill="none" stroke="#d4d4d8" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>`,
	},
	{
		slug:         "cave",
		name:         "Cave / Dungeon",
		category:     "landmark",
		defaultScale: 1.0,
		anchorX:      0.5,
		anchorY:      0.55,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><path d="M5 25L12 9l4 4 4-4 7 16H5z" fill="#71717a" stroke="#18181b" stroke-width="2" stroke-linejoin="round"/><path d="M12 25v-6a4 4 0 0 1 8 0v6z" fill="#18181b"/></svg>`,
	},
	{
		slug:         "temple",
		name:         "Temple / Shrine",
		category:     "landmark",
		defaultScale: 1.05,
		anchorX:      0.5,
		anchorY:      0.55,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><polygon points="16,6 27,13 5,13" fill="#fde68a" stroke="#18181b" stroke-width="2" stroke-linejoin="round"/><path d="M9 13v11M16 13v11M23 13v11M6 25h20" stroke="#18181b" stroke-width="2.5" stroke-linecap="round"/></svg>`,
	},
	{
		slug:         "mine",
		name:         "Mine",
		category:     "resource",
		defaultScale: 1.0,
		anchorX:      0.5,
		anchorY:      0.5,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><circle cx="16" cy="16" r="11" fill="#44403c" stroke="#18181b" stroke-width="2"/><path d="M10 22L22 10M12 10l10 10" stroke="#f59e0b" stroke-width="2.4" stroke-linecap="round"/></svg>`,
	},
	{
		slug:         "peak",
		name:         "Mountain Peak",
		category:     "landmark",
		defaultScale: 1.15,
		anchorX:      0.5,
		anchorY:      0.6,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><polygon points="16,5 28,26 4,26" fill="#a1a1aa" stroke="#18181b" stroke-width="2" stroke-linejoin="round"/><polygon points="16,5 20.5,13 17,11.5 14,14 11.5,13" fill="#ffffff"/></svg>`,
	},
	{
		slug:         "label",
		name:         "Region Label",
		category:     "decor",
		defaultScale: 0.7,
		anchorX:      0.5,
		anchorY:      0.5,
		svg:          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><circle cx="16" cy="16" r="4" fill="#fafafa" stroke="#18181b" stroke-width="1.8"/></svg>`,
	},
}

func seedDefaultSymbols(tx *sql.Tx) error {
	for _, s := range defaultSymbols {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO symbols (slug, name, category, svg_content, default_scale, anchor_x, anchor_y)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			s.slug, s.name, s.category, s.svg, s.defaultScale, s.anchorX, s.anchorY,
		); err != nil {
			return err
		}
	}
	return nil
}

// EnsureDefaultSymbols seeds the built-in SVG symbols if the document has none yet.
func (d *Document) EnsureDefaultSymbols() error {
	var count int
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM symbols`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	if err := seedDefaultSymbols(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (d *Document) Symbols() ([]Symbol, error) {
	rows, err := d.db.Query(
		`SELECT id, slug, name, category, svg_content, default_scale, anchor_x, anchor_y
		 FROM symbols ORDER BY category, id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Symbol, 0)
	for rows.Next() {
		var s Symbol
		if err := rows.Scan(
			&s.ID, &s.Slug, &s.Name, &s.Category, &s.SVGContent,
			&s.DefaultScale, &s.AnchorX, &s.AnchorY,
		); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d *Document) CreateSymbol(sym Symbol) (Symbol, error) {
	name := strings.TrimSpace(sym.Name)
	if name == "" {
		return Symbol{}, errors.New("symbol name is required")
	}
	svg := strings.TrimSpace(sym.SVGContent)
	if !strings.Contains(svg, "<svg") {
		return Symbol{}, errors.New("valid SVG content is required")
	}
	category := strings.TrimSpace(sym.Category)
	if category == "" {
		category = "landmark"
	}
	scale := sym.DefaultScale
	if scale <= 0 {
		scale = 1.0
	}
	anchorX := sym.AnchorX
	if anchorX == 0 && sym.AnchorY == 0 {
		anchorX = 0.5
		sym.AnchorY = 0.5
	}

	tx, err := d.db.Begin()
	if err != nil {
		return Symbol{}, err
	}

	slug := slugify(sym.Slug)
	if slug == "" {
		slug = slugify(name)
	}
	if slug == "" {
		slug = "symbol"
	}
	slug, err = uniqueSymbolSlug(tx, slug)
	if err != nil {
		_ = tx.Rollback()
		return Symbol{}, err
	}

	res, err := tx.Exec(
		`INSERT INTO symbols (slug, name, category, svg_content, default_scale, anchor_x, anchor_y)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		slug, name, category, svg, scale, anchorX, sym.AnchorY,
	)
	if err != nil {
		_ = tx.Rollback()
		return Symbol{}, fmt.Errorf("insert symbol: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		return Symbol{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return Symbol{}, err
	}

	if err := tx.Commit(); err != nil {
		return Symbol{}, err
	}

	return Symbol{
		ID:           id,
		Slug:         slug,
		Name:         name,
		Category:     category,
		SVGContent:   svg,
		DefaultScale: scale,
		AnchorX:      anchorX,
		AnchorY:      sym.AnchorY,
	}, nil
}

func (d *Document) DeleteSymbol(id int64) error {
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM symbols WHERE id = ?`, id)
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

func uniqueSymbolSlug(tx *sql.Tx, base string) (string, error) {
	for i := 1; i < 1000; i++ {
		candidate := base
		if i > 1 {
			candidate = fmt.Sprintf("%s_%d", base, i)
		}
		var exists int
		err := tx.QueryRow(`SELECT 1 FROM symbols WHERE slug = ?`, candidate).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", errors.New("could not allocate unique symbol slug")
}
