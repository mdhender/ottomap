package elevation_test

import (
	"encoding/binary"
	"errors"
	"math"
	"path/filepath"
	"testing"

	"app/pkg/document"
	"app/pkg/elevation"
	"app/pkg/hex"
)

func createTestDoc(t *testing.T, cols, rows int, wrapX bool) *document.Document {
	t.Helper()
	path := filepath.Join(t.TempDir(), "elev.ottomap")
	doc, err := document.Create(path, document.CreateOptions{
		Name:             "Elevation Test",
		Cols:             cols,
		Rows:             rows,
		Orientation:      hex.OrientationFlat,
		ApothemMeters:    5000,
		WrapX:            wrapX,
		DefaultElevation: 100,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { _ = doc.Close() })
	return doc
}

func readFloat32At(t *testing.T, doc *document.Document, slug string, col, row int) (float32, bool) {
	t.Helper()
	layer, err := doc.LayerBySlug(slug)
	if err != nil {
		t.Fatalf("LayerBySlug(%q): %v", slug, err)
	}
	cx, cy, localIdx := hex.ChunkCoord(col, row)
	ch, err := doc.ReadChunkDecoded(layer.ID, cx, cy)
	if err != nil {
		t.Fatalf("ReadChunkDecoded: %v", err)
	}
	if ch == nil {
		return float32(layer.DefaultValue), false
	}
	val := math.Float32frombits(binary.LittleEndian.Uint32(ch.Data[localIdx*4 : localIdx*4+4]))
	locked := len(ch.LockMask) == document.LockMaskBytes && document.LockBitGet(ch.LockMask, localIdx)
	return val, locked
}

func readUint8At(t *testing.T, doc *document.Document, slug string, col, row int) (uint8, bool) {
	t.Helper()
	layer, err := doc.LayerBySlug(slug)
	if err != nil {
		t.Fatalf("LayerBySlug(%q): %v", slug, err)
	}
	cx, cy, localIdx := hex.ChunkCoord(col, row)
	ch, err := doc.ReadChunkDecoded(layer.ID, cx, cy)
	if err != nil {
		t.Fatalf("ReadChunkDecoded: %v", err)
	}
	if ch == nil {
		return uint8(layer.DefaultValue), false
	}
	locked := len(ch.LockMask) == document.LockMaskBytes && document.LockBitGet(ch.LockMask, localIdx)
	return ch.Data[localIdx], locked
}

func writeFloat32Cell(t *testing.T, doc *document.Document, slug string, col, row int, val float32, lock bool) {
	t.Helper()
	layer, err := doc.LayerBySlug(slug)
	if err != nil {
		t.Fatalf("LayerBySlug(%q): %v", slug, err)
	}
	cx, cy, localIdx := hex.ChunkCoord(col, row)
	ch, err := doc.ReadChunkDecoded(layer.ID, cx, cy)
	if err != nil {
		t.Fatalf("ReadChunkDecoded: %v", err)
	}
	var data []byte
	var mask []byte
	if ch != nil {
		data = append([]byte(nil), ch.Data...)
		if len(ch.LockMask) == document.LockMaskBytes {
			mask = append([]byte(nil), ch.LockMask...)
		}
	} else {
		data = make([]byte, hex.ChunkArea*4)
		defBits := math.Float32bits(float32(layer.DefaultValue))
		for i := range hex.ChunkArea {
			binary.LittleEndian.PutUint32(data[i*4:], defBits)
		}
	}
	binary.LittleEndian.PutUint32(data[localIdx*4:], math.Float32bits(val))
	if lock {
		if mask == nil {
			mask = document.NewLockMask()
		}
		document.LockBitSet(mask, localIdx)
	}
	if err := doc.WriteChunks([]document.Chunk{{
		LayerID:  layer.ID,
		CX:       cx,
		CY:       cy,
		Encoding: document.EncodingRaw,
		Data:     data,
		LockMask: mask,
	}}); err != nil {
		t.Fatalf("WriteChunks: %v", err)
	}
}

func writeUint8Cell(t *testing.T, doc *document.Document, slug string, col, row int, val uint8, lock bool) {
	t.Helper()
	layer, err := doc.LayerBySlug(slug)
	if err != nil {
		t.Fatalf("LayerBySlug(%q): %v", slug, err)
	}
	cx, cy, localIdx := hex.ChunkCoord(col, row)
	ch, err := doc.ReadChunkDecoded(layer.ID, cx, cy)
	if err != nil {
		t.Fatalf("ReadChunkDecoded: %v", err)
	}
	var data []byte
	var mask []byte
	if ch != nil {
		data = append([]byte(nil), ch.Data...)
		if len(ch.LockMask) == document.LockMaskBytes {
			mask = append([]byte(nil), ch.LockMask...)
		}
	} else {
		data = make([]byte, hex.ChunkArea)
	}
	data[localIdx] = val
	if lock {
		if mask == nil {
			mask = document.NewLockMask()
		}
		document.LockBitSet(mask, localIdx)
	}
	if err := doc.WriteChunks([]document.Chunk{{
		LayerID:  layer.ID,
		CX:       cx,
		CY:       cy,
		Encoding: document.EncodingRaw,
		Data:     data,
		LockMask: mask,
	}}); err != nil {
		t.Fatalf("WriteChunks: %v", err)
	}
}

func TestDeriveFlatAndSlopedTerrain(t *testing.T) {
	doc := createTestDoc(t, 16, 16, false)

	// 1. Flat map at default 100m: slope = 0, local_relief = 0, hillshade = round(255*sin(45°)) = 180.
	res, err := elevation.Derive(doc, elevation.DeriveOptions{
		Azimuth:  315,
		Altitude: 45,
		ZFactor:  2.0,
	})
	if err != nil {
		t.Fatalf("Derive flat: %v", err)
	}
	if len(res.ModifiedLayerSlugs) != 3 {
		t.Fatalf("expected 3 modified layers, got %v", res.ModifiedLayerSlugs)
	}

	slopeVal, _ := readFloat32At(t, doc, "slope", 8, 8)
	reliefVal, _ := readFloat32At(t, doc, "local_relief", 8, 8)
	hillVal, _ := readUint8At(t, doc, "hillshade", 8, 8)
	if slopeVal != 0 {
		t.Errorf("flat slope = %v, want 0", slopeVal)
	}
	if reliefVal != 0 {
		t.Errorf("flat local_relief = %v, want 0", reliefVal)
	}
	if hillVal < 179 || hillVal > 181 {
		t.Errorf("flat hillshade = %d, want ~180", hillVal)
	}

	// 2. Build a mountain peak at (8,8) rising to 2500m over flat 100m terrain.
	// With NW light (315°), the NW slope (7,7) faces the light (brighter than 180)
	// and the SE slope (9,9) faces away from the light (darker than 180).
	elevLayer, _ := doc.LayerBySlug("elevation")
	data := make([]byte, hex.ChunkArea*4)
	for row := range 16 {
		for col := range 16 {
			d := math.Hypot(float64(col-8), float64(row-8))
			z := float32(100 + 2400*math.Exp(-d*d/12.0))
			_, _, localIdx := hex.ChunkCoord(col, row)
			binary.LittleEndian.PutUint32(data[localIdx*4:], math.Float32bits(z))
		}
	}
	if err := doc.WriteChunks([]document.Chunk{{
		LayerID:  elevLayer.ID,
		CX:       0,
		CY:       0,
		Encoding: document.EncodingRaw,
		Data:     data,
	}}); err != nil {
		t.Fatalf("WriteChunks: %v", err)
	}

	if _, err := elevation.Derive(doc, elevation.DeriveOptions{
		Azimuth:  315,
		Altitude: 45,
		ZFactor:  4.0,
	}); err != nil {
		t.Fatalf("Derive peak: %v", err)
	}

	nwShade, _ := readUint8At(t, doc, "hillshade", 6, 6)
	seShade, _ := readUint8At(t, doc, "hillshade", 10, 10)
	if nwShade <= seShade {
		t.Errorf("expected NW-facing slope (%d) to be brighter than SE-facing slope (%d)", nwShade, seShade)
	}
	midSlope, _ := readFloat32At(t, doc, "slope", 6, 8)
	if midSlope <= 0.5 {
		t.Errorf("expected positive slope on mountain flank, got %v deg", midSlope)
	}
	peakRelief, _ := readFloat32At(t, doc, "local_relief", 8, 8)
	if peakRelief <= 100 {
		t.Errorf("expected significant local_relief at peak, got %v m", peakRelief)
	}
}

func TestGenerateAndDeriveRespectPerHexLocks(t *testing.T) {
	doc := createTestDoc(t, 24, 24, false)

	// Lock a hand-edited elevation hex at (5,5) = 3333m and a hand-edited hillshade hex at (6,6) = 42.
	writeFloat32Cell(t, doc, "elevation", 5, 5, 3333, true)
	writeUint8Cell(t, doc, "hillshade", 6, 6, 42, true)
	writeFloat32Cell(t, doc, "slope", 7, 7, 29.5, true)

	// Run noise generation + derived layers.
	res, err := elevation.Generate(doc, elevation.GenerateOptions{
		Mode:      elevation.ModeNoise,
		Seed:      1337,
		Amplitude: 1500,
		Frequency: 3.0,
		Octaves:   4,
	})
	if err != nil {
		t.Fatalf("Generate noise: %v", err)
	}
	if res.LockedSkippedHexes != 1 {
		t.Errorf("elevation LockedSkippedHexes = %d, want 1", res.LockedSkippedHexes)
	}
	if res.Derived == nil || res.Derived.LockedSkippedHexes != 2 {
		t.Errorf("derived LockedSkippedHexes = %+v, want 2 (hillshade + slope)", res.Derived)
	}

	// Verify locked values remained verbatim and lock bits are still set.
	elevVal, elevLocked := readFloat32At(t, doc, "elevation", 5, 5)
	if elevVal != 3333 || !elevLocked {
		t.Errorf("locked elevation (5,5) = (%v, locked=%v), want (3333, true)", elevVal, elevLocked)
	}
	hillVal, hillLocked := readUint8At(t, doc, "hillshade", 6, 6)
	if hillVal != 42 || !hillLocked {
		t.Errorf("locked hillshade (6,6) = (%d, locked=%v), want (42, true)", hillVal, hillLocked)
	}
	slopeVal, slopeLocked := readFloat32At(t, doc, "slope", 7, 7)
	if slopeVal != 29.5 || !slopeLocked {
		t.Errorf("locked slope (7,7) = (%v, locked=%v), want (29.5, true)", slopeVal, slopeLocked)
	}

	// Run mountain range & valley carving directly across (5,5) — must still preserve 3333m!
	if _, err := elevation.Generate(doc, elevation.GenerateOptions{
		Mode:      elevation.ModeMountainRange,
		Amplitude: 2000,
		Width:     6,
		Waypoints: []elevation.OffsetPoint{{Col: 2, Row: 5}, {Col: 10, Row: 5}},
	}); err != nil {
		t.Fatalf("Generate mountain_range: %v", err)
	}
	elevValAfterRange, _ := readFloat32At(t, doc, "elevation", 5, 5)
	if elevValAfterRange != 3333 {
		t.Errorf("mountain range overwrote locked elevation: got %v, want 3333", elevValAfterRange)
	}

	// Unlocked hex on the ridge (8,5) should have risen significantly.
	beforeCarve, _ := readFloat32At(t, doc, "elevation", 8, 5)
	if _, err := elevation.Generate(doc, elevation.GenerateOptions{
		Mode:      elevation.ModeValley,
		Amplitude: 800,
		Width:     5,
		Profile:   "v",
		Waypoints: []elevation.OffsetPoint{{Col: 2, Row: 5}, {Col: 12, Row: 5}},
	}); err != nil {
		t.Fatalf("Generate valley: %v", err)
	}
	afterCarve, _ := readFloat32At(t, doc, "elevation", 8, 5)
	if afterCarve >= beforeCarve-200 {
		t.Errorf("valley carving did not lower unlocked hex (8,5): before=%v, after=%v", beforeCarve, afterCarve)
	}
	elevValAfterValley, elevStillLocked := readFloat32At(t, doc, "elevation", 5, 5)
	if elevValAfterValley != 3333 || !elevStillLocked {
		t.Errorf("valley carving overwrote locked hex (5,5): (%v, locked=%v)", elevValAfterValley, elevStillLocked)
	}
}

func TestGenerateRespectsWholeLayerLock(t *testing.T) {
	doc := createTestDoc(t, 12, 12, false)
	elevLayer, err := doc.LayerBySlug("elevation")
	if err != nil {
		t.Fatalf("LayerBySlug: %v", err)
	}
	locked := true
	if _, err := doc.UpdateLayer(elevLayer.ID, document.UpdateLayerOptions{IsLocked: &locked}); err != nil {
		t.Fatalf("UpdateLayer: %v", err)
	}

	_, err = elevation.Generate(doc, elevation.GenerateOptions{Mode: elevation.ModeNoise})
	if !errors.Is(err, elevation.ErrLayerLocked) {
		t.Fatalf("expected ErrLayerLocked, got %v", err)
	}
}
