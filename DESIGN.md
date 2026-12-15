# Ottomap — Software Design Document

**Status:** Draft v2  
**Date:** December 14, 2026  
**Source Documents:** [outline.md](file:///Users/wraith/Software/mdhender/otto/ottomap/outline.md), [mapping-layers.md](file:///Users/wraith/Software/mdhender/otto/ottomap/mapping-layers.md)

---

## 1. Overview & Design Philosophy

**Ottomap** is a specialized desktop-class GIS and cartographic editor for creating, editing, simulating, and printing hex-based fantasy game worlds. It is built as a **Laravel Go** web application with a high-performance client-side canvas editor and a **SQLite-backed `.ottomap` document format**.

### Core Architectural Principles

1. **Geographical data is independent of presentation.**  
   A map document stores authoritative geographical facts (elevation, terrain, biome, land cover, rivers, settlements) separately from how those facts are styled or displayed. The same `.ottomap` file can produce a player handout, a gamemaster map, a hydrological overlay, and raw data for a game engine.
2. **The geographical engine is independent of Laravel Go.**  
   All hex geometry, SQLite document I/O, procedural generation, hydrology, climate modeling, and vector PDF export live in standalone Go packages under `pkg/`. None of `pkg/` may import `go.laravel.com/*`. This lets external game engines (Olympia, T'Nyc, medieval economic simulations, CLI tools) import Ottomap's packages directly and insulates core domain logic from early-beta framework churn.
3. **Browser owns interactive editing; Go owns computation and persistence.**  
   Panning, zooming, brush strokes, selections, layer toggles, and undo/redo execute entirely in the browser at 60 fps with zero per-stroke HTTP traffic. Go handles world generation, hydrology/rainfall simulation, SQLite persistence, and vector PDF rendering via bulk binary endpoints.
4. **SQLite is the single-file document datastore (`.ottomap`).**  
   Rather than a ZIP archive of JSON and flat binary files, each `.ottomap` file is a self-contained SQLite database using a hybrid layout: **64×64 hex chunks stored as typed binary BLOBs** for dense grid layers, paired with **normalized relational tables** for vector features, layer definitions, views, and SVG symbols.
5. **One codebase, two deployment modes.**  
   The same Laravel Go application runs both as a **local single-binary desktop tool** (opening `http://127.0.0.1:<port>` with zero external services) and as a **hosted web application** (`ottomap.com`).

---

## 2. System Architecture & Technology Stack

```mermaid
flowchart TD
    subgraph Browser["Browser (Client-Side Editor)"]
        UI["React + TypeScript UI<br/>(Inertia Shell, Panels, Inspector)"]
        ED["Map Editor Controller<br/>(Tools, Selection, Undo/Redo)"]
        MEM["In-Memory Chunk Store<br/>(TypedArrays + Dirty Set)"]
        REN["Renderer<br/>(Canvas 2D / Optional WebGL 2<br/>Viewport Culling + Tile Cache)"]
        UI --> ED
        ED --> MEM
        MEM --> REN
    end

    subgraph Server["Laravel Go Application (go.laravel.com)"]
        WEB["routes/web.go<br/>(Inertia Pages, Static Assets)"]
        API["routes/api.go<br/>(Binary Chunk Sync, Compute, Export)"]
        JOBS["Concurrency & Jobs<br/>(task.Run / Queued Jobs)"]
        WEB --> API
        API --> JOBS
    end

    subgraph Engine["Framework-Independent Go Engine (pkg/)"]
        HEX["pkg/hex<br/>(Axial/Cube/Offset, Topology)"]
        DOC["pkg/document<br/>(SQLite .ottomap Reader/Writer)"]
        GEO["pkg/geography & pkg/elevation"]
        HYD["pkg/hydrology & pkg/climate"]
        EXP["pkg/cartography & pkg/export<br/>(Vector PDF, SVG, PNG)"]
    end

    DB[("marajanda.ottomap<br/>(SQLite Database)")]

    UI <-->|"Inertia (JSON)"| WEB
    MEM <-->|"Binary Chunks (octet-stream)"| API
    API --> DOC
    JOBS --> GEO
    JOBS --> HYD
    JOBS --> EXP
    DOC --> DB
    GEO --> HEX
    HYD --> HEX
    EXP --> HEX
```

### Technology Stack

| Layer | Technology | Rationale |
|---|---|---|
| Application framework | **Laravel Go** (`github.com/laravel/go`, `go.laravel.com`) | Full-stack Go built on `net/http`, fast compile times, native Inertia, queues, `task` concurrency, and pure-Go SQLite driver (`go.laravel.com/db/sqlite`). |
| Frontend bridge | **Inertia.js** | Manages application chrome, document browser, settings, and page routing without maintaining a separate SPA auth/routing layer. |
| UI framework | **React + TypeScript + Tailwind CSS + Catalyst (Headless UI)** | Ships with Laravel Go's Vite stack; uses our licensed Tailwind Catalyst & Tailwind UI components (copied into `resources/js/components/`) plus `react-resizable-panels` for dockable panes. |
| Map renderer | **Canvas 2D** (initial), **WebGL 2** (if benchmark requires) | Decoupled from React's render loop; supports viewport culling, offscreen chunk caching, and level-of-detail (LOD). |
| Document datastore | **SQLite** via `modernc.org/sqlite` (pure Go, no CGO) | Single-file ACID datastore, incremental chunk saves, cross-compiles cleanly without a C toolchain, readable by any language or CLI. |
| Procedural & GIS engine | **Go (`pkg/`)** | Reuses existing Go hex geometry and simulation code; fast numerical execution and goroutine parallelism. |
| Print & vector export | **Go (`pkg/export`)** | Deterministic vector PDF, SVG, and PNG output with exact physical dimensions (e.g., 1-inch tabletop hexes) and multipage tiling. |
| Hosting (optional) | **DigitalOcean + Caddy** | Single Go binary behind automatic TLS. |

### Inertia vs. Editor State Boundary

Inertia manages **application-level navigation** (home/document list, opening a map, export modal triggers, preferences). Once a map is open, the **Map Editor** runs an imperative TypeScript state store and `requestAnimationFrame` render loop outside React's state tree. React panels (Layer List, Hex Inspector, Palette, Status Bar) subscribe to lightweight throttled snapshots (e.g., hovered hex, active tool, selection stats) so mouse movement and brush strokes never trigger full React tree re-renders.

### Division of Execution

| Operation | Runs In | Notes |
|---|---|---|
| Pan, zoom, hit-testing | Browser | Pure math on camera transform + axial coordinates |
| Paint, brush, line, flood fill, erase | Browser | Mutates local `TypedArray` chunks; marks chunks dirty |
| Selection (hex, freehand, contiguous, by attribute) | Browser | Scans in-memory `TypedArray`s in milliseconds |
| Layer visibility, opacity, view switching | Browser | Re-composites visible cached tiles |
| Undo and redo | Browser | Compact per-stroke diff stack |
| Save / autosave dirty chunks | Browser → Go | Batched binary `PUT` written inside one SQLite transaction |
| Raise/lower/smooth/noise elevation (local brush) | Browser | Immediate visual feedback |
| Mountain ranges, coastlines, full-map noise | Go | Bulk computation; returns modified chunks |
| Slope, hillshade, drainage, flow accumulation, basins | Go | Heavy graph/grid algorithms; respects per-hex lock bitmasks |
| Rainfall & biome derivation | Go | Climate model; respects per-hex lock bitmasks |
| PDF / SVG / PNG export | Go | Vector layout, multipage tiling, registration marks |

---

## 3. Repository & Package Layout

Ottomap follows the official **Laravel Go** skeleton (`laravel new ottomap --go`) while isolating all domain packages under `pkg/`:

```text
ottomap/
├── main.go                     # Entry point: laravel.Run(bootstrap.Options())
├── go.mod
├── .env
├── bootstrap/
│   └── app.go                  # Driver registration (go.laravel.com/db/sqlite), middleware, routes
├── commands/                   # Custom CLI commands (e.g., ottomap serve, ottomap export, ottomap info)
├── database/
│   ├── migrations/             # App-level metadata DB (used only if hosted mode enables accounts/library)
│   └── seeders/
├── routes/
│   ├── web.go                  # Inertia pages (/, /maps/{id})
│   └── api.go                  # Binary chunk sync, generator triggers, export endpoints
├── app/
│   ├── http/                   # Thin HTTP handlers translating requests <-> pkg/
│   └── jobs/                   # Queued/background Go jobs (hydrology, PDF export)
├── resources/
│   └── js/
│       ├── pages/              # Inertia page components (Home, Editor)
│       ├── components/         # Catalyst & Tailwind UI components, dockable panels, toolbar, inspector, dialogs
│       ├── editor/             # Imperative editor store, tools, selection, undo/redo, chunk sync
│       └── renderer/           # Canvas 2D / WebGL 2 renderer, tile cache, LOD, SVG symbol cache
├── storage/                    # Local runtime data, temp exports, working copies
├── tests/                      # Go feature & integration tests (go test)
└── pkg/                        # ZERO dependency on go.laravel.com/*
    ├── hex/                    # Axial/cube/offset math, edge & vertex canonical keys, topology/wrapping
    ├── document/               # SQLite .ottomap schema, migrations, chunk I/O, feature CRUD, locking
    ├── geography/              # Layer definitions, attribute queries, region operations
    ├── elevation/              # Terrain sculpting, noise, slope, hillshade
    ├── hydrology/              # Pit filling, D6 drainage direction, flow accumulation, basins, rivers
    ├── climate/                # Wind, moisture, orographic rainfall, temperature, biome classification
    ├── cartography/            # Styles, named views, label placement, contour extraction
    └── export/                 # Vector PDF (with tiling), SVG, PNG, and game-engine data exporters
```

> **Hard dependency rule:** `go list -f '{{.Imports}}' ./pkg/...` must never include `go.laravel.com/...`. Enforce this in CI / `go test`.

---

## 4. Hexagonal Geometry & Coordinate System

### Coordinate Representations

- **Internal computation:** **Axial coordinates `(q, r)`** with implicit cube coordinate `s = -q - r`. Distance, rings, spirals, line drawing, and flood fill operate in cube space.
- **Map boundaries & storage:** **Offset coordinates `(col, row)`** (`0 <= col < cols`, `0 <= row < rows`) define the rectangular map grid, user-facing coordinate labels, and chunk addressing.
  - Flat-top maps use `odd-q` or `even-q` offset layout.
  - Pointy-top maps use `odd-r` or `even-r` offset layout.
  - Default coordinate origin is **upper-left** (`(0, 0)` at top-left), configurable per map.
- **Wrapping (Topology):** Optional `wrap_x` (cylindrical world) and `wrap_y` (toroidal world) flags are handled inside `pkg/hex.Grid.Neighbors(q, r)` so hydrology, climate, flood fill, and rendering all respect map wrapping consistently.

### Scale Decoupling

Geographical scale is strictly decoupled from display and print scale:
- **Map metadata** stores `apothem_meters` (e.g., `5000.0` m = 10 km across flat-to-flat).
- **Screen rendering** uses a camera scale in `pixels / apothem`.
- **Printing** uses a physical scale in `mm / apothem` (e.g., `12.7 mm` apothem = exact 1-inch tabletop hexes).

### First-Class Topological Entities

Rivers, walls, cliffs, and political borders sit *between* hexes, not inside them. To prevent inconsistencies where adjacent hexes disagree on whether a river separates them, Ottomap assigns every **edge** and **vertex** a single **canonical address**:

| Entity | Canonical Key | Semantics |
|---|---|---|
| **Hex** | `(q, r)` | Cell holding dense layer values (elevation, terrain, biome, etc.) |
| **Edge** | `(q, r, dir)` where `dir ∈ {0, 1, 2}` | Each hex canonically owns 3 of its 6 edges (e.g., E, SE, SW for pointy-top; NE, SE, S for flat-top). The other 3 edges are addressed via the adjacent neighbor hex. Both neighbors resolve to the exact same edge key. |
| **Vertex** | `(q, r, corner)` where `corner ∈ {0, 1}` | Each hex canonically owns 2 of its 6 vertices (e.g., N and S for pointy-top; E and W for flat-top). River junctions and drainage outlets attach here. |
| **Point** | `id` + `(q, r, offset_x, offset_y)` | Belongs to a hex `(q, r)` while storing normalized graphical offsets `[-1, 1]` within the hex for precise symbol placement (cities, mines, ruins). |
| **Path** | `id` + ordered list of hex/edge/point waypoints | Roads, trade routes, trails. |
| **Region** | `id` + membership (chunked region-ID layer or hex set) | Kingdoms, provinces, watersheds. |

---

## 5. SQLite Datastore Design (`.ottomap` File Format)

### Why SQLite Instead of ZIP

Replacing the ZIP archive with a **SQLite database file** (`.ottomap`, modeled after SQLite's "Application File Format" pattern used by GeoPackage `.gpkg` and Fossil) provides major advantages:

1. **Incremental saves & ACID transactions:** Editing 200 hexes updates only 1–2 chunks inside a single SQLite transaction instead of re-compressing and rewriting a 30 MB ZIP archive.
2. **Crash safety:** SQLite's WAL/rollback journal prevents corrupt documents on power loss or crash.
3. **Zero-CGO pure Go:** `modernc.org/sqlite` (also used by `go.laravel.com/db/sqlite`) compiles cleanly everywhere and lets external Go game engines read `.ottomap` files directly without unpacking anything.
4. **Native queryability & tooling:** Standard `sqlite3` CLI or any language with SQLite bindings can inspect metadata, query settlements/rivers, or script batch transformations.
5. **Single-file portability:** A `.ottomap` file remains a single portable file that users can email, version, back up, or open in a CLI tool.

### Critical Scaling Design: Chunked Binary BLOBs + Relational Features

A naive relational schema with one row per `(hex, layer)` would create **10,000,000 rows** for a 1,000 × 1,000 map with 10 layers — causing multi-hundred-MB bloat and slow scans.

Instead, Ottomap uses a **hybrid storage architecture**:

- **Dense hex layers** are tiled into fixed **64 × 64 hex chunks** (`4,096` hexes per chunk, indexed by `(cx, cy)` where `cx = col >> 6`, `cy = row >> 6`, local index `idx = (row & 63) * 64 + (col & 63)`).
  - A 1,000 × 1,000 map is only `16 × 16 = 256` chunks per layer.
  - Each chunk stores a packed little-endian typed array (`float32`, `int16`, `uint16`, `uint8`, or `bitmask`), optionally zstd-compressed.
  - Each chunk also stores an optional **512-byte `lock_mask` BLOB** (1 bit per hex in the 64×64 chunk) to lock hand-edited values against regeneration.
  - The browser's `TypedArray` buffers match the chunk layout 1:1, allowing direct binary streaming with zero JSON serialization overhead.
- **Sparse/vector features & metadata** (edges, vertices, points, paths, regions, layer definitions, palettes, views, embedded SVG symbols) are stored in standard normalized SQLite tables with indexes.

### Storage Budget (1,000 × 1,000 Hex Map = 1,000,000 Hexes)

| Layer | Type | Bytes/Hex | Raw Size | Typical zstd Size |
|---|---|---:|---:|---:|
| Elevation | `float32` | 4 | 4.0 MB | ~1.8 MB |
| Terrain | `uint16` | 2 | 2.0 MB | ~0.3 MB |
| Biome | `uint16` | 2 | 2.0 MB | ~0.3 MB |
| Land cover | `uint16` | 2 | 2.0 MB | ~0.4 MB |
| Temperature | `int16` (0.1°C) | 2 | 2.0 MB | ~0.6 MB |
| Precipitation | `uint16` (mm) | 2 | 2.0 MB | ~0.7 MB |
| Drainage dir | `uint8` | 1 | 1.0 MB | ~0.4 MB |
| Flow accum | `uint32` | 4 | 4.0 MB | ~1.2 MB |
| Drainage basin | `uint32` | 4 | 4.0 MB | ~0.5 MB |
| Lock masks (sparse, only stored when non-zero) | `1 bit` | 0.125 | ≤ 0.125 MB/layer | negligible |
| **Total (9 dense layers)** | | **23 B** | **~23 MB** | **~6–8 MB** |

### File Identification & Pragmas

Every `.ottomap` file sets:
```sql
PRAGMA application_id = 0x4F54544D; -- ASCII 'OTTM'
PRAGMA user_version   = 1;          -- Schema version for pkg/document migrations
PRAGMA foreign_keys   = ON;
```
During active editing on disk, `PRAGMA journal_mode = WAL;` is used for fast concurrent reads/writes. Before exporting/downloading a standalone `.ottomap` file, the server runs `PRAGMA wal_checkpoint(TRUNCATE); PRAGMA journal_mode = DELETE;` so the resulting single file is completely self-contained without sidecar `-wal`/`-shm` files.

### SQLite Schema (v1)

```sql
-- 1. Map metadata (single row, id = 1)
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

-- 2. Layer registry (data, derived, presentation)
CREATE TABLE layers (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    slug              TEXT    NOT NULL UNIQUE,
    name              TEXT    NOT NULL,
    kind              TEXT    NOT NULL CHECK (kind IN ('data', 'derived', 'presentation')),
    storage_type      TEXT    NOT NULL CHECK (storage_type IN ('float32', 'int16', 'uint16', 'uint32', 'uint8', 'composition', 'vector')),
    unit              TEXT,                -- e.g., 'm', '°C', 'mm/year', '%'
    scale_factor      REAL    DEFAULT 1.0, -- e.g., 0.1 for int16 temperature
    min_value         REAL,
    max_value         REAL,
    default_value     REAL    DEFAULT 0,
    derived_from_json TEXT,                -- JSON dependency list & generator parameters
    is_locked         INTEGER NOT NULL DEFAULT 0,
    sort_order        INTEGER NOT NULL DEFAULT 0
);

-- 3. User-defined categorical values (terrain, biomes, land cover, land use, soil, geology, custom)
CREATE TABLE layer_categories (
    layer_id          INTEGER NOT NULL REFERENCES layers(id) ON DELETE CASCADE,
    code              INTEGER NOT NULL,    -- Stored in chunk uint16/uint8 or composition arrays
    domain            TEXT    NOT NULL DEFAULT 'terrestrial' CHECK (domain IN ('terrestrial', 'marine', 'inland_water', 'any')),
    slug              TEXT    NOT NULL,
    label             TEXT    NOT NULL,
    color_hex         TEXT    NOT NULL,    -- e.g., '#7cb342'
    pattern           TEXT,                -- Optional pattern/hatch identifier
    properties_json   TEXT    NOT NULL DEFAULT '{}', -- Game-specific metadata (movement cost, fertility, etc.)
    PRIMARY KEY (layer_id, code),
    UNIQUE (layer_id, slug)
);

-- 4. Dense hex layer chunks (64x64 = 4,096 hexes per chunk)
CREATE TABLE layer_chunks (
    layer_id          INTEGER NOT NULL REFERENCES layers(id) ON DELETE CASCADE,
    cx                INTEGER NOT NULL,
    cy                INTEGER NOT NULL,
    encoding          TEXT    NOT NULL CHECK (encoding IN ('raw', 'zstd', 'const')),
    data              BLOB    NOT NULL,    -- Packed little-endian array, composition stream, or constant value
    lock_mask         BLOB,                -- NULL if no locked hexes; otherwise 512-byte bitset (or zstd)
    version           INTEGER NOT NULL DEFAULT 1,
    updated_at        TEXT    NOT NULL,
    PRIMARY KEY (layer_id, cx, cy)
) WITHOUT ROWID;

-- 5. First-class canonical edges (rivers, walls, cliffs, borders)
CREATE TABLE edges (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    q                 INTEGER NOT NULL,
    r                 INTEGER NOT NULL,
    dir               INTEGER NOT NULL CHECK (dir BETWEEN 0 AND 2),
    kind              TEXT    NOT NULL,    -- 'river', 'wall', 'cliff', 'border'
    name              TEXT,
    width             REAL    DEFAULT 1.0, -- e.g., river discharge order / visual width
    is_locked         INTEGER NOT NULL DEFAULT 0,
    properties_json   TEXT    NOT NULL DEFAULT '{}',
    UNIQUE (q, r, dir, kind)
);
CREATE INDEX idx_edges_coord ON edges(q, r);

-- 6. First-class canonical vertices (river junctions, drainage outlets)
CREATE TABLE vertices (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    q                 INTEGER NOT NULL,
    r                 INTEGER NOT NULL,
    corner            INTEGER NOT NULL CHECK (corner BETWEEN 0 AND 1),
    kind              TEXT    NOT NULL,    -- 'junction', 'outlet', 'marker'
    name              TEXT,
    properties_json   TEXT    NOT NULL DEFAULT '{}',
    UNIQUE (q, r, corner, kind)
);
CREATE INDEX idx_vertices_coord ON vertices(q, r);

-- 7. Embedded SVG symbol library
CREATE TABLE symbols (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    slug              TEXT    NOT NULL UNIQUE,
    name              TEXT    NOT NULL,
    category          TEXT    NOT NULL,    -- 'settlement', 'landmark', 'resource', 'decor'
    svg_content       TEXT    NOT NULL,
    default_scale     REAL    NOT NULL DEFAULT 1.0,
    anchor_x          REAL    NOT NULL DEFAULT 0.5,
    anchor_y          REAL    NOT NULL DEFAULT 0.5
);

-- 8. Point features (cities, mines, ruins, towers)
CREATE TABLE points (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    q                 INTEGER NOT NULL,
    r                 INTEGER NOT NULL,
    offset_x          REAL    NOT NULL DEFAULT 0.0, -- Normalized [-1, 1] within hex
    offset_y          REAL    NOT NULL DEFAULT 0.0,
    kind              TEXT    NOT NULL,
    name              TEXT    NOT NULL,
    symbol_id         INTEGER REFERENCES symbols(id) ON DELETE SET NULL,
    layer_id          INTEGER REFERENCES layers(id) ON DELETE SET NULL,
    properties_json   TEXT    NOT NULL DEFAULT '{}'
);
CREATE INDEX idx_points_coord ON points(q, r);

-- 9. Path features (roads, trade routes, trails)
CREATE TABLE paths (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    kind              TEXT    NOT NULL,    -- 'road', 'trade_route', 'trail'
    name              TEXT,
    layer_id          INTEGER REFERENCES layers(id) ON DELETE SET NULL,
    waypoints_json    TEXT    NOT NULL,    -- Ordered [{q, r, offset_x, offset_y}, ...]
    properties_json   TEXT    NOT NULL DEFAULT '{}'
);

-- 10. Regions (kingdoms, provinces, watersheds)
CREATE TABLE regions (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    kind              TEXT    NOT NULL,    -- 'kingdom', 'province', 'watershed'
    name              TEXT    NOT NULL,
    parent_id         INTEGER REFERENCES regions(id) ON DELETE SET NULL,
    color_hex         TEXT,
    properties_json   TEXT    NOT NULL DEFAULT '{}'
);

-- 11. Named presentation views (Physical, Ecological, Political, Player, GM, Hydrological)
CREATE TABLE views (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    slug              TEXT    NOT NULL UNIQUE,
    name              TEXT    NOT NULL,
    is_default        INTEGER NOT NULL DEFAULT 0,
    config_json       TEXT    NOT NULL     -- Layer visibility, opacity, ordering, style overrides
);

-- 12. Auxiliary binary assets (e.g., preview.png, custom decorative artwork)
CREATE TABLE assets (
    key               TEXT PRIMARY KEY,
    mime_type         TEXT NOT NULL,
    data              BLOB NOT NULL,
    updated_at        TEXT NOT NULL
) WITHOUT ROWID;
```

> **Note on `encoding` policy:**
> - **Unpainted/uniform chunks** use `encoding = 'const'` (or are omitted, falling back to `layers.default_value`). A brand-new 1M-hex map takes **< 100 KB on disk**.
> - **Active editing** writes **`encoding = 'raw'`** (uncompressed) for sub-millisecond SQLite WAL commits and zero-copy unpacking into browser `TypedArray`s.
> - **Compaction / Export** runs a `compact` pass converting `raw` chunks to **`encoding = 'zstd'`** (shrinking a 1M-hex map to ~6–8 MB) and checkpointing WAL into a single portable file.
>
> **Note on `storage_type = 'composition'` (Fractional / Mixed Land Cover):**  
> Regional-scale hexes (e.g., 10 km across) often contain a mixture of land covers (e.g., 45% deciduous forest, 20% grassland, 15% cropland, 10% shrubland, 5% wetland, 3% exposed rock, 2% built-up). A `composition` chunk stores a compact packed binary stream per 64×64 chunk: `[count:uint8, (code:uint16, weight:uint8)...]` for each hex (weights sum to 100 or 255). The paired categorical `land_cover` layer caches the dominant code per hex so the renderer stays fast at 60 fps while the Hex Inspector and game engines have full fractional breakdowns.

---

## 5.1 Default Geographical Layer Model

Based on [mapping-layers.md](file:///Users/wraith/Software/mdhender/otto/ottomap/mapping-layers.md), Ottomap ships with a default **Fantasy World** layer preset that cleanly separates four orthogonal concepts across both **terrestrial** and **marine** domains:

| Layer | Question Answered | Timescale | Default Storage | Examples |
|---|---|---|---|---|
| **Terrain** | What is the land/seafloor *shaped like*? | Geological | `uint16` | *Marine:* Deep sea, Continental shelf, Coastal shallows. *Inland:* Lake. *Terrestrial:* Plains, Rolling hills, Rugged hills, Mountains, High mountains, Plateau, Depression. |
| **Biome** | What natural ecosystem *could* the climate support? | Climatic | `uint16` | *Terrestrial:* Tropical rainforest, Savanna, Temperate deciduous forest, Boreal forest, Desert, Tundra. *Marine:* Polar marine, Temperate/Tropical coastal, Estuarine, Open ocean, Upwelling, Deep ocean. |
| **Land cover** (Natural & Current) | What *actually covers* the surface today? | Ecological / Turn | `uint16` (dominant) + optional `composition` (%) | *Terrestrial:* Dense forest, Open woodland, Shrubland, Grassland, Cropland, Pasture, Bare soil, Exposed rock, Wetland, Snow/ice, Built-up. *Marine:* Open water, Sea ice, Kelp, Coral reef, Sand/mud. |
| **Land use** | What are *people doing* with the land? | Historical / Turn | `uint16` | Unused wilderness, Wheat cultivation, Fallow, Sheep/common grazing, Managed forestry, Hunting preserve, Quarrying, Coastal fishing. |

Underlying continuous numeric layers are retained alongside classifications for simulation and economic modeling:
- **Elevation / Bathymetry** (`float32`, meters; negative below sea level)
- **Local relief** (`float32`, meters; derived from neighborhood elevation range)
- **Slope** (`float32`, degrees) and **Hillshade** (`uint8`)
- **Coastal proximity** (`uint16`, hexes/km to ocean — independent of continental shelf width)
- **Mean annual temperature** (`int16`, 0.1°C) and **Annual precipitation** (`uint16`, mm/year)
- **Soil fertility** (`uint8`, 0–100 or `float32`, 0.0–1.0)
- **Drainage direction** (`uint8`), **Flow accumulation** (`uint32`), **Drainage basin** (`uint32`)

**Rendering convention for the default Player view:** Use **current land cover** for base color, **terrain + elevation** for shaded relief/hillshade, and **land use** for symbols and overlays; keep **biome** hidden by default (visible in the Ecological view and always inspectable in the Hex Inspector).

---

## 6. Editor Architecture & Client-Server Protocol

### Desktop-Class UI Layout

| Area | Contents |
|---|---|
| **Menu bar** | File (New, Open, Save, Download `.ottomap`), Edit (Undo, Redo, Cut/Copy/Paste, Select by Attribute), View (Named Views, Zoom, Grid/Coords), Map (Properties, Custom Layers), Generate (Elevation, Hydrology, Climate), Export (PDF, SVG, PNG, Game Data) |
| **Toolbar** | Select, Pencil, Brush (adjustable hex radius), Flood Fill, Line, Rectangle, Eraser, Eyedropper, Measure, Elevation tools, Feature placement (River, Road, Point) |
| **Left panel** | Layers (Data, Derived, Presentation) with visibility toggles, opacity sliders, drag-to-reorder, lock toggles, and Named View selector |
| **Center** | Zoomable, pannable map canvas with minimap/scale bar overlay |
| **Right panel** | **Hex Inspector** (shows *all* known data, derived values, edges, points, and lock status for the selected hex regardless of visible layers) + **Editing Palette** for the active layer |
| **Bottom status bar** | Axial `(q, r)` & Offset `(col, row)` coordinates, elevation, active layer value, selection count & stats, zoom percentage, save status |

### UI Component Strategy (Tailwind Catalyst + Headless UI)

- **Primary kit:** Copy needed **Tailwind Catalyst** and **Tailwind UI** components (built on `@headlessui/react` v2 and `motion`) from the local licensed Tailwind installation into `resources/js/components/ui/`, wiring Catalyst's `Link` component directly to Inertia's `<Link>`.
- **Desktop-editor primitives:** Supplement Catalyst with `react-resizable-panels` for dockable/resizable sidebars, styled native `<input type="range">` controls for high-frequency sliders (layer opacity, brush radius, elevation strength), and thin custom Tailwind components for toolbar toggle buttons, tooltips, and canvas context menus.
- **Density:** Apply compact spacing tokens inside editor panels (Layers, Hex Inspector, Palette, Status Bar) while keeping standard Catalyst spacing in dialogs and the document home screen.
- **Consistency rule:** Do not mix Radix UI / `shadcn/ui` alongside Headless UI.

### Client-Side Data & Binary Sync Protocol

To keep editing instant even on 1M-hex maps:
- **Initial load:** Inertia renders the Editor page with `map_meta`, `layers`, `layer_categories`, `views`, and `symbols` metadata.
- **Chunk streaming:** The browser requests visible (or all) chunks for active layers via binary HTTP:
  - `GET /api/maps/{mapId}/layers/{layerId}/chunks?cx0=0&cy0=0&cx1=15&cy1=15`
  - Returns a compact binary frame (`[cx:uint16, cy:uint16, encoding:uint8, dataLen:uint32, data, lockLen:uint32, lockMask]...`) unpacked directly into JS `TypedArray`s (`Float32Array`, `Uint16Array`, `Uint8Array`).
- **Incremental save:** Edited chunks are added to a `dirtyChunks` set. On Save (or periodic autosave in local mode), the browser sends only dirty chunks via `PUT /api/maps/{mapId}/chunks` (`application/octet-stream`), and Go commits all of them in a single SQLite transaction.
- **Vector features:** Edges, vertices, points, paths, and regions are synced via standard JSON REST endpoints (`/api/maps/{mapId}/features/...`).

### Undo & Redo

Undo/redo lives in the browser using a **compact diff-based command stack**:
- A brush stroke painting 500 hexes records `{ layerId, indices: Uint32Array, before: TypedArray, after: TypedArray }` (~4 KB in memory) rather than copying whole layers.
- Undoing or redoing applies the inverse diff directly to the in-memory `TypedArray`s, marks affected chunks dirty for both rendering and saving, and executes in < 1 ms.

### Attribute Querying ("Select by Attribute")

Because dense layers reside in contiguous `TypedArray`s in the browser, compound geographical queries such as:
```text
Elevation 200–800 m AND Precipitation > 1,000 mm AND Terrain IN (Plains, Hills) AND Land Cover = Grassland
```
evaluate directly in TypeScript over the active chunk arrays (producing a `Uint8Array` selection bitmask) in **~5–15 ms for 1,000,000 hexes** with zero server round-trip. Bulk edits ("Set selected Land Cover → Woodland") apply immediately and push a single undoable command.

---

## 7. Rendering & Performance Strategy

### Multi-Pass Vector-First Pipeline

Even though Milestone 1 renders solid colors, the renderer is structured around ordered vector/tile passes:

1. Base terrain color
2. Biome tint
3. Land cover pattern
4. Hillshade (computed from elevation gradient + light azimuth/altitude)
5. Rivers (edges) and roads (paths)
6. Political boundaries (edges / region contours)
7. SVG symbols (points)
8. Labels (place names, coordinates)
9. Hex outlines
10. Selection & hover highlighting

### Scaling to 1,000,000+ Hexes

- **Viewport culling:** Convert viewport screen corners to offset `(col, row)` bounds; iterate only over visible chunks and hexes.
- **Offscreen chunk tile caching:** Each 64×64 chunk is rasterized into an `OffscreenCanvas` (or `ImageBitmap`) cache for the base terrain/biome/hillshade passes. Panning and zooming composite cached tiles; painting a hex invalidates only the touched chunk(s).
- **Level-of-Detail (LOD):**
  - *Close zoom (hex radius ≥ 16 px):* Full detail — outlines, coordinate labels, SVG symbols, patterns, place names.
  - *Medium zoom (hex radius 4–15 px):* Suppress hex outlines and coordinate labels; keep major settlements and rivers.
  - *Far zoom (hex radius < 4 px):* Render directly from downsampled chunk bitmaps (1–4 px per hex) so the entire 1,000 × 1,000 world renders smoothly at 60 fps.
- **Benchmark Gate (Milestone 3):** Before building advanced tools, benchmark a synthetic 1,000 × 1,000 hex map on an M4 MacBook Air measuring pan/zoom frame time, brush stroke latency, and memory usage. If Canvas 2D + chunk tile caching cannot hold 60 fps, swap only `resources/js/renderer/` to **WebGL 2 instanced hex rendering** without changing the editor or backend.

---

## 8. Procedural Generation, Hydrology & Lock Protection

All heavy geographical simulations live in `pkg/elevation`, `pkg/hydrology`, and `pkg/climate`, invoked from Laravel Go via `task.Run` (or queued jobs for very large maps).

### Derived Layer Dependency Graph

```mermaid
flowchart TD
    GEO[Geology & Tectonics] --> EL[Elevation / Bathymetry]
    EL --> LR[Local Relief & Slope]
    EL --> HS[Hillshade]
    LR --> TR[Terrain<br/>Marine / Inland / Terrestrial]
    EL --> CL[Climate<br/>Temp & Precipitation]
    EL --> HY[Hydrology & Ocean Connectivity<br/>Drainage, Basins, Rivers]
    CL --> HY
    CL --> BM[Biome]
    HY --> BM
    GEO --> SO[Soils & Fertility]
    CL --> SO
    TR --> NLC[Natural Land Cover]
    BM --> NLC
    SO --> NLC
    HY --> NLC
    NLC --> CLC[Current Land Cover<br/>Dominant + Fractional %]
    CIV[Civilization & History] --> LU[Land Use]
    CIV --> CLC
    LU --> CLC
```

> **Ocean connectivity rule:** Whether a below-sea-level hex belongs to the ocean is determined by **hydrological connectivity** (flood-fill from map ocean outlets/edges), not `elevation < 0` alone. This allows enclosed below-sea-level depressions to remain dry terrestrial basins or become inland lakes.

### Protecting Hand Edits (Per-Hex Lock Bitmask)

Every dense layer chunk carries a `lock_mask` (1 bit per hex). When a user manually edits a derived value (or explicitly locks a hex/region), its lock bit is set. Whenever a generator runs:
1. Locked hexes retain their existing values verbatim.
2. Downstream algorithms (e.g., drainage routing or biome classification) treat locked values as fixed boundary conditions rather than overwriting them.
3. The Go engine writes updated chunks into the `.ottomap` SQLite DB inside a transaction and returns the list of modified `(layer_id, cx, cy, version)` keys so the browser refreshes only changed chunks.

---

## 9. Printing & Export

Printing is a first-class backend capability in `pkg/export`:

- **Formats:** Vector **PDF**, **SVG**, and high-DPI **PNG**.
- **Paper & Layout:** US Letter, Legal, A4, A3, and custom dimensions; portrait and landscape orientation.
- **Scale modes:**
  - *Fit to page* (single sheet).
  - *Fixed physical hex size* (e.g., exact 1.0 inch / 25.4 mm flat-to-flat for tabletop play), automatically computing a **multipage tiled grid**.
- **Print furniture:** Configurable tile overlap, registration/crop marks, tile index labels (e.g., `Row 2, Col 3`), map title block, legend (auto-generated from `layer_categories` & `symbols`), and geographical scale bar.
- **Game engine export:** Because `.ottomap` is already SQLite, Go game engines can import `pkg/document` directly. Optional CLI/UI exporters can also emit JSON or flat binary dumps for non-Go engines.

---

## 10. Deployment Modes

### 1. Local Application (Primary Developer / Offline Workflow)

- Built as a single Go executable (`ottomap`) using `go:embed` for compiled Vite frontend assets.
- Uses `go.laravel.com/db/sqlite` (`modernc.org/sqlite`) — **no PostgreSQL, no Redis, no Docker required**.
- Running `ottomap [file.ottomap]` starts the local Laravel Go HTTP server on `127.0.0.1:8742` (or an available ephemeral port), opens the user's default browser, and reads/writes `.ottomap` files directly on the local filesystem.
- Also exposes CLI subcommands (`ottomap info`, `ottomap export-pdf`, `ottomap generate`) via Laravel Go's `commands/` package.

### 2. Hosted Application (`ottomap.com`)

- Deployed as a standard Laravel Go service behind Caddy on DigitalOcean.
- **Phase 1 (Stateless/Accountless — Milestone 10):** Users create a new map or upload an existing `.ottomap` file into an ephemeral server working directory (`storage/`), edit in the browser, run server-side generators/PDF exports, and download the updated `.ottomap` file.
- **Phase 2 (Optional Accounts & Cloud Library — Milestone 11):** Enable Laravel Go's built-in authentication, database models, and S3-compatible `storage` driver without changing the editor or `pkg/`.

---

## 11. Implementation Roadmap

| Milestone | Deliverable | Key Verification |
|---|---|---|
| **1. Skeleton & SQLite Foundation** | Scaffold Laravel Go app (`go.laravel.com/db/sqlite` + Inertia + React + Tailwind + Catalyst/Headless UI); implement `pkg/hex` and `pkg/document` SQLite schema v1 + chunk read/write + `pkg/` isolation test. | `go test ./pkg/...` passes; creates and reopens a valid `.ottomap` SQLite file with `application_id = 'OTTM'`. |
| **2. Editor Shell & New Map** | Dockable desktop-class layout (menu, toolbar, panels, inspector, status bar) and New Map dialog (dimensions, orientation, apothem, wrapping, defaults). | Creates `.ottomap` in SQLite and loads metadata into editor. |
| **3. Renderer & 1M-Hex Benchmark** | Canvas 2D renderer with viewport culling, chunk tile cache, LOD, pan/zoom, and hex picking. **Run 1,000 × 1,000 hex benchmark on M4 MacBook Air.** | Holds 60 fps pan/zoom; decides Canvas 2D vs WebGL 2 before proceeding. |
| **4. Painting & Multi-Layer Editing** | Terrain palette, pencil/brush/eraser/eyedropper, multiple data layers, custom user-defined layers & categories, Hex Inspector showing all layers. | Brush strokes paint 500+ hexes with zero HTTP calls; incremental dirty-chunk save works. |
| **5. Selection, Fill & Undo/Redo** | Flood fill, line, rectangle, hex/freehand/contiguous selection, **Select by Attribute**, copy/cut/paste, and diff-based undo/redo. | Compound attribute query selects & edits across 1M hexes in < 50 ms. |
| **6. Views & First-Class Features** | Named Views (Physical, Political, Player, GM, etc.), canonical edges (rivers, borders), vertices, points (settlements) with SVG symbol library, paths (roads), and labels. | Adjacent hexes share one river edge; switching views updates visibility/opacity cleanly. |
| **7. Printing & Export** | Vector PDF, SVG, and PNG export in `pkg/export` with fixed physical hex sizing (1-inch hexes), multipage tiling, overlap, registration marks, scale bar, and legend. | Printed PDF hexes measure accurately at 100% scale. |
| **8. Elevation & Hillshading** | Elevation sculpting tools (raise/lower/smooth/noise, mountain ranges, valley carving), derived slope & hillshade layers, and per-hex lock bitmasks. | Regenerating hillshade/elevation respects locked hexes. |
| **9. Hydrology & Climate** | Go `pkg/hydrology` (drainage direction, flow accumulation, basins, river edge extraction) and `pkg/climate` (rainfall, temperature, biome derivation) via async jobs. | End-to-end generation on a 500 × 500 map preserves hand-locked cells. |
| **10. Local Binary & Hosted Packaging** | Single-binary `ottomap` distribution with embedded assets + auto-launch browser, plus stateless/accountless hosted packaging (upload/download `.ottomap` + Caddy deployment config for `ottomap.com`). | Binary runs offline on a clean macOS machine with zero external dependencies; hosted Phase 1 uploads, edits, and downloads a self-contained `.ottomap` file. |
| **11. Hosted Accounts & Cloud Library** | Optional user authentication, app-level database models/migrations for user map libraries, and S3-compatible `storage` driver for persistent cloud `.ottomap` files without changing the editor or `pkg/`. | Authenticated users can save, reopen, and manage `.ottomap` files in cloud storage while unauthenticated/local workflows continue unchanged. |
| **12. Storage Lifecycle, Compaction & Quotas** | Scheduled pruning job (`commands/schedule.go` + `jobs/`) to evict inactive cloud working copies (TTL + LRU disk cap) and expire unauthenticated hosted guest maps, automatic `zstd` compaction on cloud sync/idle, configurable per-user/guest storage quotas, and systemd scheduler/worker deployment units (`deploy/`). | Inactive cloud working copies are evicted and transparently re-hydrated on reopen; hosted guest maps expire after TTL while local desktop files are untouched; compacted cloud snapshots are verified smaller in S3/Spaces. |

---

## 12. Resolved Architectural Decisions

1. **Hex Geometry Package (`pkg/hex` vs `github.com/maloquacious/hexg`):**  
   Evaluate `github.com/maloquacious/hexg` at the start of Milestone 1. Adopt or wrap it if it cleanly supports axial/cube/offset coordinates, flat-top & pointy-top orientations, horizontal/vertical wrapping, and canonical hex/edge/vertex addressing; otherwise implement a dedicated, zero-dependency `pkg/hex` tailored to Ottomap.
2. **Primary Deployment Target (Local Single-Binary First):**  
   Milestones 1–9 target the **local single-binary workflow** (`ottomap [file.ottomap]`), reading and writing `.ottomap` SQLite files directly on disk with embedded frontend assets and zero external services. Stateless hosted deployment (`ottomap.com`) is in Milestone 10, and optional accounts/cloud storage are deferred to Milestone 11.
3. **Chunk Compression Policy (Raw on Edit, `zstd` on Compact/Export):**  
   Store `layer_chunks` as `encoding = 'raw'` during active editing (fastest SQLite WAL commits, zero JS decompression overhead) and `encoding = 'const'` for uniform chunks. Run `zstd` compression and WAL checkpointing on explicit **Compact** or **Export/Share** operations so portable `.ottomap` files stay compact (~6–8 MB for 1M hexes).
4. **UI Component Kit (Tailwind Catalyst + Headless UI):**  
   Use our locally installed licensed **Tailwind Catalyst** and **Tailwind UI** components (copied into `resources/js/components/ui/` as needed), paired with `react-resizable-panels` and lightweight custom Tailwind controls for desktop-editor primitives (sliders, toolbar toggles, tooltips). Avoid mixing Radix UI / `shadcn/ui` into the same frontend.
