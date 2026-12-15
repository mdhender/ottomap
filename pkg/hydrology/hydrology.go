package hydrology

import (
	"fmt"
	"math"
	"time"

	"app/pkg/document"
	"app/pkg/hex"
)

// DirSink indicates no outflow (ocean, map-edge outlet, or endorheic sink).
const DirSink uint8 = 255

// Options configures a hydrology simulation run.
type Options struct {
	SeaLevel              float32 `json:"sea_level"`
	FillPits              *bool   `json:"fill_pits,omitempty"`
	MaxFillDepth          float32 `json:"max_fill_depth"`
	WeightByPrecipitation bool    `json:"weight_by_precipitation"`
	ExtractRivers         *bool   `json:"extract_rivers,omitempty"`
	RiverThreshold        uint32  `json:"river_threshold"`
	ExtractVertices       *bool   `json:"extract_vertices,omitempty"`
}

// DefaultOptions returns sensible defaults for hydrology generation.
func DefaultOptions() Options {
	t := true
	return Options{
		SeaLevel:              0,
		FillPits:              &t,
		MaxFillDepth:          0,
		WeightByPrecipitation: false,
		ExtractRivers:         &t,
		RiverThreshold:        0, // auto-scaled from map size if 0
		ExtractVertices:       &t,
	}
}

// NormalizeOptions applies defaults and validates bounds.
func NormalizeOptions(opts Options, cols, rows int) (Options, error) {
	if opts.FillPits == nil {
		t := true
		opts.FillPits = &t
	}
	if opts.ExtractRivers == nil {
		t := true
		opts.ExtractRivers = &t
	}
	if opts.ExtractVertices == nil {
		t := true
		opts.ExtractVertices = &t
	}
	if opts.MaxFillDepth < 0 {
		return opts, fmt.Errorf("max_fill_depth must be >= 0")
	}
	if opts.RiverThreshold == 0 {
		area := cols * rows
		thr := uint32(max(8, area/400))
		if thr > 250 {
			thr = 250
		}
		opts.RiverThreshold = thr
	}
	return opts, nil
}

// Result summarizes the outputs of a hydrology simulation.
type Result struct {
	OceanHexes         int        `json:"ocean_hexes"`
	LandHexes          int        `json:"land_hexes"`
	EndorheicHexes     int        `json:"endorheic_hexes"`
	BasinCount         int        `json:"basin_count"`
	MaxFlowAccum       uint32     `json:"max_flow_accum"`
	RiverEdgesWritten  int        `json:"river_edges_written"`
	LockedRiversKept   int        `json:"locked_rivers_kept"`
	JunctionsWritten   int        `json:"junctions_written"`
	OutletsWritten     int        `json:"outlets_written"`
	UpdatedHexes       int        `json:"updated_hexes"`
	LockedSkippedHexes int        `json:"locked_skipped_hexes"`
	ModifiedChunks     []ChunkRef `json:"modified_chunks"`
	ModifiedLayerSlugs []string   `json:"modified_layer_slugs"`
	ElapsedMs          float64    `json:"elapsed_ms"`
}

// OceanMask computes hydrological ocean connectivity by flood-filling from
// map boundary ocean outlets (not merely elevation <= seaLevel).
// Enclosed depressions below sea level remain false (terrestrial/endorheic).
func OceanMask(grid *hex.Grid, elev []float32, seaLevel float32) []bool {
	cols, rows := grid.Cols, grid.Rows
	total := cols * rows
	ocean := make([]bool, total)
	neighbors := buildNeighborTable(grid)
	queue := make([]int, 0, cols*2+rows*2)

	if grid.WrapX && grid.WrapY {
		// Toroidal map has no edges: seed from the globally lowest hex if below sea level.
		minIdx := -1
		minElev := seaLevel
		for i, e := range elev {
			if e <= seaLevel && (minIdx == -1 || e < minElev) {
				minIdx = i
				minElev = e
			}
		}
		if minIdx >= 0 {
			ocean[minIdx] = true
			queue = append(queue, minIdx)
		}
	} else {
		for row := range rows {
			for col := range cols {
				isEdge := (!grid.WrapX && (col == 0 || col == cols-1)) ||
					(!grid.WrapY && (row == 0 || row == rows-1))
				if !isEdge {
					continue
				}
				idx := row*cols + col
				if elev[idx] <= seaLevel {
					ocean[idx] = true
					queue = append(queue, idx)
				}
			}
		}
	}

	for head := 0; head < len(queue); head++ {
		u := queue[head]
		base := u * 6
		for d := range 6 {
			v := int(neighbors[base+d])
			if v < 0 || ocean[v] || elev[v] > seaLevel {
				continue
			}
			ocean[v] = true
			queue = append(queue, v)
		}
	}

	return ocean
}

// Compute runs the full hydrology pipeline on doc, updating coastal_proximity,
// drainage_dir, flow_accum, drainage_basin, and (optionally) river edges and
// junction/outlet vertices while strictly preserving locked hexes and locked river edges.
func Compute(doc *document.Document, opts Options) (Result, error) {
	start := time.Now()
	meta := doc.Meta()
	grid := doc.Grid()
	cols, rows := meta.Cols, meta.Rows
	total := cols * rows

	opts, err := NormalizeOptions(opts, cols, rows)
	if err != nil {
		return Result{}, err
	}

	elevBuf, err := loadFloat32Layer(doc, "elevation")
	if err != nil {
		return Result{}, err
	}
	dirBuf, err := loadUint8Layer(doc, "drainage_dir")
	if err != nil {
		return Result{}, err
	}
	flowBuf, err := loadUint32Layer(doc, "flow_accum")
	if err != nil {
		return Result{}, err
	}
	basinBuf, err := loadUint32Layer(doc, "drainage_basin")
	if err != nil {
		return Result{}, err
	}
	coastBuf, err := loadUint16Layer(doc, "coastal_proximity")
	if err != nil {
		return Result{}, err
	}

	var precipVals []uint16
	if opts.WeightByPrecipitation {
		if pBuf, pErr := loadUint16Layer(doc, "precipitation"); pErr == nil {
			precipVals = pBuf.values
		}
	}

	neighbors := buildNeighborTable(grid)
	elev := elevBuf.values

	// 1. Ocean connectivity (hydrological flood-fill from boundary outlets).
	ocean := make([]bool, total)
	oceanQueue := make([]int, 0, cols*2+rows*2)
	if grid.WrapX && grid.WrapY {
		minIdx := -1
		minElev := opts.SeaLevel
		for i, e := range elev {
			if e <= opts.SeaLevel && (minIdx == -1 || e < minElev) {
				minIdx = i
				minElev = e
			}
		}
		if minIdx >= 0 {
			ocean[minIdx] = true
			oceanQueue = append(oceanQueue, minIdx)
		}
	} else {
		for row := range rows {
			for col := range cols {
				isEdge := (!grid.WrapX && (col == 0 || col == cols-1)) ||
					(!grid.WrapY && (row == 0 || row == rows-1))
				if !isEdge {
					continue
				}
				idx := row*cols + col
				if elev[idx] <= opts.SeaLevel {
					ocean[idx] = true
					oceanQueue = append(oceanQueue, idx)
				}
			}
		}
	}
	for head := 0; head < len(oceanQueue); head++ {
		u := oceanQueue[head]
		base := u * 6
		for d := range 6 {
			v := int(neighbors[base+d])
			if v < 0 || ocean[v] || elev[v] > opts.SeaLevel {
				continue
			}
			ocean[v] = true
			oceanQueue = append(oceanQueue, v)
		}
	}

	oceanCount := 0
	endorheicBelowSea := 0
	for i := range total {
		if ocean[i] {
			oceanCount++
		} else if elev[i] <= opts.SeaLevel {
			endorheicBelowSea++
		}
	}

	// 2. Coastal proximity via multi-source BFS from ocean hexes.
	coastDist := make([]uint16, total)
	const unvisitedDist uint16 = math.MaxUint16
	for i := range coastDist {
		coastDist[i] = unvisitedDist
	}
	bfs := make([]int, 0, total)
	for i := range total {
		if ocean[i] {
			coastDist[i] = 0
			bfs = append(bfs, i)
		}
	}
	for head := 0; head < len(bfs); head++ {
		u := bfs[head]
		nextDist := coastDist[u] + 1
		if coastDist[u] == unvisitedDist-1 {
			nextDist = unvisitedDist - 1
		}
		base := u * 6
		for d := range 6 {
			v := int(neighbors[base+d])
			if v < 0 || coastDist[v] <= nextDist {
				continue
			}
			coastDist[v] = nextDist
			bfs = append(bfs, v)
		}
	}
	if oceanCount == 0 {
		fallback := uint16(min(cols+rows, math.MaxUint16-1))
		for i := range coastDist {
			coastDist[i] = fallback
		}
	}

	// 3. Priority-Flood depression filling (Barnes et al. 2014).
	filled := make([]float32, total)
	copy(filled, elev)
	if *opts.FillPits {
		priorityFloodFill(grid, neighbors, elev, ocean, filled, opts.MaxFillDepth)
	}

	// 4. D6 drainage direction (respecting locked hexes on drainage_dir).
	dirDirty := make(map[uint64]struct{})
	flowDirty := make(map[uint64]struct{})
	basinDirty := make(map[uint64]struct{})
	coastDirty := make(map[uint64]struct{})

	updatedHexes := 0
	lockedSkipped := 0

	for row := range rows {
		rowOff := row * cols
		for col := range cols {
			idx := rowOff + col
			if coastBuf.layer.IsLocked || coastBuf.locks[idx] {
				lockedSkipped++
			} else if coastBuf.values[idx] != coastDist[idx] {
				coastBuf.values[idx] = coastDist[idx]
				cx, cy, _ := hex.ChunkCoord(col, row)
				coastDirty[chunkKey(cx, cy)] = struct{}{}
				updatedHexes++
			}
		}
	}

	for row := range rows {
		rowOff := row * cols
		for col := range cols {
			idx := rowOff + col
			if dirBuf.layer.IsLocked || dirBuf.locks[idx] {
				lockedSkipped++
				continue
			}
			var bestDir uint8 = DirSink
			if !ocean[idx] {
				bestFilled := filled[idx]
				bestOrig := elev[idx]
				base := idx * 6
				for d := range 6 {
					v := int(neighbors[base+d])
					if v < 0 {
						continue
					}
					if ocean[v] {
						// Always drain directly into an adjacent ocean hex.
						if bestDir == DirSink || !ocean[int(neighbors[base+int(bestDir)])] || elev[v] < bestOrig {
							bestDir = uint8(d)
							bestFilled = filled[v]
							bestOrig = elev[v]
						}
						continue
					}
					if bestDir != DirSink && ocean[int(neighbors[base+int(bestDir)])] {
						continue
					}
					if filled[v] < bestFilled || (filled[v] == bestFilled && bestDir != DirSink && elev[v] < bestOrig) {
						bestFilled = filled[v]
						bestOrig = elev[v]
						bestDir = uint8(d)
					}
				}
			}
			if dirBuf.values[idx] != bestDir {
				dirBuf.values[idx] = bestDir
				cx, cy, _ := hex.ChunkCoord(col, row)
				dirDirty[chunkKey(cx, cy)] = struct{}{}
				updatedHexes++
			}
		}
	}

	// Build downstream index from the final drainage_dir (including locked directions).
	down := make([]int32, total)
	inDeg := make([]uint8, total)
	for i := range total {
		d := dirBuf.values[i]
		if d < 6 {
			v := neighbors[i*6+int(d)]
			if v >= 0 {
				down[i] = v
				inDeg[v]++
				continue
			}
		}
		down[i] = -1
	}

	// 5. Flow accumulation via Kahn's topological sort (cycle-safe for locked directions).
	computedFlow := make([]uint32, total)
	for i := range total {
		if flowBuf.layer.IsLocked || flowBuf.locks[i] {
			computedFlow[i] = flowBuf.values[i]
		} else if !ocean[i] {
			if precipVals != nil {
				w := uint32(math.Round(float64(precipVals[i]) / 500.0))
				if w < 1 {
					w = 1
				}
				computedFlow[i] = w
			} else {
				computedFlow[i] = 1
			}
		}
	}

	topoQueue := make([]int, 0, total)
	for i := range total {
		if inDeg[i] == 0 {
			topoQueue = append(topoQueue, i)
		}
	}
	for head := 0; head < len(topoQueue); head++ {
		u := topoQueue[head]
		v := int(down[u])
		if v < 0 {
			continue
		}
		if !ocean[v] && !(flowBuf.layer.IsLocked || flowBuf.locks[v]) {
			computedFlow[v] += computedFlow[u]
		}
		inDeg[v]--
		if inDeg[v] == 0 {
			topoQueue = append(topoQueue, v)
		}
	}

	var maxFlow uint32
	for row := range rows {
		rowOff := row * cols
		for col := range cols {
			idx := rowOff + col
			if flowBuf.layer.IsLocked || flowBuf.locks[idx] {
				lockedSkipped++
				if flowBuf.values[idx] > maxFlow {
					maxFlow = flowBuf.values[idx]
				}
				continue
			}
			val := computedFlow[idx]
			if val > maxFlow {
				maxFlow = val
			}
			if flowBuf.values[idx] != val {
				flowBuf.values[idx] = val
				cx, cy, _ := hex.ChunkCoord(col, row)
				flowDirty[chunkKey(cx, cy)] = struct{}{}
				updatedHexes++
			}
		}
	}

	// 6. Drainage basins: assign a unique ID to every outlet/sink and flood upstream.
	// Build CSR reverse-adjacency list for O(N) upstream traversal.
	revCount := make([]int32, total+1)
	for i := range total {
		v := down[i]
		if v >= 0 && !ocean[i] && !ocean[v] {
			revCount[v+1]++
		}
	}
	for i := 1; i <= total; i++ {
		revCount[i] += revCount[i-1]
	}
	revEdges := make([]int32, revCount[total])
	revCursor := make([]int32, total)
	copy(revCursor, revCount[:total])
	for i := range total {
		v := down[i]
		if v >= 0 && !ocean[i] && !ocean[v] {
			revEdges[revCursor[v]] = int32(i)
			revCursor[v]++
		}
	}

	computedBasin := make([]uint32, total)
	var nextBasin uint32 = 1
	basinQueue := make([]int, 0, total)
	for i := range total {
		if ocean[i] {
			continue
		}
		v := down[i]
		if v < 0 || ocean[v] {
			computedBasin[i] = nextBasin
			nextBasin++
			basinQueue = append(basinQueue, i)
		}
	}
	for head := 0; head < len(basinQueue); head++ {
		v := basinQueue[head]
		bID := computedBasin[v]
		for e := revCount[v]; e < revCount[v+1]; e++ {
			u := int(revEdges[e])
			if computedBasin[u] == 0 {
				computedBasin[u] = bID
				basinQueue = append(basinQueue, u)
			}
		}
	}

	for row := range rows {
		rowOff := row * cols
		for col := range cols {
			idx := rowOff + col
			if basinBuf.layer.IsLocked || basinBuf.locks[idx] {
				lockedSkipped++
				continue
			}
			val := computedBasin[idx]
			if basinBuf.values[idx] != val {
				basinBuf.values[idx] = val
				cx, cy, _ := hex.ChunkCoord(col, row)
				basinDirty[chunkKey(cx, cy)] = struct{}{}
				updatedHexes++
			}
		}
	}

	// Persist all modified dense layer chunks in a single SQLite transaction.
	var allChunks []document.Chunk
	var allRefs []ChunkRef
	var modSlugs []string

	cChunks, cRefs := coastBuf.buildDirtyChunks(coastDirty)
	if len(cChunks) > 0 {
		allChunks = append(allChunks, cChunks...)
		allRefs = append(allRefs, cRefs...)
		modSlugs = append(modSlugs, coastBuf.layer.Slug)
	}
	dChunks, dRefs := dirBuf.buildDirtyChunks(dirDirty)
	if len(dChunks) > 0 {
		allChunks = append(allChunks, dChunks...)
		allRefs = append(allRefs, dRefs...)
		modSlugs = append(modSlugs, dirBuf.layer.Slug)
	}
	fChunks, fRefs := flowBuf.buildDirtyChunks(flowDirty)
	if len(fChunks) > 0 {
		allChunks = append(allChunks, fChunks...)
		allRefs = append(allRefs, fRefs...)
		modSlugs = append(modSlugs, flowBuf.layer.Slug)
	}
	bChunks, bRefs := basinBuf.buildDirtyChunks(basinDirty)
	if len(bChunks) > 0 {
		allChunks = append(allChunks, bChunks...)
		allRefs = append(allRefs, bRefs...)
		modSlugs = append(modSlugs, basinBuf.layer.Slug)
	}

	if len(allChunks) > 0 {
		if err := doc.WriteChunks(allChunks); err != nil {
			return Result{}, fmt.Errorf("write hydrology chunks: %w", err)
		}
	}

	// 7. Extract canonical river edges and junction/outlet vertices.
	riversWritten := 0
	lockedRiversKept := 0
	junctionsWritten := 0
	outletsWritten := 0

	if *opts.ExtractRivers {
		riverEdges, riverVerts, jCount, oCount := extractRivers(
			doc, grid, neighbors, elev, ocean, dirBuf.values, flowBuf.values, opts.RiverThreshold,
		)
		w, kept, err := doc.ReplaceUnlockedEdgesByKind("river", riverEdges)
		if err != nil {
			return Result{}, fmt.Errorf("write river edges: %w", err)
		}
		riversWritten = w
		lockedRiversKept = kept

		if *opts.ExtractVertices {
			if _, err := doc.ReplaceVerticesByKind([]string{"junction", "outlet"}, riverVerts, false); err != nil {
				return Result{}, fmt.Errorf("write river vertices: %w", err)
			}
			junctionsWritten = jCount
			outletsWritten = oCount
		}
	}

	return Result{
		OceanHexes:         oceanCount,
		LandHexes:          total - oceanCount,
		EndorheicHexes:     endorheicBelowSea,
		BasinCount:         int(nextBasin - 1),
		MaxFlowAccum:       maxFlow,
		RiverEdgesWritten:  riversWritten,
		LockedRiversKept:   lockedRiversKept,
		JunctionsWritten:   junctionsWritten,
		OutletsWritten:     outletsWritten,
		UpdatedHexes:       updatedHexes,
		LockedSkippedHexes: lockedSkipped,
		ModifiedChunks:     allRefs,
		ModifiedLayerSlugs: modSlugs,
		ElapsedMs:          float64(time.Since(start).Microseconds()) / 1000.0,
	}, nil
}

func buildNeighborTable(grid *hex.Grid) []int32 {
	cols, rows := grid.Cols, grid.Rows
	table := make([]int32, cols*rows*6)
	for row := range rows {
		rowOff := row * cols
		for col := range cols {
			h := grid.OffsetToHex(col, row)
			base := (rowOff + col) * 6
			for d := range 6 {
				if nb, ok := grid.Neighbor(h, d); ok {
					oc := grid.HexToOffset(nb)
					table[base+d] = int32(oc.Row*cols + oc.Col)
				} else {
					table[base+d] = -1
				}
			}
		}
	}
	return table
}

type pfNode struct {
	idx  int32
	elev float32
}

type pfHeap []pfNode

func (h *pfHeap) push(n pfNode) {
	*h = append(*h, n)
	i := len(*h) - 1
	for i > 0 {
		p := (i - 1) >> 1
		if (*h)[p].elev <= (*h)[i].elev {
			break
		}
		(*h)[p], (*h)[i] = (*h)[i], (*h)[p]
		i = p
	}
}

func (h *pfHeap) pop() pfNode {
	s := *h
	top := s[0]
	last := len(s) - 1
	s[0] = s[last]
	s = s[:last]
	n := len(s)
	i := 0
	for {
		l := 2*i + 1
		if l >= n {
			break
		}
		smallest := l
		if r := l + 1; r < n && s[r].elev < s[l].elev {
			smallest = r
		}
		if s[i].elev <= s[smallest].elev {
			break
		}
		s[i], s[smallest] = s[smallest], s[i]
		i = smallest
	}
	*h = s
	return top
}

func priorityFloodFill(grid *hex.Grid, neighbors []int32, elev []float32, ocean []bool, filled []float32, maxFillDepth float32) {
	cols, rows := grid.Cols, grid.Rows
	total := cols * rows
	visited := make([]bool, total)
	heap := make(pfHeap, 0, cols*2+rows*2)

	for row := range rows {
		rowOff := row * cols
		for col := range cols {
			idx := rowOff + col
			isEdge := (!grid.WrapX && (col == 0 || col == cols-1)) ||
				(!grid.WrapY && (row == 0 || row == rows-1))
			if ocean[idx] || isEdge {
				visited[idx] = true
				heap.push(pfNode{idx: int32(idx), elev: elev[idx]})
			}
		}
	}

	// Toroidal fallback when there is neither ocean nor edges: seed global minimum.
	if len(heap) == 0 && total > 0 {
		minIdx := 0
		for i := 1; i < total; i++ {
			if elev[i] < elev[minIdx] {
				minIdx = i
			}
		}
		visited[minIdx] = true
		heap.push(pfNode{idx: int32(minIdx), elev: elev[minIdx]})
	}

	const eps float32 = 1e-3
	for len(heap) > 0 {
		u := heap.pop()
		base := int(u.idx) * 6
		for d := range 6 {
			v := int(neighbors[base+d])
			if v < 0 || visited[v] {
				continue
			}
			visited[v] = true
			target := u.elev + eps
			if elev[v] >= target {
				filled[v] = elev[v]
				heap.push(pfNode{idx: int32(v), elev: elev[v]})
			} else if maxFillDepth > 0 && target-elev[v] > maxFillDepth {
				// Deep depression preserved as endorheic basin.
				filled[v] = elev[v]
				heap.push(pfNode{idx: int32(v), elev: elev[v]})
			} else {
				filled[v] = target
				heap.push(pfNode{idx: int32(v), elev: target})
			}
		}
	}
}

func extractRivers(
	doc *document.Document,
	grid *hex.Grid,
	neighbors []int32,
	elev []float32,
	ocean []bool,
	dirs []uint8,
	flow []uint32,
	threshold uint32,
) ([]document.Edge, []document.Vertex, int, int) {
	cols, rows := grid.Cols, grid.Rows

	type edgeKey struct {
		q, r, dir int
	}
	type vertKey struct {
		q, r, slot int
	}

	edgeFlow := make(map[edgeKey]uint32)
	vertDegree := make(map[vertKey]int)
	outletVerts := make(map[vertKey]struct{})

	recordEdge := func(h hex.Hex, dir int, f uint32) {
		cq, cr, cdir := doc.CanonicalizeEdge(h.Q(), h.R(), dir)
		k := edgeKey{cq, cr, cdir}
		if prev, ok := edgeFlow[k]; !ok || f > prev {
			edgeFlow[k] = f
		}
	}

	for row := range rows {
		rowOff := row * cols
		for col := range cols {
			u := rowOff + col
			if ocean[u] || flow[u] < threshold {
				continue
			}
			d := dirs[u]
			if d >= 6 {
				continue
			}
			v := int(neighbors[u*6+int(d)])
			if v < 0 {
				continue
			}

			uh := grid.OffsetToHex(col, row)
			vh := grid.OffsetToHex(v%cols, v/cols)

			// Pick the lower-elevation side neighbor shared by u and v so the river
			// traces a continuous connected path of canonical hex edges.
			d1 := (int(d) + 1) % 6
			d5 := (int(d) + 5) % 6
			w1 := int(neighbors[u*6+d1])
			w2 := int(neighbors[u*6+d5])

			useLeft := true
			if w1 < 0 && w2 >= 0 {
				useLeft = false
			} else if w1 >= 0 && w2 >= 0 && elev[w2] < elev[w1] {
				useLeft = false
			}

			var uSideDir, vSideDir, sharedCorner int
			if useLeft {
				uSideDir = d1
				vSideDir = (int(d) + 2) % 6
				sharedCorner = d1
			} else {
				uSideDir = d5
				vSideDir = (int(d) + 4) % 6
				sharedCorner = int(d)
			}

			f := flow[u]
			recordEdge(uh, uSideDir, f)
			if !ocean[v] {
				recordEdge(vh, vSideDir, f)
			} else {
				vq, vr, vslot := doc.CanonicalizeVertex(uh.Q(), uh.R(), sharedCorner)
				outletVerts[vertKey{vq, vr, vslot}] = struct{}{}
			}
		}
	}

	// Compute vertex incidence from unique river edges to identify river junctions.
	edges := make([]document.Edge, 0, len(edgeFlow))
	for k, f := range edgeFlow {
		ratio := float64(f) / float64(max(uint32(1), threshold))
		width := 1.0 + math.Log2(max(1.0, ratio))*0.75
		if width > 5.5 {
			width = 5.5
		}
		edges = append(edges, document.Edge{
			Q:              k.q,
			R:              k.r,
			Dir:            k.dir,
			Kind:           "river",
			Width:          math.Round(width*100) / 100,
			PropertiesJSON: fmt.Sprintf(`{"flow_accum":%d}`, f),
		})

		// Each canonical edge (q, r, dir) connects two adjacent local corners of (q, r).
		c0q, c0r, c0s := doc.CanonicalizeVertex(k.q, k.r, k.dir)
		c1q, c1r, c1s := doc.CanonicalizeVertex(k.q, k.r, (k.dir+1)%6)
		vertDegree[vertKey{c0q, c0r, c0s}]++
		vertDegree[vertKey{c1q, c1r, c1s}]++
	}

	verts := make([]document.Vertex, 0, len(outletVerts))
	outletsCount := 0
	for k := range outletVerts {
		verts = append(verts, document.Vertex{
			Q:              k.q,
			R:              k.r,
			Corner:         k.slot,
			Kind:           "outlet",
			PropertiesJSON: `{"source":"hydrology"}`,
		})
		outletsCount++
	}
	junctionsCount := 0
	for k, deg := range vertDegree {
		if deg >= 3 {
			if _, isOutlet := outletVerts[k]; isOutlet {
				continue
			}
			verts = append(verts, document.Vertex{
				Q:              k.q,
				R:              k.r,
				Corner:         k.slot,
				Kind:           "junction",
				PropertiesJSON: fmt.Sprintf(`{"degree":%d,"source":"hydrology"}`, deg),
			})
			junctionsCount++
		}
	}

	return edges, verts, junctionsCount, outletsCount
}
