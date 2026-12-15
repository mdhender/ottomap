# Ottomap

Ottomap is a hex-map editor for building, simulating, and printing fantasy game worlds. It runs in the browser, saves each map as a single self-contained `.ottomap` file, and prints maps as vector PDFs with exact physical hex sizes for tabletop play.

The same binary runs as an offline desktop tool on your own machine or as a hosted web app at `ottomap.com`. See [DESIGN.md](DESIGN.md) for the full design and roadmap.

![The Ottomap editor showing a generated 120 × 80 hex map in the Physical view, with elevation, hillshade, and river networks](docs/editor.png)

## Features

- A desktop-style editor with dockable panels, a hex inspector, and a status bar, rendered on a Canvas 2D map that stays smooth past 1,000,000 hexes.
- Painting tools (pencil, brush, eraser, eyedropper, flood fill, line, rectangle) across multiple data layers, including custom layers and categories.
- Selection by hex, freehand, contiguous area, or attribute query, with copy, cut, paste, and undo/redo.
- Named views (physical, political, player, gamemaster) over the same data, plus rivers and borders on hex edges, settlements with an SVG symbol library, roads, and labels.
- Elevation sculpting with derived slope and hillshade, hydrology (drainage, flow, basins, rivers), and climate (rainfall, temperature, biomes). Locked hexes keep their hand edits when layers are regenerated.
- Export to vector PDF, SVG, PNG, and JSON on Letter, Legal, A4, or A3 paper, either fit to one page or tiled across pages at a fixed hex size with overlap, crop marks, a legend, and a scale bar.
- Optional hosted accounts with a cloud map library on S3-compatible storage.

## The `.ottomap` file

An `.ottomap` file is a SQLite database. Dense grid layers are stored as 64×64-hex binary chunks, and vector features, layers, views, and symbols live in ordinary tables. Any SQLite tool can read it, and Go programs can open it directly with `pkg/document`. The geography engine in `pkg/` does not import the web framework, so game engines and other tools can reuse it on their own.

## Running Ottomap locally

Build the single binary, which embeds the frontend assets and needs no database server, Redis, or Docker:

```sh
make build              # writes bin/ottomap
make build-linux        # writes bin/ottomap-linux-amd64
```

Then start it, optionally with a map to open:

```sh
bin/ottomap                         # serves maps from the current directory
bin/ottomap worlds/marajanda.ottomap
bin/ottomap --port 9000 --no-open worlds/marajanda.ottomap
```

Put flags before the map path; flags after it are ignored.

Ottomap listens on `http://127.0.0.1:8742` (or a free port if 8742 is busy) and opens your browser. Pass `--host` to bind another interface. Set `OTTOMAP_NO_BROWSER=1` to skip opening the browser, or `OTTOMAP_STANDALONE=1` to force this mode when a `.env` file is present.

## Command-line tools

The same binary inspects, generates, and exports maps without the editor:

```sh
bin/ottomap info marajanda.ottomap
bin/ottomap generate marajanda.ottomap --stage all --seed 42
bin/ottomap export-pdf marajanda.ottomap --paper a4 --scale fixed --hex-mm 25.4
```

| Command | Alias | What it does |
|---|---|---|
| `map:info <file>` | `info` | Prints metadata, layers, views, and feature counts. |
| `map:generate <file>` | `generate` | Runs `elevation`, `hillshade`, `hydrology`, `climate`, or `all` (`--stage`, `--seed`). |
| `map:export <file>` | `export-pdf` | Exports to `pdf`, `svg`, `png`, or `json` (`--format`, `--out`, `--view`, `--paper`, `--orientation`, `--scale fit\|fixed`, `--hex-mm`, `--dpi`, and print furniture toggles). |

Run `bin/ottomap list` for every command, or `bin/ottomap <command> --help` for its flags.

## Development

You need Go 1.27 and Node 22.18 or newer.

```sh
npm install
cp .env.example .env
go run . key:generate
go run . migrate
npm run dev             # Go server, queue worker, and Vite with live reload
```

`npm run dev` rebuilds the Go server and queue worker with [air](https://github.com/air-verse/air) and serves the frontend from Vite. With a `.env` file present, `go run .` behaves as the standard Laravel for Go CLI and server instead of the standalone launcher.

| Task | Command |
|---|---|
| Run all checks | `make check` |
| Go tests | `go test ./...` |
| Go vet | `go vet ./...` |
| Frontend typecheck | `npm run types:check` |
| Frontend lint and format | `npm run check` / `npm run check:fix` |
| Production assets | `npm run build` |

## Project layout

| Path | Contents |
|---|---|
| `pkg/` | The framework-independent engine: `hex` geometry, `document` (`.ottomap` I/O), `elevation`, `hydrology`, `climate`, and `export`. An isolation test keeps `go.laravel.com` out of it. |
| `bootstrap/` | Application options and the standalone desktop launcher. |
| `routes/`, `handlers/` | Inertia pages and the binary chunk, compute, and export API. |
| `commands/` | The `map:info`, `map:generate`, and `map:export` CLI commands. |
| `models/`, `database/` | Users and the hosted map library. |
| `resources/js/` | The React and TypeScript editor and pages. |
| `tests/feature/` | HTTP feature tests. |
| `deploy/` | systemd unit, Caddyfile, and production environment template. |

## Hosted deployment

`ottomap.com` runs the Linux binary behind Caddy, which handles TLS. To set up a server:

1. Copy `bin/ottomap-linux-amd64` to `/opt/ottomap/ottomap`.
2. Copy [deploy/ottomap.env.example](deploy/ottomap.env.example) to `/etc/ottomap/ottomap.env`, generate an `APP_KEY` with `ottomap key:generate --show`, and fill in the S3 credentials.
3. Install [deploy/ottomap.service](deploy/ottomap.service) as a systemd unit and [deploy/Caddyfile](deploy/Caddyfile) for Caddy.

These variables control hosted behavior:

| Variable | Default | Purpose |
|---|---|---|
| `OTTOMAP_HOSTED` | `false` | Runs as the hosted app with upload and download of `.ottomap` files. |
| `OTTOMAP_ACCOUNTS` | same as `OTTOMAP_HOSTED` | Enables sign-in and the per-user map library. |
| `OTTOMAP_MAPS_DIR` | `storage/maps` | Directory for working copies of maps. |
| `OTTOMAP_CLOUD_DISK` | none | Storage disk for the cloud library, such as `s3`. |

## License

Ottomap is released under the [MIT license](LICENSE). It is built on Laravel for Go ([license](LARAVEL_LICENSE.md)) and uses Tailwind Plus components ([license](TAILWIND_LICENSE.md)).
