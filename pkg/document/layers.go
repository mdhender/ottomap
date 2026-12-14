package document

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var nonSlugPattern = regexp.MustCompile(`[^a-z0-9]+`)

// CreateLayerOptions configures a new user-defined layer.
type CreateLayerOptions struct {
	Slug         string
	Name         string
	Kind         string
	StorageType  string
	Unit         string
	ScaleFactor  float64
	DefaultValue float64
	Categories   []Category
}

// UpdateLayerOptions specifies optional fields to update on an existing layer.
type UpdateLayerOptions struct {
	Name     *string
	IsLocked *bool
}

func (d *Document) LayerByID(id int64) (Layer, error) {
	var l Layer
	var minV, maxV sql.NullFloat64
	var locked int
	err := d.db.QueryRow(
		`SELECT id, slug, name, kind, storage_type, unit, scale_factor,
		        min_value, max_value, default_value, derived_from_json, is_locked, sort_order
		 FROM layers WHERE id = ?`,
		id,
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

// CreateLayer inserts a new layer and any initial categories inside a single transaction.
func (d *Document) CreateLayer(opts CreateLayerOptions) (Layer, []Category, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		return Layer{}, nil, errors.New("layer name is required")
	}

	kind := opts.Kind
	if kind == "" {
		kind = "data"
	}
	storageType := opts.StorageType
	if storageType == "" {
		storageType = "uint16"
	}
	scaleFactor := opts.ScaleFactor
	if scaleFactor == 0 {
		scaleFactor = 1.0
	}

	tx, err := d.db.Begin()
	if err != nil {
		return Layer{}, nil, err
	}

	slug := slugify(opts.Slug)
	if slug == "" {
		slug = slugify(name)
	}
	if slug == "" {
		slug = "custom_layer"
	}
	slug, err = uniqueLayerSlug(tx, slug)
	if err != nil {
		_ = tx.Rollback()
		return Layer{}, nil, err
	}

	var maxOrder sql.NullInt64
	if err := tx.QueryRow(`SELECT MAX(sort_order) FROM layers`).Scan(&maxOrder); err != nil {
		_ = tx.Rollback()
		return Layer{}, nil, err
	}
	sortOrder := int(maxOrder.Int64) + 1
	if !maxOrder.Valid {
		sortOrder = 0
	}

	res, err := tx.Exec(
		`INSERT INTO layers (slug, name, kind, storage_type, unit, scale_factor, default_value, derived_from_json, sort_order)
		 VALUES (?, ?, ?, ?, ?, ?, ?, '[]', ?)`,
		slug, name, kind, storageType, opts.Unit, scaleFactor, opts.DefaultValue, sortOrder,
	)
	if err != nil {
		_ = tx.Rollback()
		return Layer{}, nil, fmt.Errorf("insert layer: %w", err)
	}
	layerID, err := res.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		return Layer{}, nil, err
	}

	createdCats := make([]Category, 0, len(opts.Categories))
	for i, c := range opts.Categories {
		code := c.Code
		if code < 0 {
			code = i
		}
		catSlug := slugify(c.Slug)
		if catSlug == "" {
			catSlug = slugify(c.Label)
		}
		if catSlug == "" {
			catSlug = fmt.Sprintf("cat_%d", code)
		}
		catSlug, err = uniqueCategorySlug(tx, layerID, catSlug)
		if err != nil {
			_ = tx.Rollback()
			return Layer{}, nil, err
		}
		domain := normalizeDomain(c.Domain)
		colorHex := normalizeColor(c.ColorHex)
		props := c.PropertiesJSON
		if props == "" {
			props = "{}"
		}
		if _, err := tx.Exec(
			`INSERT INTO layer_categories (layer_id, code, domain, slug, label, color_hex, pattern, properties_json)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			layerID, code, domain, catSlug, strings.TrimSpace(c.Label), colorHex, c.Pattern, props,
		); err != nil {
			_ = tx.Rollback()
			return Layer{}, nil, fmt.Errorf("insert category %q: %w", c.Label, err)
		}
		createdCats = append(createdCats, Category{
			LayerID:        layerID,
			Code:           code,
			Domain:         domain,
			Slug:           catSlug,
			Label:          strings.TrimSpace(c.Label),
			ColorHex:       colorHex,
			Pattern:        c.Pattern,
			PropertiesJSON: props,
		})
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return Layer{}, nil, err
	}

	if err := tx.Commit(); err != nil {
		return Layer{}, nil, err
	}

	layer := Layer{
		ID:              layerID,
		Slug:            slug,
		Name:            name,
		Kind:            kind,
		StorageType:     storageType,
		Unit:            opts.Unit,
		ScaleFactor:     scaleFactor,
		DefaultValue:    opts.DefaultValue,
		DerivedFromJSON: "[]",
		IsLocked:        false,
		SortOrder:       sortOrder,
	}
	return layer, createdCats, nil
}

// UpdateLayer updates mutable fields on a layer.
func (d *Document) UpdateLayer(id int64, opts UpdateLayerOptions) (Layer, error) {
	layer, err := d.LayerByID(id)
	if err != nil {
		return Layer{}, err
	}

	if opts.Name != nil {
		trimmed := strings.TrimSpace(*opts.Name)
		if trimmed == "" {
			return Layer{}, errors.New("layer name cannot be empty")
		}
		layer.Name = trimmed
	}
	if opts.IsLocked != nil {
		layer.IsLocked = *opts.IsLocked
	}

	locked := 0
	if layer.IsLocked {
		locked = 1
	}

	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := d.db.Begin()
	if err != nil {
		return Layer{}, err
	}
	if _, err := tx.Exec(`UPDATE layers SET name = ?, is_locked = ? WHERE id = ?`, layer.Name, locked, id); err != nil {
		_ = tx.Rollback()
		return Layer{}, err
	}
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return Layer{}, err
	}
	if err := tx.Commit(); err != nil {
		return Layer{}, err
	}
	return layer, nil
}

// DeleteLayer removes a layer and cascades to its categories and chunks.
func (d *Document) DeleteLayer(id int64) error {
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM layers WHERE id = ?`, id)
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

// CreateCategory adds a categorical entry to a layer. If cat.Code < 0, the next unused code is assigned.
func (d *Document) CreateCategory(layerID int64, cat Category) (Category, error) {
	if _, err := d.LayerByID(layerID); err != nil {
		return Category{}, err
	}
	label := strings.TrimSpace(cat.Label)
	if label == "" {
		return Category{}, errors.New("category label is required")
	}

	tx, err := d.db.Begin()
	if err != nil {
		return Category{}, err
	}

	code := cat.Code
	if code < 0 {
		var maxCode sql.NullInt64
		if err := tx.QueryRow(`SELECT MAX(code) FROM layer_categories WHERE layer_id = ?`, layerID).Scan(&maxCode); err != nil {
			_ = tx.Rollback()
			return Category{}, err
		}
		if maxCode.Valid {
			code = int(maxCode.Int64) + 1
		} else {
			code = 0
		}
	}

	slug := slugify(cat.Slug)
	if slug == "" {
		slug = slugify(label)
	}
	if slug == "" {
		slug = fmt.Sprintf("cat_%d", code)
	}
	slug, err = uniqueCategorySlug(tx, layerID, slug)
	if err != nil {
		_ = tx.Rollback()
		return Category{}, err
	}

	domain := normalizeDomain(cat.Domain)
	colorHex := normalizeColor(cat.ColorHex)
	props := cat.PropertiesJSON
	if props == "" {
		props = "{}"
	}

	if _, err := tx.Exec(
		`INSERT INTO layer_categories (layer_id, code, domain, slug, label, color_hex, pattern, properties_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		layerID, code, domain, slug, label, colorHex, cat.Pattern, props,
	); err != nil {
		_ = tx.Rollback()
		return Category{}, fmt.Errorf("insert category: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return Category{}, err
	}

	if err := tx.Commit(); err != nil {
		return Category{}, err
	}

	return Category{
		LayerID:        layerID,
		Code:           code,
		Domain:         domain,
		Slug:           slug,
		Label:          label,
		ColorHex:       colorHex,
		Pattern:        cat.Pattern,
		PropertiesJSON: props,
	}, nil
}

// UpdateCategory updates an existing category's display properties.
func (d *Document) UpdateCategory(layerID int64, code int, cat Category) (Category, error) {
	label := strings.TrimSpace(cat.Label)
	if label == "" {
		return Category{}, errors.New("category label is required")
	}
	domain := normalizeDomain(cat.Domain)
	colorHex := normalizeColor(cat.ColorHex)

	tx, err := d.db.Begin()
	if err != nil {
		return Category{}, err
	}

	var existing Category
	err = tx.QueryRow(
		`SELECT layer_id, code, domain, slug, label, color_hex, pattern, properties_json
		 FROM layer_categories WHERE layer_id = ? AND code = ?`,
		layerID, code,
	).Scan(
		&existing.LayerID, &existing.Code, &existing.Domain, &existing.Slug,
		&existing.Label, &existing.ColorHex, &existing.Pattern, &existing.PropertiesJSON,
	)
	if err != nil {
		_ = tx.Rollback()
		return Category{}, err
	}

	existing.Label = label
	existing.Domain = domain
	existing.ColorHex = colorHex
	if cat.Pattern != "" {
		existing.Pattern = cat.Pattern
	}
	if cat.PropertiesJSON != "" {
		existing.PropertiesJSON = cat.PropertiesJSON
	}

	if _, err := tx.Exec(
		`UPDATE layer_categories SET domain = ?, label = ?, color_hex = ?, pattern = ?, properties_json = ?
		 WHERE layer_id = ? AND code = ?`,
		existing.Domain, existing.Label, existing.ColorHex, existing.Pattern, existing.PropertiesJSON,
		layerID, code,
	); err != nil {
		_ = tx.Rollback()
		return Category{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return Category{}, err
	}

	if err := tx.Commit(); err != nil {
		return Category{}, err
	}
	return existing, nil
}

// DeleteCategory removes a category from a layer.
func (d *Document) DeleteCategory(layerID int64, code int) error {
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM layer_categories WHERE layer_id = ? AND code = ?`, layerID, code)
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

func slugify(s string) string {
	return strings.Trim(nonSlugPattern.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "_"), "_")
}

func normalizeDomain(d string) string {
	switch d {
	case "terrestrial", "marine", "inland_water", "any":
		return d
	default:
		return "any"
	}
}

func normalizeColor(c string) string {
	c = strings.TrimSpace(c)
	if len(c) == 7 && c[0] == '#' {
		return c
	}
	return "#6b7280"
}

func uniqueLayerSlug(tx *sql.Tx, base string) (string, error) {
	for i := 1; i < 1000; i++ {
		candidate := base
		if i > 1 {
			candidate = fmt.Sprintf("%s_%d", base, i)
		}
		var exists int
		err := tx.QueryRow(`SELECT 1 FROM layers WHERE slug = ?`, candidate).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", errors.New("could not allocate unique layer slug")
}

func uniqueCategorySlug(tx *sql.Tx, layerID int64, base string) (string, error) {
	for i := 1; i < 1000; i++ {
		candidate := base
		if i > 1 {
			candidate = fmt.Sprintf("%s_%d", base, i)
		}
		var exists int
		err := tx.QueryRow(`SELECT 1 FROM layer_categories WHERE layer_id = ? AND slug = ?`, layerID, candidate).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", errors.New("could not allocate unique category slug")
}
