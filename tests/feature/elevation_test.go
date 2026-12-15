package feature_test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"testing"

	"app/handlers/chunks"
	"app/pkg/document"
	"app/pkg/elevation"
	"app/pkg/hex"
	"app/tests"
)

func TestElevationGenerationAndHillshadeRespectLocks(t *testing.T) {
	client := tests.New(t)

	client.From("/").Post("/maps", url.Values{
		"name":              {"Alpine Realm"},
		"cols":              {"32"},
		"rows":              {"32"},
		"orientation":       {"flat"},
		"apothem_meters":    {"5000"},
		"default_terrain":   {"0"},
		"default_elevation": {"100"},
	}).AssertRedirect("/maps/alpine-realm")

	// Layer 1 is elevation (float32). Put a locked peak of 4200m at (4,4) via binary chunk API.
	elevData := make([]byte, hex.ChunkArea*4)
	for i := range hex.ChunkArea {
		binary.LittleEndian.PutUint32(elevData[i*4:], math.Float32bits(100))
	}
	_, _, lockIdx := hex.ChunkCoord(4, 4)
	binary.LittleEndian.PutUint32(elevData[lockIdx*4:], math.Float32bits(4200))
	lockMask := document.NewLockMask()
	document.LockBitSet(lockMask, lockIdx)

	frame := chunks.EncodeFrame([]document.Chunk{{
		CX:       0,
		CY:       0,
		Encoding: document.EncodingRaw,
		Data:     elevData,
		LockMask: lockMask,
	}})
	req, err := http.NewRequest(http.MethodPut, "/api/maps/alpine-realm/layers/1/chunks", bytes.NewReader(frame))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	client.Do(req).AssertOK()

	// Generate procedural noise elevation + derived slope/relief/hillshade.
	genResp := client.PostJSON("/api/maps/alpine-realm/elevations", map[string]any{
		"mode":      "noise",
		"seed":      99,
		"amplitude": 1800,
		"frequency": 3.0,
		"octaves":   4,
	}).AssertOK()

	var genResult elevation.GenerateResult
	if err := json.Unmarshal([]byte(genResp.Body), &genResult); err != nil {
		t.Fatalf("unmarshal generate result: %v", err)
	}
	if genResult.LockedSkippedHexes != 1 {
		t.Errorf("LockedSkippedHexes = %d, want 1", genResult.LockedSkippedHexes)
	}
	if genResult.UpdatedHexes == 0 {
		t.Error("expected UpdatedHexes > 0")
	}
	if genResult.Derived == nil || len(genResult.Derived.ModifiedLayerSlugs) != 3 {
		t.Errorf("expected 3 derived layers updated, got %+v", genResult.Derived)
	}

	// Read back elevation chunk via binary API and verify (4,4) is still 4200m and locked.
	elevResp := client.Get("/api/maps/alpine-realm/layers/1/chunks").AssertOK()
	decodedElev, err := chunks.DecodeFrame(1, []byte(elevResp.Body))
	if err != nil || len(decodedElev) != 1 {
		t.Fatalf("DecodeFrame elevation: %v (len=%d)", err, len(decodedElev))
	}
	gotElev := math.Float32frombits(binary.LittleEndian.Uint32(decodedElev[0].Data[lockIdx*4 : lockIdx*4+4]))
	if gotElev != 4200 {
		t.Errorf("locked elevation (4,4) = %v, want 4200", gotElev)
	}
	if !document.LockBitGet(decodedElev[0].LockMask, lockIdx) {
		t.Error("expected lock bit at (4,4) to remain set after generation")
	}

	// Find hillshade layer ID (seeded as layer 13 in Fantasy World preset), lock a cell with value 77,
	// then recompute hillshade with a different sun azimuth and verify (4,4) stays 77.
	hillResp := client.Get("/api/maps/alpine-realm/layers/13/chunks").AssertOK()
	decodedHill, err := chunks.DecodeFrame(13, []byte(hillResp.Body))
	if err != nil || len(decodedHill) != 1 {
		t.Fatalf("DecodeFrame hillshade: %v (len=%d)", err, len(decodedHill))
	}
	hillData := append([]byte(nil), decodedHill[0].Data...)
	hillData[lockIdx] = 77
	hillMask := document.NewLockMask()
	document.LockBitSet(hillMask, lockIdx)

	hillFrame := chunks.EncodeFrame([]document.Chunk{{
		CX:       0,
		CY:       0,
		Encoding: document.EncodingRaw,
		Data:     hillData,
		LockMask: hillMask,
	}})
	req2, err := http.NewRequest(http.MethodPut, "/api/maps/alpine-realm/layers/13/chunks", bytes.NewReader(hillFrame))
	if err != nil {
		t.Fatalf("NewRequest hillshade: %v", err)
	}
	req2.Header.Set("Content-Type", "application/octet-stream")
	client.Do(req2).AssertOK()

	deriveResp := client.PostJSON("/api/maps/alpine-realm/hillshades", map[string]any{
		"azimuth":  135,
		"altitude": 35,
		"z_factor": 3.0,
	}).AssertOK()

	var deriveResult elevation.DeriveResult
	if err := json.Unmarshal([]byte(deriveResp.Body), &deriveResult); err != nil {
		t.Fatalf("unmarshal derive result: %v", err)
	}
	if deriveResult.LockedSkippedHexes != 1 {
		t.Errorf("derive LockedSkippedHexes = %d, want 1", deriveResult.LockedSkippedHexes)
	}

	hillResp2 := client.Get("/api/maps/alpine-realm/layers/13/chunks").AssertOK()
	decodedHill2, err := chunks.DecodeFrame(13, []byte(hillResp2.Body))
	if err != nil || len(decodedHill2) != 1 {
		t.Fatalf("DecodeFrame hillshade after derive: %v", err)
	}
	if decodedHill2[0].Data[lockIdx] != 77 {
		t.Errorf("locked hillshade (4,4) = %d, want 77", decodedHill2[0].Data[lockIdx])
	}
	if !document.LockBitGet(decodedHill2[0].LockMask, lockIdx) {
		t.Error("expected hillshade lock bit to remain set")
	}

	// Invalid mode returns 422.
	client.PostJSON("/api/maps/alpine-realm/elevations", map[string]any{
		"mode": "volcanoes_invalid",
	}).AssertStatus(http.StatusUnprocessableEntity)
}
