package climate_test

import (
	"encoding/binary"
	"math"
	"path/filepath"
	"testing"

	"app/pkg/climate"
	"app/pkg/document"
	"app/pkg/hex"
)

func createTestDoc(t *testing.T, cols, rows int) *document.Document {
	t.Helper()
	path := filepath.Join(t.TempDir(), "climate.ottomap")
	doc, err := document.Create(path, document.CreateOptions{
		Name:             "Climate Test",
		Cols:             cols,
		Rows:             rows,
		Orientation:      hex.OrientationFlat,
		ApothemMeters:    25000,
		DefaultElevation: 100,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { _ = doc.Close() })
	return doc
}

func writeElevation(t *testing.T, doc *document.Document, vals []float32) {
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

func readInt16At(t *testing.T, doc *document.Document, slug string, col, row int) (int16, bool) {
	t.Helper()
	layer, _ := doc.LayerBySlug(slug)
	cx, cy, localIdx := hex.ChunkCoord(col, row)
	c, err := doc.ReadChunkDecoded(layer.ID, cx, cy)
	if err != nil {
		t.Fatalf("ReadChunkDecoded %s: %v", slug, err)
	}
	locked := len(c.LockMask) == document.LockMaskBytes && document.LockBitGet(c.LockMask, localIdx)
	return int16(binary.LittleEndian.Uint16(c.Data[localIdx*2 : localIdx*2+2])), locked
}

func readUint16At(t *testing.T, doc *document.Document, slug string, col, row int) (uint16, bool) {
	t.Helper()
	layer, _ := doc.LayerBySlug(slug)
	cx, cy, localIdx := hex.ChunkCoord(col, row)
	c, err := doc.ReadChunkDecoded(layer.ID, cx, cy)
	if err != nil {
		t.Fatalf("ReadChunkDecoded %s: %v", slug, err)
	}
	locked := len(c.LockMask) == document.LockMaskBytes && document.LockBitGet(c.LockMask, localIdx)
	return binary.LittleEndian.Uint16(c.Data[localIdx*2 : localIdx*2+2]), locked
}

func TestClimateLapseRateAndOrographicRainShadow(t *testing.T) {
	const cols, rows = 32, 32
	doc := createTestDoc(t, cols, rows)

	// West ocean (cols 0..7), coastal plain (8..13), high north-south mountain range (14..16), leeward plain (17..31).
	elev := make([]float32, cols*rows)
	for r := range rows {
		for c := range cols {
			switch {
			case c <= 7:
				elev[r*cols+c] = -300
			case c >= 14 && c <= 16:
				elev[r*cols+c] = 2800
			default:
				elev[r*cols+c] = 150
			}
		}
	}
	writeElevation(t, doc, elev)

	opts := climate.DefaultOptions()
	f := false
	opts.UsePlanetaryWinds = &f
	opts.WindDirectionDeg = 270 // westerlies blowing west-to-east across the mountain range
	res, err := climate.Compute(doc, opts)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if res.DistinctBiomes < 4 {
		t.Errorf("expected at least 4 distinct biomes, got %d", res.DistinctBiomes)
	}

	// Equator (row 16) should be warmer than north pole edge (row 0) at same elevation.
	eqTemp, _ := readInt16At(t, doc, "temperature", 10, 16)
	poleTemp, _ := readInt16At(t, doc, "temperature", 10, 0)
	if eqTemp <= poleTemp {
		t.Errorf("expected equator temp (%d) > pole temp (%d)", eqTemp, poleTemp)
	}

	// Mountain peak (col 15) should be significantly colder than plain (col 10) at same latitude.
	peakTemp, _ := readInt16At(t, doc, "temperature", 15, 16)
	if peakTemp >= eqTemp-100 {
		t.Errorf("expected mountain peak temp (%d) << plain temp (%d)", peakTemp, eqTemp)
	}

	// Windward slope (col 14) should receive more precipitation than leeward rain shadow (col 22).
	windwardPrecip, _ := readUint16At(t, doc, "precipitation", 14, 16)
	leewardPrecip, _ := readUint16At(t, doc, "precipitation", 22, 16)
	if windwardPrecip <= leewardPrecip {
		t.Errorf("expected windward precip (%d mm) > leeward rain shadow (%d mm)", windwardPrecip, leewardPrecip)
	}
}

func TestClimatePreservesLocksAndUsesLockedBoundaryConditions(t *testing.T) {
	const cols, rows = 16, 16
	doc := createTestDoc(t, cols, rows)

	elev := make([]float32, cols*rows)
	for i := range elev {
		elev[i] = 200
	}
	writeElevation(t, doc, elev)

	// Cell A (4,8): lock temperature to +30.0°C (300) and precipitation to 2500mm -> unlocked biome MUST become tropical rainforest (3)!
	// Cell B (6,8): lock biome to Desert (7) directly -> biome MUST stay Desert (7).
	cxA, cyA, idxA := hex.ChunkCoord(4, 8)
	_, _, idxB := hex.ChunkCoord(6, 8)

	tempLayer, _ := doc.LayerBySlug("temperature")
	tempData := make([]byte, hex.ChunkArea*2)
	binary.LittleEndian.PutUint16(tempData[idxA*2:], uint16(int16(300)))
	tempMask := document.NewLockMask()
	document.LockBitSet(tempMask, idxA)

	precipLayer, _ := doc.LayerBySlug("precipitation")
	precipData := make([]byte, hex.ChunkArea*2)
	binary.LittleEndian.PutUint16(precipData[idxA*2:], 2500)
	precipMask := document.NewLockMask()
	document.LockBitSet(precipMask, idxA)

	biomeLayer, _ := doc.LayerBySlug("biome")
	biomeData := make([]byte, hex.ChunkArea*2)
	binary.LittleEndian.PutUint16(biomeData[idxB*2:], climate.BiomeDesert)
	biomeMask := document.NewLockMask()
	document.LockBitSet(biomeMask, idxB)

	if err := doc.WriteChunks([]document.Chunk{
		{LayerID: tempLayer.ID, CX: cxA, CY: cyA, Encoding: document.EncodingRaw, Data: tempData, LockMask: tempMask},
		{LayerID: precipLayer.ID, CX: cxA, CY: cyA, Encoding: document.EncodingRaw, Data: precipData, LockMask: precipMask},
		{LayerID: biomeLayer.ID, CX: cxA, CY: cyA, Encoding: document.EncodingRaw, Data: biomeData, LockMask: biomeMask},
	}); err != nil {
		t.Fatalf("WriteChunks locks: %v", err)
	}

	res, err := climate.Compute(doc, climate.DefaultOptions())
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if res.LockedSkippedHexes < 3 {
		t.Errorf("LockedSkippedHexes = %d, want >= 3", res.LockedSkippedHexes)
	}

	gotTemp, tLock := readInt16At(t, doc, "temperature", 4, 8)
	if gotTemp != 300 || !tLock {
		t.Errorf("locked temp (4,8) = (%d, %v), want (300, true)", gotTemp, tLock)
	}
	gotPrecip, pLock := readUint16At(t, doc, "precipitation", 4, 8)
	if gotPrecip != 2500 || !pLock {
		t.Errorf("locked precip (4,8) = (%d, %v), want (2500, true)", gotPrecip, pLock)
	}
	gotBiomeA, _ := readUint16At(t, doc, "biome", 4, 8)
	if gotBiomeA != climate.BiomeTropicalRainforest {
		t.Errorf("biome at (4,8) derived from locked temp/precip = %d, want %d (Tropical Rainforest)", gotBiomeA, climate.BiomeTropicalRainforest)
	}
	gotBiomeB, bLock := readUint16At(t, doc, "biome", 6, 8)
	if gotBiomeB != climate.BiomeDesert || !bLock {
		t.Errorf("locked biome (6,8) = (%d, %v), want (%d, true)", gotBiomeB, bLock, climate.BiomeDesert)
	}
}
