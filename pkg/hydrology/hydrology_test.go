package hydrology_test

import (
	"encoding/binary"
	"math"
	"path/filepath"
	"testing"

	"app/pkg/document"
	"app/pkg/hex"
	"app/pkg/hydrology"
)

func createTestDoc(t *testing.T, cols, rows int) *document.Document {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hydro.ottomap")
	doc, err := document.Create(path, document.CreateOptions{
		Name:             "Hydro Test",
		Cols:             cols,
		Rows:             rows,
		Orientation:      hex.OrientationFlat,
		ApothemMeters:    5000,
		DefaultElevation: 100,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { _ = doc.Close() })
	return doc
}

func writeElevationGrid(t *testing.T, doc *document.Document, vals []float32) {
	t.Helper()
	meta := doc.Meta()
	layer, err := doc.LayerBySlug("elevation")
	if err != nil {
		t.Fatalf("LayerBySlug elevation: %v", err)
	}
	cxCount, cyCount := hex.ChunkCount(meta.Cols, meta.Rows)
	var chunks []document.Chunk
	for cy := range cyCount {
		for cx := range cxCount {
			data := make([]byte, hex.ChunkArea*4)
			col0, row0, col1, row1 := hex.ChunkBounds(cx, cy, meta.Cols, meta.Rows)
			for r := row0; r < row1; r++ {
				for c := col0; c < col1; c++ {
					localIdx := (r-row0)*hex.ChunkSize + (c - col0)
					binary.LittleEndian.PutUint32(data[localIdx*4:], math.Float32bits(vals[r*meta.Cols+c]))
				}
			}
			chunks = append(chunks, document.Chunk{
				LayerID:  layer.ID,
				CX:       cx,
				CY:       cy,
				Encoding: document.EncodingRaw,
				Data:     data,
			})
		}
	}
	if err := doc.WriteChunks(chunks); err != nil {
		t.Fatalf("WriteChunks elevation: %v", err)
	}
}

func readUint8At(t *testing.T, doc *document.Document, slug string, col, row int) (uint8, bool) {
	t.Helper()
	layer, err := doc.LayerBySlug(slug)
	if err != nil {
		t.Fatalf("LayerBySlug %s: %v", slug, err)
	}
	cx, cy, localIdx := hex.ChunkCoord(col, row)
	c, err := doc.ReadChunkDecoded(layer.ID, cx, cy)
	if err != nil {
		t.Fatalf("ReadChunkDecoded %s (%d,%d): err=%v", slug, cx, cy, err)
	}
	locked := len(c.LockMask) == document.LockMaskBytes && document.LockBitGet(c.LockMask, localIdx)
	return c.Data[localIdx], locked
}

func readUint32At(t *testing.T, doc *document.Document, slug string, col, row int) (uint32, bool) {
	t.Helper()
	layer, err := doc.LayerBySlug(slug)
	if err != nil {
		t.Fatalf("LayerBySlug %s: %v", slug, err)
	}
	cx, cy, localIdx := hex.ChunkCoord(col, row)
	c, err := doc.ReadChunkDecoded(layer.ID, cx, cy)
	if err != nil {
		t.Fatalf("ReadChunkDecoded %s (%d,%d): err=%v", slug, cx, cy, err)
	}
	locked := len(c.LockMask) == document.LockMaskBytes && document.LockBitGet(c.LockMask, localIdx)
	return binary.LittleEndian.Uint32(c.Data[localIdx*4 : localIdx*4+4]), locked
}

func TestOceanConnectivityExcludesEnclosedDepression(t *testing.T) {
	const cols, rows = 16, 16
	doc := createTestDoc(t, cols, rows)

	// Border is ocean (-50m), interior is land (+300m), except an enclosed crater at (8,8) at -120m.
	elev := make([]float32, cols*rows)
	for r := range rows {
		for c := range cols {
			if r == 0 || r == rows-1 || c == 0 || c == cols-1 {
				elev[r*cols+c] = -50
			} else {
				elev[r*cols+c] = 300
			}
		}
	}
	elev[8*cols+8] = -120

	mask := hydrology.OceanMask(doc.Grid(), elev, 0)
	if !mask[0] {
		t.Fatal("expected border hex (0,0) to be ocean")
	}
	if mask[8*cols+8] {
		t.Fatal("expected enclosed below-sea-level depression (8,8) NOT to be ocean")
	}

	writeElevationGrid(t, doc, elev)
	res, err := hydrology.Compute(doc, hydrology.DefaultOptions())
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if res.EndorheicHexes != 1 {
		t.Errorf("EndorheicHexes = %d, want 1", res.EndorheicHexes)
	}
	if res.OceanHexes != (cols*2 + (rows-2)*2) {
		t.Errorf("OceanHexes = %d, want %d", res.OceanHexes, cols*2+(rows-2)*2)
	}
}

func TestHydrologyFlowBasinsAndRivers(t *testing.T) {
	const cols, rows = 24, 24
	doc := createTestDoc(t, cols, rows)

	// West-to-east slope draining into an eastern ocean (cols >= 20), with a central valley trough at row 12.
	elev := make([]float32, cols*rows)
	for r := range rows {
		for c := range cols {
			if c >= 20 {
				elev[r*cols+c] = -100
				continue
			}
			distFromValley := math.Abs(float64(r - 12))
			elev[r*cols+c] = float32(1500 - c*70 + int(distFromValley*45))
		}
	}
	writeElevationGrid(t, doc, elev)

	opts := hydrology.DefaultOptions()
	opts.RiverThreshold = 15
	res, err := hydrology.Compute(doc, opts)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}

	if res.OceanHexes == 0 || res.LandHexes == 0 {
		t.Fatalf("expected both ocean and land hexes, got ocean=%d land=%d", res.OceanHexes, res.LandHexes)
	}
	if res.BasinCount == 0 {
		t.Fatal("expected at least 1 drainage basin")
	}
	if res.MaxFlowAccum < 50 {
		t.Errorf("expected significant flow accumulation along valley, got MaxFlowAccum=%d", res.MaxFlowAccum)
	}
	if res.RiverEdgesWritten == 0 {
		t.Errorf("expected river edges extracted, got 0")
	}
	if res.OutletsWritten == 0 {
		t.Errorf("expected at least 1 ocean outlet vertex, got 0")
	}

	edges, err := doc.Edges()
	if err != nil {
		t.Fatalf("Edges: %v", err)
	}
	if len(edges) != res.RiverEdgesWritten {
		t.Errorf("stored edges = %d, want %d", len(edges), res.RiverEdgesWritten)
	}
}

func TestHydrologyPreservesHexLocksAndLockedRiverEdges(t *testing.T) {
	const cols, rows = 20, 20
	doc := createTestDoc(t, cols, rows)

	elev := make([]float32, cols*rows)
	for r := range rows {
		for c := range cols {
			if c >= 17 {
				elev[r*cols+c] = -40
			} else {
				elev[r*cols+c] = float32(1000 - c*50 + int(math.Abs(float64(r-10))*30))
			}
		}
	}
	writeElevationGrid(t, doc, elev)

	// Lock a hex on drainage_dir (value 3), flow_accum (value 777), and drainage_basin (value 999).
	lockCol, lockRow := 6, 10
	cx, cy, localIdx := hex.ChunkCoord(lockCol, lockRow)
	lockMask := document.NewLockMask()
	document.LockBitSet(lockMask, localIdx)

	dirLayer, _ := doc.LayerBySlug("drainage_dir")
	dirData := make([]byte, hex.ChunkArea)
	dirData[localIdx] = 3

	flowLayer, _ := doc.LayerBySlug("flow_accum")
	flowData := make([]byte, hex.ChunkArea*4)
	binary.LittleEndian.PutUint32(flowData[localIdx*4:], 777)

	basinLayer, _ := doc.LayerBySlug("drainage_basin")
	basinData := make([]byte, hex.ChunkArea*4)
	binary.LittleEndian.PutUint32(basinData[localIdx*4:], 999)

	if err := doc.WriteChunks([]document.Chunk{
		{LayerID: dirLayer.ID, CX: cx, CY: cy, Encoding: document.EncodingRaw, Data: dirData, LockMask: lockMask},
		{LayerID: flowLayer.ID, CX: cx, CY: cy, Encoding: document.EncodingRaw, Data: flowData, LockMask: lockMask},
		{LayerID: basinLayer.ID, CX: cx, CY: cy, Encoding: document.EncodingRaw, Data: basinData, LockMask: lockMask},
	}); err != nil {
		t.Fatalf("WriteChunks locks: %v", err)
	}

	// Add a hand-locked river edge that must survive extraction.
	lockedRiver, err := doc.UpsertEdge(document.Edge{
		Q:        2,
		R:        2,
		Dir:      0,
		Kind:     "river",
		Name:     "Sacred Canal",
		Width:    3.5,
		IsLocked: true,
	})
	if err != nil {
		t.Fatalf("UpsertEdge locked river: %v", err)
	}

	opts := hydrology.DefaultOptions()
	opts.RiverThreshold = 10
	res, err := hydrology.Compute(doc, opts)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}

	if res.LockedSkippedHexes < 3 {
		t.Errorf("LockedSkippedHexes = %d, want >= 3", res.LockedSkippedHexes)
	}
	if res.LockedRiversKept != 1 {
		t.Errorf("LockedRiversKept = %d, want 1", res.LockedRiversKept)
	}

	gotDir, dirLocked := readUint8At(t, doc, "drainage_dir", lockCol, lockRow)
	if gotDir != 3 || !dirLocked {
		t.Errorf("drainage_dir (%d,%d) = (%d, locked=%v), want (3, true)", lockCol, lockRow, gotDir, dirLocked)
	}
	gotFlow, flowLocked := readUint32At(t, doc, "flow_accum", lockCol, lockRow)
	if gotFlow != 777 || !flowLocked {
		t.Errorf("flow_accum (%d,%d) = (%d, locked=%v), want (777, true)", lockCol, lockRow, gotFlow, flowLocked)
	}
	gotBasin, basinLocked := readUint32At(t, doc, "drainage_basin", lockCol, lockRow)
	if gotBasin != 999 || !basinLocked {
		t.Errorf("drainage_basin (%d,%d) = (%d, locked=%v), want (999, true)", lockCol, lockRow, gotBasin, basinLocked)
	}

	edges, err := doc.Edges()
	if err != nil {
		t.Fatalf("Edges: %v", err)
	}
	foundLocked := false
	for _, e := range edges {
		if e.Q == lockedRiver.Q && e.R == lockedRiver.R && e.Dir == lockedRiver.Dir && e.Kind == "river" {
			foundLocked = true
			if !e.IsLocked || e.Name != "Sacred Canal" || e.Width != 3.5 {
				t.Errorf("locked river modified: %+v", e)
			}
		}
	}
	if !foundLocked {
		t.Error("hand-locked river edge was deleted during extraction")
	}
}
