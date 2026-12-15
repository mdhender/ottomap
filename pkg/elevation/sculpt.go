package elevation

import (
	"fmt"
	"math"
	"math/rand"
	"time"

	"app/pkg/document"
	"app/pkg/hex"
)

const (
	ModeNoise         = "noise"
	ModeMountainRange = "mountain_range"
	ModeValley        = "valley"
	ModeSmooth        = "smooth"
)

// OffsetPoint represents an offset hex coordinate (col, row) for ridge/valley paths.
type OffsetPoint struct {
	Col int `json:"col"`
	Row int `json:"row"`
}

// GenerateOptions configures bulk elevation sculpting and procedural terrain generation.
type GenerateOptions struct {
	Mode             string        `json:"mode"`              // "noise", "mountain_range", "valley", "smooth"
	Seed             int64         `json:"seed"`              // Deterministic PRNG seed
	Amplitude        float64       `json:"amplitude"`         // Elevation amplitude in meters (default 1800)
	Frequency        float64       `json:"frequency"`         // Noise cycles across map (default 3.5)
	Octaves          int           `json:"octaves"`           // Noise octaves 1..8 (default 5)
	SeaLevelOffset   float64       `json:"sea_level_offset"`  // Vertical shift in meters (default -150)
	IslandFalloff    float64       `json:"island_falloff"`    // 0..1 edge drop-off for continents/islands
	RidgeWeight      float64       `json:"ridge_weight"`      // 0..1 ridged multifractal contribution (default 0.35)
	BlendMode        string        `json:"blend_mode"`        // "replace" or "add"
	Waypoints        []OffsetPoint `json:"waypoints"`         // Optional explicit path for mountain_range / valley
	Count            int           `json:"count"`             // Procedural range/valley count when Waypoints empty
	Width            float64       `json:"width"`             // Influence width in hexes (default 8 for mountain, 6 for valley)
	Roughness        float64       `json:"roughness"`         // 0..1 noise perturbation along ridges/valleys
	Profile          string        `json:"profile"`           // "v" or "u" for valley carving
	Iterations       int           `json:"iterations"`        // Smoothing passes (1..10, default 2)
	RecomputeDerived *bool         `json:"recompute_derived"` // Defaults to true
	Derive           DeriveOptions `json:"derive"`            // Options for derived layers
}

// GenerateResult summarizes an elevation generation or sculpting run.
type GenerateResult struct {
	Mode               string        `json:"mode"`
	ModifiedLayers     []int64       `json:"modified_layers"`
	ModifiedLayerSlugs []string      `json:"modified_layer_slugs"`
	ModifiedChunks     []ChunkRef    `json:"modified_chunks"`
	UpdatedHexes       int           `json:"updated_hexes"`
	LockedSkippedHexes int           `json:"locked_skipped_hexes"`
	Derived            *DeriveResult `json:"derived,omitempty"`
	ElapsedMs          float64       `json:"elapsed_ms"`
}

// NormalizeGenerateOptions fills sensible defaults and validates mode.
func NormalizeGenerateOptions(opts GenerateOptions) (GenerateOptions, error) {
	if opts.Mode == "" {
		opts.Mode = ModeNoise
	}
	switch opts.Mode {
	case ModeNoise, ModeMountainRange, ModeValley, ModeSmooth:
	default:
		return opts, fmt.Errorf("invalid elevation mode: %q", opts.Mode)
	}
	if opts.Seed == 0 {
		opts.Seed = 42
	}
	if opts.Amplitude <= 0 {
		switch opts.Mode {
		case ModeMountainRange:
			opts.Amplitude = 1600
		case ModeValley:
			opts.Amplitude = 600
		default:
			opts.Amplitude = 1800
		}
	}
	if opts.Frequency <= 0 {
		opts.Frequency = 3.5
	}
	if opts.Octaves < 1 {
		opts.Octaves = 5
	} else if opts.Octaves > 8 {
		opts.Octaves = 8
	}
	if opts.IslandFalloff < 0 {
		opts.IslandFalloff = 0
	} else if opts.IslandFalloff > 1 {
		opts.IslandFalloff = 1
	}
	if opts.RidgeWeight < 0 {
		opts.RidgeWeight = 0
	} else if opts.RidgeWeight > 1 {
		opts.RidgeWeight = 1
	}
	if opts.BlendMode == "" {
		if opts.Mode == ModeNoise {
			opts.BlendMode = "replace"
		} else {
			opts.BlendMode = "add"
		}
	}
	if opts.Count < 1 {
		opts.Count = 2
	} else if opts.Count > 16 {
		opts.Count = 16
	}
	if opts.Width <= 0 {
		if opts.Mode == ModeValley {
			opts.Width = 6
		} else {
			opts.Width = 8
		}
	}
	if opts.Roughness < 0 {
		opts.Roughness = 0
	} else if opts.Roughness > 1 {
		opts.Roughness = 1
	}
	if opts.Profile == "" {
		opts.Profile = "v"
	}
	if opts.Iterations < 1 {
		opts.Iterations = 2
	} else if opts.Iterations > 10 {
		opts.Iterations = 10
	}
	return opts, nil
}

// Generate runs a bulk elevation sculpting/generation algorithm on doc, respecting per-hex
// lock bitmasks on the elevation layer and optionally recomputing local_relief, slope, and hillshade.
func Generate(doc *document.Document, opts GenerateOptions) (*GenerateResult, error) {
	t0 := time.Now()
	opts, err := NormalizeGenerateOptions(opts)
	if err != nil {
		return nil, err
	}

	elevBuf, err := loadFloat32Layer(doc, "elevation")
	if err != nil {
		return nil, err
	}
	if elevBuf.layer.IsLocked {
		return nil, ErrLayerLocked
	}

	meta := doc.Meta()
	grid := doc.Grid()

	dirty := make(map[uint64]struct{})
	updated := 0
	lockedSkipped := 0

	switch opts.Mode {
	case ModeNoise:
		updated, lockedSkipped = applyNoise(elevBuf, meta, opts, dirty)
	case ModeMountainRange:
		updated, lockedSkipped = applyMountainRanges(elevBuf, meta, opts, dirty)
	case ModeValley:
		updated, lockedSkipped = applyValleys(elevBuf, meta, opts, dirty)
	case ModeSmooth:
		updated, lockedSkipped = applySmooth(elevBuf, grid, opts, dirty)
	}

	chunks, refs := elevBuf.buildDirtyChunks(dirty)
	if err := doc.WriteChunks(chunks); err != nil {
		return nil, fmt.Errorf("write elevation chunks: %w", err)
	}

	res := &GenerateResult{
		Mode:               opts.Mode,
		ModifiedChunks:     refs,
		UpdatedHexes:       updated,
		LockedSkippedHexes: lockedSkipped,
	}
	if len(chunks) > 0 {
		res.ModifiedLayers = append(res.ModifiedLayers, elevBuf.layer.ID)
		res.ModifiedLayerSlugs = append(res.ModifiedLayerSlugs, elevBuf.layer.Slug)
	}

	if boolDefaultTrue(opts.RecomputeDerived) {
		drv, err := Derive(doc, opts.Derive)
		if err != nil {
			return nil, fmt.Errorf("recompute derived layers: %w", err)
		}
		res.Derived = drv
		res.ModifiedLayers = append(res.ModifiedLayers, drv.ModifiedLayers...)
		res.ModifiedLayerSlugs = append(res.ModifiedLayerSlugs, drv.ModifiedLayerSlugs...)
		res.ModifiedChunks = append(res.ModifiedChunks, drv.ModifiedChunks...)
	}

	res.ElapsedMs = float64(time.Since(t0).Microseconds()) / 1000.0
	return res, nil
}

func sampleCoord(col, row, cols, rows int, freq float64, wrapX bool) (float64, float64, float64) {
	nx := float64(col) / float64(max(1, cols))
	ny := float64(row) / float64(max(1, rows))
	if wrapX {
		// Map X onto a cylinder in 3D noise space so the east/west seam is perfectly seamless.
		angle := nx * 2.0 * math.Pi
		radius := freq / (2.0 * math.Pi)
		return math.Cos(angle) * radius, ny * freq, math.Sin(angle) * radius
	}
	return nx * freq, ny * freq, 0
}

func applyNoise(buf *float32LayerBuffer, meta document.MapMeta, opts GenerateOptions, dirty map[uint64]struct{}) (int, int) {
	nBase := newNoise3D(opts.Seed)
	nRidge := newNoise3D(opts.Seed ^ 0x517cc1b727220a95)
	cols, rows := meta.Cols, meta.Rows
	updated, skipped := 0, 0
	isAdd := opts.BlendMode == "add"

	for row := range rows {
		rowOff := row * cols
		ny := (float64(row)+0.5)/float64(max(1, rows))*2.0 - 1.0
		for col := range cols {
			idx := rowOff + col
			if buf.locks[idx] {
				skipped++
				continue
			}

			x, y, z := sampleCoord(col, row, cols, rows, opts.Frequency, meta.WrapX)
			base := nBase.FBM(x, y, z, opts.Octaves, 2.05, 0.5)
			ridge := nRidge.RidgedFBM(x*1.15+3.1, y*1.15-2.7, z*1.15, max(2, opts.Octaves-1), 2.1, 0.5)
			h := (1.0-opts.RidgeWeight)*base + opts.RidgeWeight*(ridge*2.0-1.0)

			if opts.IslandFalloff > 0 {
				nx := (float64(col)+0.5)/float64(max(1, cols))*2.0 - 1.0
				dist := math.Hypot(nx, ny)
				falloff := math.Pow(math.Min(1.25, dist), 2.2) * opts.IslandFalloff
				h -= falloff
			}

			delta := h*opts.Amplitude + opts.SeaLevelOffset
			var nextVal float32
			if isAdd {
				nextVal = float32(math.Round(float64(buf.values[idx]) + delta))
			} else {
				nextVal = float32(math.Round(delta))
			}

			if buf.values[idx] != nextVal || len(buf.origChunks) == 0 {
				buf.values[idx] = nextVal
				cx, cy, _ := hex.ChunkCoord(col, row)
				dirty[chunkKey(cx, cy)] = struct{}{}
				updated++
			}
		}
	}
	return updated, skipped
}

func applyMountainRanges(buf *float32LayerBuffer, meta document.MapMeta, opts GenerateOptions, dirty map[uint64]struct{}) (int, int) {
	paths := resolvePaths(meta, opts.Waypoints, opts.Count, opts.Seed)
	if len(paths) == 0 {
		return 0, 0
	}
	n := newNoise3D(opts.Seed + 101)
	cols, rows := meta.Cols, meta.Rows
	width := math.Max(1.0, opts.Width)
	updated, skipped := 0, 0

	for row := range rows {
		rowOff := row * cols
		for col := range cols {
			idx := rowOff + col
			if buf.locks[idx] {
				skipped++
				continue
			}

			minDist := math.Inf(1)
			for _, poly := range paths {
				d := distanceToPolyline(float64(col), float64(row), poly, cols, meta.WrapX)
				if d < minDist {
					minDist = d
				}
			}
			if minDist >= width*2.2 {
				continue
			}

			// Domain-warp distance slightly for natural jagged ridges.
			x, y, z := sampleCoord(col, row, cols, rows, max(4.0, float64(max(cols, rows))/math.Max(6.0, width*1.5)), meta.WrapX)
			warp := n.FBM(x, y, z, 3, 2.0, 0.5) * width * 0.35 * opts.Roughness
			effDist := math.Max(0, minDist+warp)
			t := effDist / width
			if t >= 1.5 {
				continue
			}

			// Sharp ridged falloff: (1 - smoothstep)^1.6 with fine peak modulation.
			falloff := math.Exp(-t * t * 1.85)
			peakNoise := 1.0 + opts.Roughness*0.45*n.FBM(x*2.1+7.3, y*2.1-4.1, z*2.1, 3, 2.0, 0.5)
			lift := opts.Amplitude * falloff * math.Max(0.25, peakNoise)
			if lift < 1.0 {
				continue
			}

			nextVal := float32(math.Round(float64(buf.values[idx]) + lift))
			if buf.values[idx] != nextVal {
				buf.values[idx] = nextVal
				cx, cy, _ := hex.ChunkCoord(col, row)
				dirty[chunkKey(cx, cy)] = struct{}{}
				updated++
			}
		}
	}
	return updated, skipped
}

func applyValleys(buf *float32LayerBuffer, meta document.MapMeta, opts GenerateOptions, dirty map[uint64]struct{}) (int, int) {
	paths := resolvePaths(meta, opts.Waypoints, opts.Count, opts.Seed+777)
	if len(paths) == 0 {
		return 0, 0
	}
	n := newNoise3D(opts.Seed + 202)
	cols, rows := meta.Cols, meta.Rows
	width := math.Max(1.0, opts.Width)
	isU := opts.Profile == "u"
	updated, skipped := 0, 0

	for row := range rows {
		rowOff := row * cols
		for col := range cols {
			idx := rowOff + col
			if buf.locks[idx] {
				skipped++
				continue
			}

			minDist := math.Inf(1)
			for _, poly := range paths {
				d := distanceToPolyline(float64(col), float64(row), poly, cols, meta.WrapX)
				if d < minDist {
					minDist = d
				}
			}
			if minDist >= width*2.0 {
				continue
			}

			x, y, z := sampleCoord(col, row, cols, rows, max(4.0, float64(max(cols, rows))/math.Max(6.0, width*1.5)), meta.WrapX)
			warp := n.FBM(x, y, z, 2, 2.0, 0.5) * width * 0.25 * opts.Roughness
			effDist := math.Max(0, minDist+warp)
			u := effDist / width
			if u >= 1.0 {
				continue
			}

			var profile float64
			if isU {
				// Flat-bottomed glacial U-valley.
				profile = 1.0 - math.Pow(u, 3.0)
			} else {
				// Sharp fluvial V-valley.
				profile = 1.0 - u
			}

			carve := opts.Amplitude * profile * (1.0 + opts.Roughness*0.2*n.Eval3(x*2.0, y*2.0, z*2.0))
			if carve < 1.0 {
				continue
			}

			nextVal := float32(math.Round(float64(buf.values[idx]) - carve))
			if buf.values[idx] != nextVal {
				buf.values[idx] = nextVal
				cx, cy, _ := hex.ChunkCoord(col, row)
				dirty[chunkKey(cx, cy)] = struct{}{}
				updated++
			}
		}
	}
	return updated, skipped
}

func applySmooth(buf *float32LayerBuffer, grid *hex.Grid, opts GenerateOptions, dirty map[uint64]struct{}) (int, int) {
	cols, rows := buf.cols, buf.rows
	total := cols * rows
	scratch := make([]float32, total)
	updated, skipped := 0, 0

	for iter := range opts.Iterations {
		copy(scratch, buf.values)
		for row := range rows {
			rowOff := row * cols
			for col := range cols {
				idx := rowOff + col
				if buf.locks[idx] {
					if iter == 0 {
						skipped++
					}
					continue
				}
				h := grid.OffsetToHex(col, row)
				sum := float64(buf.values[idx]) * 2.0
				weight := 2.0
				for dir := range 6 {
					nh, ok := grid.Neighbor(h, dir)
					if !ok {
						continue
					}
					noc := grid.HexToOffset(nh)
					sum += float64(buf.values[noc.Row*cols+noc.Col])
					weight += 1.0
				}
				nextVal := float32(math.Round(sum / weight))
				scratch[idx] = nextVal
			}
		}
		for row := range rows {
			rowOff := row * cols
			for col := range cols {
				idx := rowOff + col
				if buf.values[idx] != scratch[idx] {
					buf.values[idx] = scratch[idx]
					cx, cy, _ := hex.ChunkCoord(col, row)
					dirty[chunkKey(cx, cy)] = struct{}{}
					updated++
				}
			}
		}
	}
	return updated, skipped
}

func resolvePaths(meta document.MapMeta, waypoints []OffsetPoint, count int, seed int64) [][]OffsetPoint {
	if len(waypoints) >= 2 {
		return [][]OffsetPoint{waypoints}
	}
	rng := rand.New(rand.NewSource(seed))
	paths := make([][]OffsetPoint, 0, count)
	cols, rows := meta.Cols, meta.Rows
	for range count {
		segs := 3 + rng.Intn(3)
		poly := make([]OffsetPoint, 0, segs+1)
		c := int(float64(cols) * (0.12 + rng.Float64()*0.76))
		r := int(float64(rows) * (0.12 + rng.Float64()*0.76))
		angle := rng.Float64() * 2.0 * math.Pi
		stepLen := math.Max(4.0, float64(min(cols, rows))*0.18)
		poly = append(poly, OffsetPoint{Col: c, Row: r})
		for range segs {
			angle += (rng.Float64() - 0.5) * 0.9
			c = clampInt(c+int(math.Round(math.Cos(angle)*stepLen)), 0, cols-1)
			r = clampInt(r+int(math.Round(math.Sin(angle)*stepLen)), 0, rows-1)
			poly = append(poly, OffsetPoint{Col: c, Row: r})
		}
		paths = append(paths, poly)
	}
	return paths
}

func distanceToPolyline(px, py float64, poly []OffsetPoint, cols int, wrapX bool) float64 {
	best := math.Inf(1)
	for i := 0; i < len(poly)-1; i++ {
		ax, ay := float64(poly[i].Col), float64(poly[i].Row)
		bx, by := float64(poly[i+1].Col), float64(poly[i+1].Row)
		d := distPointToSegment(px, py, ax, ay, bx, by)
		if d < best {
			best = d
		}
		if wrapX && cols > 0 {
			if d2 := distPointToSegment(px+float64(cols), py, ax, ay, bx, by); d2 < best {
				best = d2
			}
			if d3 := distPointToSegment(px-float64(cols), py, ax, ay, bx, by); d3 < best {
				best = d3
			}
		}
	}
	return best
}

func distPointToSegment(px, py, ax, ay, bx, by float64) float64 {
	vx, vy := bx-ax, by-ay
	wx, wy := px-ax, py-ay
	lenSq := vx*vx + vy*vy
	if lenSq <= 1e-9 {
		return math.Hypot(px-ax, py-ay)
	}
	t := (wx*vx + wy*vy) / lenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	projX := ax + t*vx
	projY := ay + t*vy
	return math.Hypot(px-projX, py-projY)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
