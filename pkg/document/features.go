package document

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"app/pkg/hex"
)

// Edge represents a canonical first-class hex edge (river, border, wall, cliff).
// (Q, R, Dir) is always canonicalized so Dir is in 0..2 and adjacent hexes share one record.
type Edge struct {
	ID             int64   `json:"id"`
	Q              int     `json:"q"`
	R              int     `json:"r"`
	Dir            int     `json:"dir"`
	Kind           string  `json:"kind"`
	Name           string  `json:"name"`
	Width          float64 `json:"width"`
	IsLocked       bool    `json:"is_locked"`
	PropertiesJSON string  `json:"properties_json"`
}

// Vertex represents a canonical first-class hex corner (junction, outlet, marker).
// (Q, R, Corner) is canonicalized so Corner is wire slot 0 or 1 (hexg local corner 4 or 5).
type Vertex struct {
	ID             int64  `json:"id"`
	Q              int    `json:"q"`
	R              int    `json:"r"`
	Corner         int    `json:"corner"`
	Kind           string `json:"kind"`
	Name           string `json:"name"`
	PropertiesJSON string `json:"properties_json"`
}

// PointFeature represents a point of interest or settlement placed inside a hex.
type PointFeature struct {
	ID             int64   `json:"id"`
	Q              int     `json:"q"`
	R              int     `json:"r"`
	OffsetX        float64 `json:"offset_x"`
	OffsetY        float64 `json:"offset_y"`
	Kind           string  `json:"kind"`
	Name           string  `json:"name"`
	SymbolID       *int64  `json:"symbol_id"`
	LayerID        *int64  `json:"layer_id"`
	PropertiesJSON string  `json:"properties_json"`
}

// PathWaypoint is a single vertex along a path feature (road, trade route, trail).
type PathWaypoint struct {
	Q       int     `json:"q"`
	R       int     `json:"r"`
	OffsetX float64 `json:"offset_x"`
	OffsetY float64 `json:"offset_y"`
}

// PathFeature represents a multi-waypoint linear feature such as a road or trade route.
type PathFeature struct {
	ID             int64  `json:"id"`
	Kind           string `json:"kind"`
	Name           string `json:"name"`
	LayerID        *int64 `json:"layer_id"`
	WaypointsJSON  string `json:"waypoints_json"`
	PropertiesJSON string `json:"properties_json"`
}

// CanonicalizeEdge converts any (q, r, dir 0..5) into the document grid's canonical (q, r, dir 0..2).
func (d *Document) CanonicalizeEdge(q, r, dir int) (int, int, int) {
	ce := d.grid.Edge(hex.NewHex(q, r), dir)
	owner := ce.Owner()
	return owner.Q(), owner.R(), ce.Direction()
}

// CanonicalizeVertex converts any (q, r, localCorner 0..5) into the document grid's canonical (q, r, slot 0..1).
func (d *Document) CanonicalizeVertex(q, r, localCorner int) (int, int, int) {
	cv := d.grid.Vertex(hex.NewHex(q, r), localCorner)
	owner := cv.Owner()
	// hexg.Vertex.Corner() returns 4 or 5; SQLite schema stores wire slot 0 or 1.
	return owner.Q(), owner.R(), cv.Corner() - 4
}

func (d *Document) Edges() ([]Edge, error) {
	rows, err := d.db.Query(
		`SELECT id, q, r, dir, kind, name, width, is_locked, properties_json
		 FROM edges ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Edge, 0)
	for rows.Next() {
		var e Edge
		var locked int
		if err := rows.Scan(
			&e.ID, &e.Q, &e.R, &e.Dir, &e.Kind, &e.Name,
			&e.Width, &locked, &e.PropertiesJSON,
		); err != nil {
			return nil, err
		}
		e.IsLocked = locked == 1
		out = append(out, e)
	}
	return out, rows.Err()
}

// UpsertEdge canonicalizes (Q, R, Dir) and inserts or updates the edge for (q, r, dir, kind).
func (d *Document) UpsertEdge(e Edge) (Edge, error) {
	kind := normalizeEdgeKind(e.Kind)
	cq, cr, cdir := d.CanonicalizeEdge(e.Q, e.R, e.Dir)
	width := e.Width
	if width <= 0 {
		width = 1.0
	}
	props := normalizeJSON(e.PropertiesJSON, "{}")
	locked := 0
	if e.IsLocked {
		locked = 1
	}

	tx, err := d.db.Begin()
	if err != nil {
		return Edge{}, err
	}

	if _, err := tx.Exec(
		`INSERT INTO edges (q, r, dir, kind, name, width, is_locked, properties_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(q, r, dir, kind) DO UPDATE SET
		     name = excluded.name,
		     width = excluded.width,
		     is_locked = excluded.is_locked,
		     properties_json = excluded.properties_json`,
		cq, cr, cdir, kind, strings.TrimSpace(e.Name), width, locked, props,
	); err != nil {
		_ = tx.Rollback()
		return Edge{}, fmt.Errorf("upsert edge: %w", err)
	}

	var saved Edge
	var savedLocked int
	if err := tx.QueryRow(
		`SELECT id, q, r, dir, kind, name, width, is_locked, properties_json
		 FROM edges WHERE q = ? AND r = ? AND dir = ? AND kind = ?`,
		cq, cr, cdir, kind,
	).Scan(
		&saved.ID, &saved.Q, &saved.R, &saved.Dir, &saved.Kind,
		&saved.Name, &saved.Width, &savedLocked, &saved.PropertiesJSON,
	); err != nil {
		_ = tx.Rollback()
		return Edge{}, err
	}
	saved.IsLocked = savedLocked == 1

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return Edge{}, err
	}
	if err := tx.Commit(); err != nil {
		return Edge{}, err
	}
	return saved, nil
}

func (d *Document) UpdateEdge(id int64, name *string, width *float64, isLocked *bool, propertiesJSON *string) (Edge, error) {
	tx, err := d.db.Begin()
	if err != nil {
		return Edge{}, err
	}

	var e Edge
	var locked int
	if err := tx.QueryRow(
		`SELECT id, q, r, dir, kind, name, width, is_locked, properties_json FROM edges WHERE id = ?`,
		id,
	).Scan(&e.ID, &e.Q, &e.R, &e.Dir, &e.Kind, &e.Name, &e.Width, &locked, &e.PropertiesJSON); err != nil {
		_ = tx.Rollback()
		return Edge{}, err
	}
	e.IsLocked = locked == 1

	if name != nil {
		e.Name = strings.TrimSpace(*name)
	}
	if width != nil && *width > 0 {
		e.Width = *width
	}
	if isLocked != nil {
		e.IsLocked = *isLocked
	}
	if propertiesJSON != nil {
		e.PropertiesJSON = normalizeJSON(*propertiesJSON, e.PropertiesJSON)
	}

	lockedInt := 0
	if e.IsLocked {
		lockedInt = 1
	}

	if _, err := tx.Exec(
		`UPDATE edges SET name = ?, width = ?, is_locked = ?, properties_json = ? WHERE id = ?`,
		e.Name, e.Width, lockedInt, e.PropertiesJSON, id,
	); err != nil {
		_ = tx.Rollback()
		return Edge{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return Edge{}, err
	}
	if err := tx.Commit(); err != nil {
		return Edge{}, err
	}
	return e, nil
}

func (d *Document) DeleteEdge(id int64) error {
	return d.deleteByID("edges", id)
}

// ReplaceUnlockedEdgesByKind replaces all unlocked edges of the given kind in a single
// transaction, preserving any locked edges (is_locked = 1) verbatim.
// Returns (insertedOrUpdatedCount, lockedPreservedCount, error).
func (d *Document) ReplaceUnlockedEdgesByKind(kind string, edges []Edge) (int, int, error) {
	kind = normalizeEdgeKind(kind)
	tx, err := d.db.Begin()
	if err != nil {
		return 0, 0, err
	}

	type edgeKey struct {
		q, r, dir int
	}
	lockedKeys := make(map[edgeKey]struct{})
	rows, err := tx.Query(`SELECT q, r, dir FROM edges WHERE kind = ? AND is_locked = 1`, kind)
	if err != nil {
		_ = tx.Rollback()
		return 0, 0, fmt.Errorf("query locked edges: %w", err)
	}
	for rows.Next() {
		var k edgeKey
		if err := rows.Scan(&k.q, &k.r, &k.dir); err != nil {
			rows.Close()
			_ = tx.Rollback()
			return 0, 0, err
		}
		lockedKeys[k] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		_ = tx.Rollback()
		return 0, 0, err
	}
	rows.Close()

	if _, err := tx.Exec(`DELETE FROM edges WHERE kind = ? AND is_locked = 0`, kind); err != nil {
		_ = tx.Rollback()
		return 0, 0, fmt.Errorf("delete unlocked edges: %w", err)
	}

	stmt, err := tx.Prepare(
		`INSERT INTO edges (q, r, dir, kind, name, width, is_locked, properties_json)
		 VALUES (?, ?, ?, ?, ?, ?, 0, ?)
		 ON CONFLICT(q, r, dir, kind) DO UPDATE SET
		     name = excluded.name,
		     width = excluded.width,
		     properties_json = excluded.properties_json
		 WHERE edges.is_locked = 0`,
	)
	if err != nil {
		_ = tx.Rollback()
		return 0, 0, err
	}
	defer stmt.Close()

	written := 0
	for _, e := range edges {
		cq, cr, cdir := d.CanonicalizeEdge(e.Q, e.R, e.Dir)
		if _, isLocked := lockedKeys[edgeKey{cq, cr, cdir}]; isLocked {
			continue
		}
		w := e.Width
		if w <= 0 {
			w = 1.0
		}
		props := normalizeJSON(e.PropertiesJSON, "{}")
		if _, err := stmt.Exec(cq, cr, cdir, kind, strings.TrimSpace(e.Name), w, props); err != nil {
			_ = tx.Rollback()
			return 0, 0, fmt.Errorf("insert edge: %w", err)
		}
		written++
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return written, len(lockedKeys), nil
}

func (d *Document) Vertices() ([]Vertex, error) {
	rows, err := d.db.Query(
		`SELECT id, q, r, corner, kind, name, properties_json FROM vertices ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Vertex, 0)
	for rows.Next() {
		var v Vertex
		if err := rows.Scan(&v.ID, &v.Q, &v.R, &v.Corner, &v.Kind, &v.Name, &v.PropertiesJSON); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// UpsertVertex canonicalizes (Q, R, localCorner 0..5) when canonicalize is true,
// or stores canonical slot (0..1) directly when canonicalize is false.
func (d *Document) UpsertVertex(v Vertex, canonicalize bool) (Vertex, error) {
	kind := normalizeVertexKind(v.Kind)
	cq, cr, slot := v.Q, v.R, v.Corner
	if canonicalize {
		cq, cr, slot = d.CanonicalizeVertex(v.Q, v.R, v.Corner)
	} else if slot < 0 || slot > 1 {
		cq, cr, slot = d.CanonicalizeVertex(v.Q, v.R, v.Corner)
	}
	props := normalizeJSON(v.PropertiesJSON, "{}")

	tx, err := d.db.Begin()
	if err != nil {
		return Vertex{}, err
	}

	if _, err := tx.Exec(
		`INSERT INTO vertices (q, r, corner, kind, name, properties_json)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(q, r, corner, kind) DO UPDATE SET
		     name = excluded.name,
		     properties_json = excluded.properties_json`,
		cq, cr, slot, kind, strings.TrimSpace(v.Name), props,
	); err != nil {
		_ = tx.Rollback()
		return Vertex{}, fmt.Errorf("upsert vertex: %w", err)
	}

	var saved Vertex
	if err := tx.QueryRow(
		`SELECT id, q, r, corner, kind, name, properties_json
		 FROM vertices WHERE q = ? AND r = ? AND corner = ? AND kind = ?`,
		cq, cr, slot, kind,
	).Scan(&saved.ID, &saved.Q, &saved.R, &saved.Corner, &saved.Kind, &saved.Name, &saved.PropertiesJSON); err != nil {
		_ = tx.Rollback()
		return Vertex{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return Vertex{}, err
	}
	if err := tx.Commit(); err != nil {
		return Vertex{}, err
	}
	return saved, nil
}

func (d *Document) DeleteVertex(id int64) error {
	return d.deleteByID("vertices", id)
}

// ReplaceVerticesByKind replaces all vertices matching any of the provided kinds in a single transaction.
func (d *Document) ReplaceVerticesByKind(kinds []string, vertices []Vertex, canonicalize bool) (int, error) {
	tx, err := d.db.Begin()
	if err != nil {
		return 0, err
	}

	for _, kind := range kinds {
		nk := normalizeVertexKind(kind)
		if _, err := tx.Exec(`DELETE FROM vertices WHERE kind = ?`, nk); err != nil {
			_ = tx.Rollback()
			return 0, fmt.Errorf("delete vertices %q: %w", nk, err)
		}
	}

	stmt, err := tx.Prepare(
		`INSERT INTO vertices (q, r, corner, kind, name, properties_json)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(q, r, corner, kind) DO UPDATE SET
		     name = excluded.name,
		     properties_json = excluded.properties_json`,
	)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	defer stmt.Close()

	written := 0
	for _, v := range vertices {
		nk := normalizeVertexKind(v.Kind)
		cq, cr, slot := v.Q, v.R, v.Corner
		if canonicalize || slot < 0 || slot > 1 {
			cq, cr, slot = d.CanonicalizeVertex(v.Q, v.R, v.Corner)
		}
		props := normalizeJSON(v.PropertiesJSON, "{}")
		if _, err := stmt.Exec(cq, cr, slot, nk, strings.TrimSpace(v.Name), props); err != nil {
			_ = tx.Rollback()
			return 0, fmt.Errorf("insert vertex: %w", err)
		}
		written++
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return written, nil
}

func (d *Document) Points() ([]PointFeature, error) {
	rows, err := d.db.Query(
		`SELECT id, q, r, offset_x, offset_y, kind, name, symbol_id, layer_id, properties_json
		 FROM points ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]PointFeature, 0)
	for rows.Next() {
		var p PointFeature
		var symID, layerID sql.NullInt64
		if err := rows.Scan(
			&p.ID, &p.Q, &p.R, &p.OffsetX, &p.OffsetY,
			&p.Kind, &p.Name, &symID, &layerID, &p.PropertiesJSON,
		); err != nil {
			return nil, err
		}
		if symID.Valid {
			v := symID.Int64
			p.SymbolID = &v
		}
		if layerID.Valid {
			v := layerID.Int64
			p.LayerID = &v
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (d *Document) CreatePoint(p PointFeature) (PointFeature, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return PointFeature{}, errors.New("point name is required")
	}
	kind := strings.TrimSpace(p.Kind)
	if kind == "" {
		kind = "settlement"
	}
	ox := clampFloat(p.OffsetX, -1, 1)
	oy := clampFloat(p.OffsetY, -1, 1)
	props := normalizeJSON(p.PropertiesJSON, "{}")

	tx, err := d.db.Begin()
	if err != nil {
		return PointFeature{}, err
	}

	res, err := tx.Exec(
		`INSERT INTO points (q, r, offset_x, offset_y, kind, name, symbol_id, layer_id, properties_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Q, p.R, ox, oy, kind, name, p.SymbolID, p.LayerID, props,
	)
	if err != nil {
		_ = tx.Rollback()
		return PointFeature{}, fmt.Errorf("insert point: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		return PointFeature{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return PointFeature{}, err
	}
	if err := tx.Commit(); err != nil {
		return PointFeature{}, err
	}

	return PointFeature{
		ID:             id,
		Q:              p.Q,
		R:              p.R,
		OffsetX:        ox,
		OffsetY:        oy,
		Kind:           kind,
		Name:           name,
		SymbolID:       p.SymbolID,
		LayerID:        p.LayerID,
		PropertiesJSON: props,
	}, nil
}

func (d *Document) UpdatePoint(id int64, p PointFeature) (PointFeature, error) {
	tx, err := d.db.Begin()
	if err != nil {
		return PointFeature{}, err
	}

	var existing PointFeature
	var symID, layerID sql.NullInt64
	if err := tx.QueryRow(
		`SELECT id, q, r, offset_x, offset_y, kind, name, symbol_id, layer_id, properties_json
		 FROM points WHERE id = ?`,
		id,
	).Scan(
		&existing.ID, &existing.Q, &existing.R, &existing.OffsetX, &existing.OffsetY,
		&existing.Kind, &existing.Name, &symID, &layerID, &existing.PropertiesJSON,
	); err != nil {
		_ = tx.Rollback()
		return PointFeature{}, err
	}
	if symID.Valid {
		v := symID.Int64
		existing.SymbolID = &v
	}
	if layerID.Valid {
		v := layerID.Int64
		existing.LayerID = &v
	}

	if trimmed := strings.TrimSpace(p.Name); trimmed != "" {
		existing.Name = trimmed
	}
	if trimmed := strings.TrimSpace(p.Kind); trimmed != "" {
		existing.Kind = trimmed
	}
	existing.OffsetX = clampFloat(p.OffsetX, -1, 1)
	existing.OffsetY = clampFloat(p.OffsetY, -1, 1)
	existing.SymbolID = p.SymbolID
	if p.PropertiesJSON != "" {
		existing.PropertiesJSON = normalizeJSON(p.PropertiesJSON, existing.PropertiesJSON)
	}

	if _, err := tx.Exec(
		`UPDATE points SET offset_x = ?, offset_y = ?, kind = ?, name = ?, symbol_id = ?, properties_json = ?
		 WHERE id = ?`,
		existing.OffsetX, existing.OffsetY, existing.Kind, existing.Name,
		existing.SymbolID, existing.PropertiesJSON, id,
	); err != nil {
		_ = tx.Rollback()
		return PointFeature{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return PointFeature{}, err
	}
	if err := tx.Commit(); err != nil {
		return PointFeature{}, err
	}
	return existing, nil
}

func (d *Document) DeletePoint(id int64) error {
	return d.deleteByID("points", id)
}

func (d *Document) Paths() ([]PathFeature, error) {
	rows, err := d.db.Query(
		`SELECT id, kind, name, layer_id, waypoints_json, properties_json FROM paths ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]PathFeature, 0)
	for rows.Next() {
		var p PathFeature
		var layerID sql.NullInt64
		if err := rows.Scan(&p.ID, &p.Kind, &p.Name, &layerID, &p.WaypointsJSON, &p.PropertiesJSON); err != nil {
			return nil, err
		}
		if layerID.Valid {
			v := layerID.Int64
			p.LayerID = &v
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (d *Document) CreatePath(p PathFeature) (PathFeature, error) {
	kind := normalizePathKind(p.Kind)
	waypoints := strings.TrimSpace(p.WaypointsJSON)
	if !json.Valid([]byte(waypoints)) {
		return PathFeature{}, errors.New("waypoints_json must be valid JSON")
	}
	var parsed []PathWaypoint
	if err := json.Unmarshal([]byte(waypoints), &parsed); err != nil || len(parsed) < 2 {
		return PathFeature{}, errors.New("a path requires at least 2 waypoints")
	}
	props := normalizeJSON(p.PropertiesJSON, "{}")

	tx, err := d.db.Begin()
	if err != nil {
		return PathFeature{}, err
	}

	res, err := tx.Exec(
		`INSERT INTO paths (kind, name, layer_id, waypoints_json, properties_json)
		 VALUES (?, ?, ?, ?, ?)`,
		kind, strings.TrimSpace(p.Name), p.LayerID, waypoints, props,
	)
	if err != nil {
		_ = tx.Rollback()
		return PathFeature{}, fmt.Errorf("insert path: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		return PathFeature{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return PathFeature{}, err
	}
	if err := tx.Commit(); err != nil {
		return PathFeature{}, err
	}

	return PathFeature{
		ID:             id,
		Kind:           kind,
		Name:           strings.TrimSpace(p.Name),
		LayerID:        p.LayerID,
		WaypointsJSON:  waypoints,
		PropertiesJSON: props,
	}, nil
}

func (d *Document) UpdatePath(id int64, name *string, kind *string, waypointsJSON *string, propertiesJSON *string) (PathFeature, error) {
	tx, err := d.db.Begin()
	if err != nil {
		return PathFeature{}, err
	}

	var existing PathFeature
	var layerID sql.NullInt64
	if err := tx.QueryRow(
		`SELECT id, kind, name, layer_id, waypoints_json, properties_json FROM paths WHERE id = ?`,
		id,
	).Scan(&existing.ID, &existing.Kind, &existing.Name, &layerID, &existing.WaypointsJSON, &existing.PropertiesJSON); err != nil {
		_ = tx.Rollback()
		return PathFeature{}, err
	}
	if layerID.Valid {
		v := layerID.Int64
		existing.LayerID = &v
	}

	if name != nil {
		existing.Name = strings.TrimSpace(*name)
	}
	if kind != nil && strings.TrimSpace(*kind) != "" {
		existing.Kind = normalizePathKind(*kind)
	}
	if waypointsJSON != nil {
		wp := strings.TrimSpace(*waypointsJSON)
		var parsed []PathWaypoint
		if err := json.Unmarshal([]byte(wp), &parsed); err != nil || len(parsed) < 2 {
			_ = tx.Rollback()
			return PathFeature{}, errors.New("a path requires at least 2 waypoints")
		}
		existing.WaypointsJSON = wp
	}
	if propertiesJSON != nil {
		existing.PropertiesJSON = normalizeJSON(*propertiesJSON, existing.PropertiesJSON)
	}

	if _, err := tx.Exec(
		`UPDATE paths SET kind = ?, name = ?, waypoints_json = ?, properties_json = ? WHERE id = ?`,
		existing.Kind, existing.Name, existing.WaypointsJSON, existing.PropertiesJSON, id,
	); err != nil {
		_ = tx.Rollback()
		return PathFeature{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return PathFeature{}, err
	}
	if err := tx.Commit(); err != nil {
		return PathFeature{}, err
	}
	return existing, nil
}

func (d *Document) DeletePath(id int64) error {
	return d.deleteByID("paths", id)
}

func (d *Document) deleteByID(table string, id int64) error {
	var query string
	switch table {
	case "edges":
		query = `DELETE FROM edges WHERE id = ?`
	case "vertices":
		query = `DELETE FROM vertices WHERE id = ?`
	case "points":
		query = `DELETE FROM points WHERE id = ?`
	case "paths":
		query = `DELETE FROM paths WHERE id = ?`
	default:
		return fmt.Errorf("unsupported table: %s", table)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	res, err := tx.Exec(query, id)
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

func normalizeEdgeKind(k string) string {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "river", "border", "wall", "cliff":
		return strings.ToLower(strings.TrimSpace(k))
	default:
		return "river"
	}
}

func normalizeVertexKind(k string) string {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "junction", "outlet", "marker":
		return strings.ToLower(strings.TrimSpace(k))
	default:
		return "marker"
	}
}

func normalizePathKind(k string) string {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "road", "trade_route", "trail":
		return strings.ToLower(strings.TrimSpace(k))
	default:
		return "road"
	}
}

func normalizeJSON(raw, fallback string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed != "" && json.Valid([]byte(trimmed)) {
		return trimmed
	}
	return fallback
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
