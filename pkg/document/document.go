package document

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	_ "modernc.org/sqlite"

	"app/pkg/hex"
)

// MapMeta holds the top-level document configuration stored in map_meta.
type MapMeta struct {
	Name             string           `json:"name"`
	Cols             int              `json:"cols"`
	Rows             int              `json:"rows"`
	ChunkSize        int              `json:"chunk_size"`
	Orientation      hex.Orientation  `json:"orientation"`
	OffsetLayout     hex.OffsetLayout `json:"offset_layout"`
	Origin           hex.Origin       `json:"origin"`
	ApothemMeters    float64          `json:"apothem_meters"`
	WrapX            bool             `json:"wrap_x"`
	WrapY            bool             `json:"wrap_y"`
	DefaultTerrain   int              `json:"default_terrain"`
	DefaultElevation float64          `json:"default_elevation"`
	CreatedAt        string           `json:"created_at"`
	UpdatedAt        string           `json:"updated_at"`
}

// CreateOptions specifies parameters for creating a new .ottomap SQLite file.
type CreateOptions struct {
	Name             string
	Cols             int
	Rows             int
	Orientation      hex.Orientation
	OffsetLayout     hex.OffsetLayout
	Origin           hex.Origin
	ApothemMeters    float64
	WrapX            bool
	WrapY            bool
	DefaultTerrain   int
	DefaultElevation float64
}

// Layer describes an entry in the layers table.
type Layer struct {
	ID              int64    `json:"id"`
	Slug            string   `json:"slug"`
	Name            string   `json:"name"`
	Kind            string   `json:"kind"`
	StorageType     string   `json:"storage_type"`
	Unit            string   `json:"unit"`
	ScaleFactor     float64  `json:"scale_factor"`
	MinValue        *float64 `json:"min_value,omitempty"`
	MaxValue        *float64 `json:"max_value,omitempty"`
	DefaultValue    float64  `json:"default_value"`
	DerivedFromJSON string   `json:"derived_from_json"`
	IsLocked        bool     `json:"is_locked"`
	SortOrder       int      `json:"sort_order"`
}

// Category describes an entry in layer_categories.
type Category struct {
	LayerID        int64  `json:"layer_id"`
	Code           int    `json:"code"`
	Domain         string `json:"domain"`
	Slug           string `json:"slug"`
	Label          string `json:"label"`
	ColorHex       string `json:"color_hex"`
	Pattern        string `json:"pattern"`
	PropertiesJSON string `json:"properties_json"`
}

// View describes a named presentation view.
type View struct {
	ID         int64  `json:"id"`
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	IsDefault  bool   `json:"is_default"`
	ConfigJSON string `json:"config_json"`
}

// Document represents an open .ottomap SQLite database.
type Document struct {
	db   *sql.DB
	path string
	meta MapMeta
	grid *hex.Grid
}

// Create creates a new .ottomap SQLite file at path and seeds the default Fantasy World preset.
func Create(path string, opts CreateOptions) (*Document, error) {
	if opts.Name == "" {
		return nil, errors.New("map name is required")
	}
	if opts.Cols <= 0 || opts.Rows <= 0 {
		return nil, errors.New("map dimensions must be positive")
	}
	if opts.Orientation == "" {
		opts.Orientation = hex.OrientationFlat
	}
	if opts.OffsetLayout == "" {
		opts.OffsetLayout = hex.DefaultOffsetLayout(opts.Orientation)
	}
	if opts.Origin == "" {
		opts.Origin = hex.OriginUpperLeft
	}
	if !opts.Origin.Valid() {
		return nil, fmt.Errorf("invalid origin: %q", opts.Origin)
	}
	if opts.ApothemMeters <= 0 {
		opts.ApothemMeters = 5000
	}

	grid, err := hex.NewGrid(hex.GridConfig{
		Cols:         opts.Cols,
		Rows:         opts.Rows,
		Orientation:  opts.Orientation,
		OffsetLayout: opts.OffsetLayout,
		WrapX:        opts.WrapX,
		WrapY:        opts.WrapY,
	})
	if err != nil {
		return nil, err
	}

	if _, err := os.Stat(path); err == nil {
		return nil, fmt.Errorf("file already exists: %s", path)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite performs best with a single writer connection per document.
	db.SetMaxOpenConns(1)

	initPragmas := []string{
		fmt.Sprintf("PRAGMA application_id = %d;", ApplicationID),
		fmt.Sprintf("PRAGMA user_version = %d;", SchemaVersion),
		"PRAGMA foreign_keys = ON;",
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
	}
	for _, p := range initPragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec %q: %w", p, err)
		}
	}

	tx, err := db.Begin()
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	if _, err := tx.Exec(schemaSQL); err != nil {
		_ = tx.Rollback()
		_ = db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	wrapX, wrapY := 0, 0
	if opts.WrapX {
		wrapX = 1
	}
	if opts.WrapY {
		wrapY = 1
	}

	_, err = tx.Exec(
		`INSERT INTO map_meta (
			id, name, cols, rows, chunk_size, orientation, offset_layout, origin,
			apothem_meters, wrap_x, wrap_y, default_terrain, default_elevation,
			created_at, updated_at
		) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		opts.Name, opts.Cols, opts.Rows, hex.ChunkSize, string(opts.Orientation),
		string(opts.OffsetLayout), string(opts.Origin), opts.ApothemMeters,
		wrapX, wrapY, opts.DefaultTerrain, opts.DefaultElevation, now, now,
	)
	if err != nil {
		_ = tx.Rollback()
		_ = db.Close()
		return nil, fmt.Errorf("insert map_meta: %w", err)
	}

	if err := seedFantasyWorldPreset(tx, opts.DefaultElevation, opts.DefaultTerrain); err != nil {
		_ = tx.Rollback()
		_ = db.Close()
		return nil, fmt.Errorf("seed preset: %w", err)
	}

	if err := tx.Commit(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("commit create: %w", err)
	}

	meta := MapMeta{
		Name:             opts.Name,
		Cols:             opts.Cols,
		Rows:             opts.Rows,
		ChunkSize:        hex.ChunkSize,
		Orientation:      opts.Orientation,
		OffsetLayout:     opts.OffsetLayout,
		Origin:           opts.Origin,
		ApothemMeters:    opts.ApothemMeters,
		WrapX:            opts.WrapX,
		WrapY:            opts.WrapY,
		DefaultTerrain:   opts.DefaultTerrain,
		DefaultElevation: opts.DefaultElevation,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	return &Document{
		db:   db,
		path: path,
		meta: meta,
		grid: grid,
	}, nil
}

// Open opens an existing .ottomap SQLite file and validates its header pragmas and metadata.
func Open(path string) (*Document, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)

	var appID int
	if err := db.QueryRow("PRAGMA application_id;").Scan(&appID); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("read application_id: %w", err)
	}
	if appID != ApplicationID {
		_ = db.Close()
		return nil, fmt.Errorf("not an ottomap file: application_id=0x%08X, want 0x%08X", appID, ApplicationID)
	}

	var version int
	if err := db.QueryRow("PRAGMA user_version;").Scan(&version); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("read user_version: %w", err)
	}
	if version != SchemaVersion {
		_ = db.Close()
		return nil, fmt.Errorf("unsupported ottomap schema version %d (want %d)", version, SchemaVersion)
	}

	for _, p := range []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
	} {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec %q: %w", p, err)
		}
	}

	var meta MapMeta
	var orientation, offsetLayout, origin string
	var wrapX, wrapY int
	err = db.QueryRow(
		`SELECT name, cols, rows, chunk_size, orientation, offset_layout, origin,
		        apothem_meters, wrap_x, wrap_y, default_terrain, default_elevation,
		        created_at, updated_at
		 FROM map_meta WHERE id = 1`,
	).Scan(
		&meta.Name, &meta.Cols, &meta.Rows, &meta.ChunkSize,
		&orientation, &offsetLayout, &origin,
		&meta.ApothemMeters, &wrapX, &wrapY, &meta.DefaultTerrain, &meta.DefaultElevation,
		&meta.CreatedAt, &meta.UpdatedAt,
	)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("load map_meta: %w", err)
	}
	meta.Orientation = hex.Orientation(orientation)
	meta.OffsetLayout = hex.OffsetLayout(offsetLayout)
	meta.Origin = hex.Origin(origin)
	meta.WrapX = wrapX == 1
	meta.WrapY = wrapY == 1

	grid, err := hex.NewGrid(hex.GridConfig{
		Cols:         meta.Cols,
		Rows:         meta.Rows,
		Orientation:  meta.Orientation,
		OffsetLayout: meta.OffsetLayout,
		WrapX:        meta.WrapX,
		WrapY:        meta.WrapY,
	})
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	return &Document{
		db:   db,
		path: path,
		meta: meta,
		grid: grid,
	}, nil
}

func (d *Document) Close() error {
	if d.db == nil {
		return nil
	}
	return d.db.Close()
}

func (d *Document) Path() string    { return d.path }
func (d *Document) Meta() MapMeta   { return d.meta }
func (d *Document) Grid() *hex.Grid { return d.grid }

func (d *Document) Layers() ([]Layer, error) {
	rows, err := d.db.Query(
		`SELECT id, slug, name, kind, storage_type, unit, scale_factor,
		        min_value, max_value, default_value, derived_from_json, is_locked, sort_order
		 FROM layers ORDER BY sort_order, id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var layers []Layer
	for rows.Next() {
		var l Layer
		var minV, maxV sql.NullFloat64
		var locked int
		if err := rows.Scan(
			&l.ID, &l.Slug, &l.Name, &l.Kind, &l.StorageType, &l.Unit, &l.ScaleFactor,
			&minV, &maxV, &l.DefaultValue, &l.DerivedFromJSON, &locked, &l.SortOrder,
		); err != nil {
			return nil, err
		}
		if minV.Valid {
			v := minV.Float64
			l.MinValue = &v
		}
		if maxV.Valid {
			v := maxV.Float64
			l.MaxValue = &v
		}
		l.IsLocked = locked == 1
		layers = append(layers, l)
	}
	return layers, rows.Err()
}

func (d *Document) LayerBySlug(slug string) (Layer, error) {
	var l Layer
	var minV, maxV sql.NullFloat64
	var locked int
	err := d.db.QueryRow(
		`SELECT id, slug, name, kind, storage_type, unit, scale_factor,
		        min_value, max_value, default_value, derived_from_json, is_locked, sort_order
		 FROM layers WHERE slug = ?`,
		slug,
	).Scan(
		&l.ID, &l.Slug, &l.Name, &l.Kind, &l.StorageType, &l.Unit, &l.ScaleFactor,
		&minV, &maxV, &l.DefaultValue, &l.DerivedFromJSON, &locked, &l.SortOrder,
	)
	if err != nil {
		return Layer{}, err
	}
	if minV.Valid {
		v := minV.Float64
		l.MinValue = &v
	}
	if maxV.Valid {
		v := maxV.Float64
		l.MaxValue = &v
	}
	l.IsLocked = locked == 1
	return l, nil
}

func (d *Document) Categories(layerID int64) ([]Category, error) {
	rows, err := d.db.Query(
		`SELECT layer_id, code, domain, slug, label, color_hex, pattern, properties_json
		 FROM layer_categories WHERE layer_id = ? ORDER BY code`,
		layerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(
			&c.LayerID, &c.Code, &c.Domain, &c.Slug, &c.Label,
			&c.ColorHex, &c.Pattern, &c.PropertiesJSON,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (d *Document) Views() ([]View, error) {
	rows, err := d.db.Query(
		`SELECT id, slug, name, is_default, config_json FROM views ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []View
	for rows.Next() {
		var v View
		var isDef int
		if err := rows.Scan(&v.ID, &v.Slug, &v.Name, &isDef, &v.ConfigJSON); err != nil {
			return nil, err
		}
		v.IsDefault = isDef == 1
		out = append(out, v)
	}
	return out, rows.Err()
}
