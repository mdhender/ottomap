package document

// ApplicationID is the SQLite PRAGMA application_id for .ottomap files (ASCII 'OTTM').
const ApplicationID = 0x4F54544D

// SchemaVersion is the SQLite PRAGMA user_version for .ottomap schema v1.
const SchemaVersion = 1

const schemaSQL = `
CREATE TABLE map_meta (
    id                INTEGER PRIMARY KEY CHECK (id = 1),
    name              TEXT    NOT NULL,
    cols              INTEGER NOT NULL CHECK (cols > 0),
    rows              INTEGER NOT NULL CHECK (rows > 0),
    chunk_size        INTEGER NOT NULL DEFAULT 64 CHECK (chunk_size = 64),
    orientation       TEXT    NOT NULL CHECK (orientation IN ('flat', 'pointy')),
    offset_layout     TEXT    NOT NULL CHECK (offset_layout IN ('odd-q', 'even-q', 'odd-r', 'even-r')),
    origin            TEXT    NOT NULL DEFAULT 'upper-left' CHECK (origin IN ('upper-left', 'lower-left')),
    apothem_meters    REAL    NOT NULL CHECK (apothem_meters > 0),
    wrap_x            INTEGER NOT NULL DEFAULT 0 CHECK (wrap_x IN (0, 1)),
    wrap_y            INTEGER NOT NULL DEFAULT 0 CHECK (wrap_y IN (0, 1)),
    default_terrain   INTEGER NOT NULL DEFAULT 0,
    default_elevation REAL    NOT NULL DEFAULT 100.0,
    created_at        TEXT    NOT NULL,
    updated_at        TEXT    NOT NULL
);

CREATE TABLE layers (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    slug              TEXT    NOT NULL UNIQUE,
    name              TEXT    NOT NULL,
    kind              TEXT    NOT NULL CHECK (kind IN ('data', 'derived', 'presentation')),
    storage_type      TEXT    NOT NULL CHECK (storage_type IN ('float32', 'int16', 'uint16', 'uint32', 'uint8', 'composition', 'vector')),
    unit              TEXT    NOT NULL DEFAULT '',
    scale_factor      REAL    NOT NULL DEFAULT 1.0,
    min_value         REAL,
    max_value         REAL,
    default_value     REAL    NOT NULL DEFAULT 0,
    derived_from_json TEXT    NOT NULL DEFAULT '[]',
    is_locked         INTEGER NOT NULL DEFAULT 0,
    sort_order        INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE layer_categories (
    layer_id          INTEGER NOT NULL REFERENCES layers(id) ON DELETE CASCADE,
    code              INTEGER NOT NULL,
    domain            TEXT    NOT NULL DEFAULT 'terrestrial' CHECK (domain IN ('terrestrial', 'marine', 'inland_water', 'any')),
    slug              TEXT    NOT NULL,
    label             TEXT    NOT NULL,
    color_hex         TEXT    NOT NULL,
    pattern           TEXT    NOT NULL DEFAULT '',
    properties_json   TEXT    NOT NULL DEFAULT '{}',
    PRIMARY KEY (layer_id, code),
    UNIQUE (layer_id, slug)
);

CREATE TABLE layer_chunks (
    layer_id          INTEGER NOT NULL REFERENCES layers(id) ON DELETE CASCADE,
    cx                INTEGER NOT NULL,
    cy                INTEGER NOT NULL,
    encoding          TEXT    NOT NULL CHECK (encoding IN ('raw', 'zstd', 'const')),
    data              BLOB    NOT NULL,
    lock_mask         BLOB,
    version           INTEGER NOT NULL DEFAULT 1,
    updated_at        TEXT    NOT NULL,
    PRIMARY KEY (layer_id, cx, cy)
) WITHOUT ROWID;

CREATE TABLE edges (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    q                 INTEGER NOT NULL,
    r                 INTEGER NOT NULL,
    dir               INTEGER NOT NULL CHECK (dir BETWEEN 0 AND 2),
    kind              TEXT    NOT NULL,
    name              TEXT    NOT NULL DEFAULT '',
    width             REAL    NOT NULL DEFAULT 1.0,
    is_locked         INTEGER NOT NULL DEFAULT 0,
    properties_json   TEXT    NOT NULL DEFAULT '{}',
    UNIQUE (q, r, dir, kind)
);
CREATE INDEX idx_edges_coord ON edges(q, r);

CREATE TABLE vertices (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    q                 INTEGER NOT NULL,
    r                 INTEGER NOT NULL,
    corner            INTEGER NOT NULL CHECK (corner BETWEEN 0 AND 1),
    kind              TEXT    NOT NULL,
    name              TEXT    NOT NULL DEFAULT '',
    properties_json   TEXT    NOT NULL DEFAULT '{}',
    UNIQUE (q, r, corner, kind)
);
CREATE INDEX idx_vertices_coord ON vertices(q, r);

CREATE TABLE symbols (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    slug              TEXT    NOT NULL UNIQUE,
    name              TEXT    NOT NULL,
    category          TEXT    NOT NULL,
    svg_content       TEXT    NOT NULL,
    default_scale     REAL    NOT NULL DEFAULT 1.0,
    anchor_x          REAL    NOT NULL DEFAULT 0.5,
    anchor_y          REAL    NOT NULL DEFAULT 0.5
);

CREATE TABLE points (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    q                 INTEGER NOT NULL,
    r                 INTEGER NOT NULL,
    offset_x          REAL    NOT NULL DEFAULT 0.0,
    offset_y          REAL    NOT NULL DEFAULT 0.0,
    kind              TEXT    NOT NULL,
    name              TEXT    NOT NULL,
    symbol_id         INTEGER REFERENCES symbols(id) ON DELETE SET NULL,
    layer_id          INTEGER REFERENCES layers(id) ON DELETE SET NULL,
    properties_json   TEXT    NOT NULL DEFAULT '{}'
);
CREATE INDEX idx_points_coord ON points(q, r);

CREATE TABLE paths (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    kind              TEXT    NOT NULL,
    name              TEXT    NOT NULL DEFAULT '',
    layer_id          INTEGER REFERENCES layers(id) ON DELETE SET NULL,
    waypoints_json    TEXT    NOT NULL,
    properties_json   TEXT    NOT NULL DEFAULT '{}'
);

CREATE TABLE regions (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    kind              TEXT    NOT NULL,
    name              TEXT    NOT NULL,
    parent_id         INTEGER REFERENCES regions(id) ON DELETE SET NULL,
    color_hex         TEXT    NOT NULL DEFAULT '',
    properties_json   TEXT    NOT NULL DEFAULT '{}'
);

CREATE TABLE views (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    slug              TEXT    NOT NULL UNIQUE,
    name              TEXT    NOT NULL,
    is_default        INTEGER NOT NULL DEFAULT 0,
    config_json       TEXT    NOT NULL
);

CREATE TABLE assets (
    key               TEXT PRIMARY KEY,
    mime_type         TEXT NOT NULL,
    data              BLOB NOT NULL,
    updated_at        TEXT NOT NULL
) WITHOUT ROWID;
`
