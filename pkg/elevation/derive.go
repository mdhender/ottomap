package elevation

import (
	"fmt"
	"math"
	"time"

	"app/pkg/document"
	"app/pkg/hex"
)

// DeriveOptions configures local relief, slope, and hillshade derivation from the elevation layer.
type DeriveOptions struct {
	Azimuth            float64 `json:"azimuth"`              // Light direction in degrees clockwise from North (default 315)
	Altitude           float64 `json:"altitude"`             // Light angle above horizon in degrees (default 45)
	ZFactor            float64 `json:"z_factor"`             // Vertical exaggeration for hillshade (default 2.0)
	ReliefRadius       int     `json:"relief_radius"`        // Hex ring radius for local relief (1..4, default 1)
	ComputeLocalRelief *bool   `json:"compute_local_relief"` // Defaults to true
	ComputeSlope       *bool   `json:"compute_slope"`        // Defaults to true
	ComputeHillshade   *bool   `json:"compute_hillshade"`    // Defaults to true
}

// DeriveResult summarizes a derived elevation pass.
type DeriveResult struct {
	ModifiedLayers     []int64    `json:"modified_layers"`
	ModifiedLayerSlugs []string   `json:"modified_layer_slugs"`
	ModifiedChunks     []ChunkRef `json:"modified_chunks"`
	UpdatedHexes       int        `json:"updated_hexes"`
	LockedSkippedHexes int        `json:"locked_skipped_hexes"`
	ElapsedMs          float64    `json:"elapsed_ms"`
}

// NormalizeDeriveOptions fills defaults and clamps derivation parameters.
func NormalizeDeriveOptions(opts DeriveOptions) DeriveOptions {
	if opts.Azimuth == 0 && opts.Altitude == 0 && opts.ZFactor == 0 && opts.ReliefRadius == 0 {
		opts.Azimuth = 315
		opts.Altitude = 45
		opts.ZFactor = 2.0
		opts.ReliefRadius = 1
	} else {
		opts.Azimuth = math.Mod(opts.Azimuth, 360)
		if opts.Azimuth < 0 {
			opts.Azimuth += 360
		}
		if opts.Altitude <= 0 {
			opts.Altitude = 45
		} else if opts.Altitude > 90 {
			opts.Altitude = 90
		}
		if opts.ZFactor <= 0 {
			opts.ZFactor = 2.0
		} else if opts.ZFactor > 50 {
			opts.ZFactor = 50
		}
		if opts.ReliefRadius < 1 {
			opts.ReliefRadius = 1
		} else if opts.ReliefRadius > 4 {
			opts.ReliefRadius = 4
		}
	}
	return opts
}

func boolDefaultTrue(v *bool) bool {
	return v == nil || *v
}

// Derive computes local_relief, slope, and hillshade from the document's elevation layer,
// preserving any per-hex locked values on each derived layer and treating locked elevation
// hexes as fixed boundary conditions.
func Derive(doc *document.Document, opts DeriveOptions) (*DeriveResult, error) {
	t0 := time.Now()
	opts = NormalizeDeriveOptions(opts)

	wantRelief := boolDefaultTrue(opts.ComputeLocalRelief)
	wantSlope := boolDefaultTrue(opts.ComputeSlope)
	wantHillshade := boolDefaultTrue(opts.ComputeHillshade)

	elevBuf, err := loadFloat32Layer(doc, "elevation")
	if err != nil {
		return nil, err
	}

	var reliefBuf *float32LayerBuffer
	if wantRelief {
		if b, err := loadFloat32Layer(doc, "local_relief"); err == nil && !b.layer.IsLocked {
			reliefBuf = b
		}
	}
	var slopeBuf *float32LayerBuffer
	if wantSlope {
		if b, err := loadFloat32Layer(doc, "slope"); err == nil && !b.layer.IsLocked {
			slopeBuf = b
		}
	}
	var hillBuf *uint8LayerBuffer
	if wantHillshade {
		if b, err := loadUint8Layer(doc, "hillshade"); err == nil && !b.layer.IsLocked {
			hillBuf = b
		}
	}

	if reliefBuf == nil && slopeBuf == nil && hillBuf == nil {
		return &DeriveResult{ElapsedMs: float64(time.Since(t0).Microseconds()) / 1000.0}, nil
	}

	meta := doc.Meta()
	grid := doc.Grid()
	cols := meta.Cols
	rows := meta.Rows

	// Distance between adjacent hex centers in meters = 2 * apothem.
	centerDistMeters := 2.0 * meta.ApothemMeters
	if centerDistMeters <= 0 {
		centerDistMeters = 10000.0
	}

	// Precompute the 6 unit neighbor direction vectors (dx, dy) in map coordinates (+X East, +Y South).
	originHex := hex.NewHex(0, 0)
	originPt := grid.Layout.HexToPixel(originHex)
	var dirDX, dirDY [6]float64
	for dir := range 6 {
		nPt := grid.Layout.HexToPixel(originHex.Neighbor(dir))
		dx := nPt.X - originPt.X
		dy := nPt.Y - originPt.Y
		d := math.Hypot(dx, dy)
		if d > 0 {
			dirDX[dir] = (dx / d) * centerDistMeters
			dirDY[dir] = (dy / d) * centerDistMeters
		}
	}

	// Precompute light vector L = (lx, ly, lz) for hillshade.
	// Azimuth is degrees clockwise from North (-Y); altitude is degrees above horizon (+Z).
	azRad := opts.Azimuth * math.Pi / 180.0
	altRad := opts.Altitude * math.Pi / 180.0
	lx := math.Cos(altRad) * math.Sin(azRad)
	ly := -math.Cos(altRad) * math.Cos(azRad)
	lz := math.Sin(altRad)
	zFactor := opts.ZFactor

	reliefDirty := make(map[uint64]struct{})
	slopeDirty := make(map[uint64]struct{})
	hillDirty := make(map[uint64]struct{})

	updatedHexes := 0
	lockedSkipped := 0

	elevVals := elevBuf.values

	for row := range rows {
		rowOff := row * cols
		for col := range cols {
			idx := rowOff + col
			h := grid.OffsetToHex(col, row)
			z0 := float64(elevVals[idx])

			// Least-squares plane fit over available 1-ring neighbors for (gx, gy) = (dz/dx, dz/dy).
			var sxx, syy, sxy, sxz, syz float64
			minZ := z0
			maxZ := z0

			for dir := range 6 {
				nh, ok := grid.Neighbor(h, dir)
				if !ok {
					continue
				}
				noc := grid.HexToOffset(nh)
				nz := float64(elevVals[noc.Row*cols+noc.Col])
				if nz < minZ {
					minZ = nz
				}
				if nz > maxZ {
					maxZ = nz
				}
				dx := dirDX[dir]
				dy := dirDY[dir]
				dz := nz - z0
				sxx += dx * dx
				syy += dy * dy
				sxy += dx * dy
				sxz += dx * dz
				syz += dy * dz
			}

			// Multi-ring local relief if ReliefRadius > 1.
			if reliefBuf != nil && opts.ReliefRadius > 1 {
				minZ, maxZ = neighborhoodMinMax(grid, elevVals, cols, h, z0, opts.ReliefRadius)
			}

			var gx, gy float64
			det := sxx*syy - sxy*sxy
			if math.Abs(det) > 1e-9 {
				gx = (syy*sxz - sxy*syz) / det
				gy = (sxx*syz - sxy*sxz) / det
			}

			cx, cy, _ := hex.ChunkCoord(col, row)
			ck := chunkKey(cx, cy)

			if reliefBuf != nil {
				if reliefBuf.locks[idx] {
					lockedSkipped++
				} else {
					val := float32(maxZ - minZ)
					if reliefBuf.values[idx] != val || len(reliefBuf.origChunks) == 0 {
						reliefBuf.values[idx] = val
						reliefDirty[ck] = struct{}{}
						updatedHexes++
					}
				}
			}

			if slopeBuf != nil {
				if slopeBuf.locks[idx] {
					lockedSkipped++
				} else {
					grad := math.Hypot(gx, gy)
					deg := float32(math.Atan(grad) * 180.0 / math.Pi)
					if slopeBuf.values[idx] != deg || len(slopeBuf.origChunks) == 0 {
						slopeBuf.values[idx] = deg
						slopeDirty[ck] = struct{}{}
						updatedHexes++
					}
				}
			}

			if hillBuf != nil {
				if hillBuf.locks[idx] {
					lockedSkipped++
				} else {
					sx := gx * zFactor
					sy := gy * zFactor
					invLen := 1.0 / math.Sqrt(sx*sx+sy*sy+1.0)
					nx := -sx * invLen
					ny := -sy * invLen
					nz := invLen
					dot := nx*lx + ny*ly + nz*lz
					if dot < 0 {
						dot = 0
					} else if dot > 1 {
						dot = 1
					}
					shade := uint8(math.Round(dot * 255.0))
					if hillBuf.values[idx] != shade || len(hillBuf.origChunks) == 0 {
						hillBuf.values[idx] = shade
						hillDirty[ck] = struct{}{}
						updatedHexes++
					}
				}
			}
		}
	}

	var allChunks []document.Chunk
	var allRefs []ChunkRef
	var modLayers []int64
	var modSlugs []string

	if reliefBuf != nil && len(reliefDirty) > 0 {
		ch, refs := reliefBuf.buildDirtyChunks(reliefDirty)
		allChunks = append(allChunks, ch...)
		allRefs = append(allRefs, refs...)
		modLayers = append(modLayers, reliefBuf.layer.ID)
		modSlugs = append(modSlugs, reliefBuf.layer.Slug)
	}
	if slopeBuf != nil && len(slopeDirty) > 0 {
		ch, refs := slopeBuf.buildDirtyChunks(slopeDirty)
		allChunks = append(allChunks, ch...)
		allRefs = append(allRefs, refs...)
		modLayers = append(modLayers, slopeBuf.layer.ID)
		modSlugs = append(modSlugs, slopeBuf.layer.Slug)
	}
	if hillBuf != nil && len(hillDirty) > 0 {
		ch, refs := hillBuf.buildDirtyChunks(hillDirty)
		allChunks = append(allChunks, ch...)
		allRefs = append(allRefs, refs...)
		modLayers = append(modLayers, hillBuf.layer.ID)
		modSlugs = append(modSlugs, hillBuf.layer.Slug)
	}

	if err := doc.WriteChunks(allChunks); err != nil {
		return nil, fmt.Errorf("write derived elevation chunks: %w", err)
	}

	return &DeriveResult{
		ModifiedLayers:     modLayers,
		ModifiedLayerSlugs: modSlugs,
		ModifiedChunks:     allRefs,
		UpdatedHexes:       updatedHexes,
		LockedSkippedHexes: lockedSkipped,
		ElapsedMs:          float64(time.Since(t0).Microseconds()) / 1000.0,
	}, nil
}

func neighborhoodMinMax(grid *hex.Grid, elev []float32, cols int, center hex.Hex, z0 float64, radius int) (float64, float64) {
	minZ, maxZ := z0, z0
	visited := make(map[hex.Hex]struct{}, 1+3*radius*(radius+1))
	visited[center] = struct{}{}
	frontier := []hex.Hex{center}
	for range radius {
		var next []hex.Hex
		for _, cur := range frontier {
			for dir := range 6 {
				nh, ok := grid.Neighbor(cur, dir)
				if !ok {
					continue
				}
				if _, seen := visited[nh]; seen {
					continue
				}
				visited[nh] = struct{}{}
				next = append(next, nh)
				noc := grid.HexToOffset(nh)
				v := float64(elev[noc.Row*cols+noc.Col])
				if v < minZ {
					minZ = v
				}
				if v > maxZ {
					maxZ = v
				}
			}
		}
		frontier = next
	}
	return minZ, maxZ
}
