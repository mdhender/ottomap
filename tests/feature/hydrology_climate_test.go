package feature_test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/queuetest"

	"app/handlers/chunks"
	"app/jobs"
	"app/pkg/climate"
	"app/pkg/document"
	"app/pkg/hex"
	"app/tests"
)

func TestHydrologyAndClimateJobsDispatchViaQueue(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)

	client.From("/").Post("/maps", url.Values{
		"name":              {"Queue World"},
		"cols":              {"24"},
		"rows":              {"24"},
		"orientation":       {"flat"},
		"apothem_meters":    {"5000"},
		"default_terrain":   {"0"},
		"default_elevation": {"100"},
	}).AssertRedirect("/maps/queue-world")

	hResp := client.PostJSON("/api/maps/queue-world/hydrology", map[string]any{
		"sea_level":       0,
		"river_threshold": 12,
	}).AssertStatus(http.StatusAccepted)

	var hJob jobs.SimulationStatus
	if err := json.Unmarshal([]byte(hResp.Body), &hJob); err != nil {
		t.Fatalf("unmarshal hydrology job: %v", err)
	}
	if hJob.Status != "queued" || hJob.Kind != "hydrology" || hJob.ID == "" {
		t.Errorf("unexpected hydrology job status: %+v", hJob)
	}
	queued.AssertPushed(func(j queuetest.Job[jobs.RunHydrology]) bool {
		return j.Job.MapSlug == "queue-world" && j.Job.JobID == hJob.ID
	})

	// Poll status endpoint returns the queued job.
	pollResp := client.Get("/api/maps/queue-world/simulations/" + hJob.ID).AssertOK()
	var polled jobs.SimulationStatus
	if err := json.Unmarshal([]byte(pollResp.Body), &polled); err != nil {
		t.Fatalf("unmarshal polled status: %v", err)
	}
	if polled.ID != hJob.ID || polled.Status != "queued" {
		t.Errorf("polled status = %+v, want queued %s", polled, hJob.ID)
	}

	// Dispatch climate job.
	cResp := client.PostJSON("/api/maps/queue-world/climate", map[string]any{
		"min_latitude": -60,
		"max_latitude": 60,
	}).AssertStatus(http.StatusAccepted)

	var cJob jobs.SimulationStatus
	if err := json.Unmarshal([]byte(cResp.Body), &cJob); err != nil {
		t.Fatalf("unmarshal climate job: %v", err)
	}
	if cJob.Status != "queued" || cJob.Kind != "climate" {
		t.Errorf("unexpected climate job status: %+v", cJob)
	}
	queued.AssertPushed(func(j queuetest.Job[jobs.RunClimate]) bool {
		return j.Job.MapSlug == "queue-world" && j.Job.JobID == cJob.ID
	})

	// Validation errors return 422.
	client.PostJSON("/api/maps/queue-world/climate", map[string]any{
		"min_latitude": 40,
		"max_latitude": -40,
	}).AssertStatus(http.StatusUnprocessableEntity)
}

func TestEndToEnd500x500GenerationPreservesHandLockedCells(t *testing.T) {
	client := tests.New(t)

	client.From("/").Post("/maps", url.Values{
		"name":              {"Marajanda 500"},
		"cols":              {"500"},
		"rows":              {"500"},
		"orientation":       {"flat"},
		"apothem_meters":    {"10000"},
		"default_terrain":   {"0"},
		"default_elevation": {"100"},
	}).AssertRedirect("/maps/marajanda-500")

	// 1. Lock a hand-edited elevation cell at (120, 120) = 3850m before generating elevation.
	lockCol, lockRow := 120, 120
	lockCX, lockCY, lockIdx := hex.ChunkCoord(lockCol, lockRow)
	elevData := make([]byte, hex.ChunkArea*4)
	for i := range hex.ChunkArea {
		binary.LittleEndian.PutUint32(elevData[i*4:], math.Float32bits(100))
	}
	binary.LittleEndian.PutUint32(elevData[lockIdx*4:], math.Float32bits(3850))
	lockMask := document.NewLockMask()
	document.LockBitSet(lockMask, lockIdx)

	putChunk := func(layerID int64, data []byte, mask []byte) {
		t.Helper()
		frame := chunks.EncodeFrame([]document.Chunk{{
			CX:       lockCX,
			CY:       lockCY,
			Encoding: document.EncodingRaw,
			Data:     data,
			LockMask: mask,
		}})
		req, err := http.NewRequest(http.MethodPut, "/api/maps/marajanda-500/layers/"+itoa(layerID)+"/chunks", bytes.NewReader(frame))
		if err != nil {
			t.Fatalf("NewRequest: %v", err)
		}
		req.Header.Set("Content-Type", "application/octet-stream")
		client.Do(req).AssertOK()
	}

	// Layer IDs in Fantasy World preset:
	// 1=elevation, 3=biome, 8=temperature, 9=precipitation, 15=drainage_dir, 16=flow_accum, 17=drainage_basin
	putChunk(1, elevData, lockMask)

	// Lock a hand-edited flow_accum cell (value 4242) and biome cell (Desert = 7) at (120, 120).
	flowData := make([]byte, hex.ChunkArea*4)
	binary.LittleEndian.PutUint32(flowData[lockIdx*4:], 4242)
	putChunk(16, flowData, lockMask)

	biomeData := make([]byte, hex.ChunkArea*2)
	binary.LittleEndian.PutUint16(biomeData[lockIdx*2:], climate.BiomeDesert)
	putChunk(3, biomeData, lockMask)

	// Add a hand-locked river edge.
	client.PostJSON("/api/maps/marajanda-500/edges", map[string]any{
		"q":         10,
		"r":         10,
		"dir":       0,
		"kind":      "river",
		"name":      "Imperial Canal",
		"width":     4.0,
		"is_locked": true,
	}).AssertStatus(http.StatusCreated)

	// 2. Generate procedural elevation across all 250,000 hexes (500 x 500).
	client.PostJSON("/api/maps/marajanda-500/elevations", map[string]any{
		"mode":             "noise",
		"seed":             42,
		"amplitude":        2200,
		"frequency":        3.5,
		"octaves":          4,
		"recompute_derive": true,
	}).AssertOK()

	// 3. Run Hydrology job end-to-end across all 250,000 hexes.
	hResp := client.PostJSON("/api/maps/marajanda-500/hydrology", map[string]any{
		"sea_level":        0,
		"fill_pits":        true,
		"extract_rivers":   true,
		"river_threshold":  120,
		"extract_vertices": true,
	}).AssertOK()

	var hJob jobs.SimulationStatus
	if err := json.Unmarshal([]byte(hResp.Body), &hJob); err != nil {
		t.Fatalf("unmarshal hydrology result: %v", err)
	}
	if hJob.Status != "completed" || hJob.Hydrology == nil {
		t.Fatalf("expected completed hydrology job, got %+v", hJob)
	}
	if hJob.Hydrology.BasinCount == 0 || hJob.Hydrology.MaxFlowAccum < 120 {
		t.Errorf("unexpected hydrology metrics on 500x500 map: %+v", hJob.Hydrology)
	}
	if hJob.Hydrology.LockedRiversKept != 1 {
		t.Errorf("LockedRiversKept = %d, want 1", hJob.Hydrology.LockedRiversKept)
	}
	if hJob.Hydrology.LockedSkippedHexes < 1 {
		t.Errorf("hydrology LockedSkippedHexes = %d, want >= 1", hJob.Hydrology.LockedSkippedHexes)
	}

	// 4. Run Climate & Biome job end-to-end across all 250,000 hexes.
	cResp := client.PostJSON("/api/maps/marajanda-500/climate", map[string]any{
		"min_latitude":              -65,
		"max_latitude":              65,
		"use_planetary_winds":       true,
		"update_natural_land_cover": true,
	}).AssertOK()

	var cJob jobs.SimulationStatus
	if err := json.Unmarshal([]byte(cResp.Body), &cJob); err != nil {
		t.Fatalf("unmarshal climate result: %v", err)
	}
	if cJob.Status != "completed" || cJob.Climate == nil {
		t.Fatalf("expected completed climate job, got %+v", cJob)
	}
	if cJob.Climate.DistinctBiomes < 4 {
		t.Errorf("expected >= 4 distinct biomes on 500x500 map, got %d", cJob.Climate.DistinctBiomes)
	}
	if cJob.Climate.LockedSkippedHexes < 1 {
		t.Errorf("climate LockedSkippedHexes = %d, want >= 1", cJob.Climate.LockedSkippedHexes)
	}

	// 5. Verify all hand-locked cells and the locked river edge survived untouched.
	readChunk := func(layerID int64) document.Chunk {
		t.Helper()
		resp := client.Get("/api/maps/marajanda-500/layers/" + itoa(layerID) + "/chunks").AssertOK()
		cs, err := chunks.DecodeFrame(layerID, []byte(resp.Body))
		if err != nil {
			t.Fatalf("DecodeFrame layer %d: err=%v", layerID, err)
		}
		for _, c := range cs {
			if c.CX == lockCX && c.CY == lockCY {
				return c
			}
		}
		t.Fatalf("chunk (%d,%d) not found on layer %d (got %d chunks)", lockCX, lockCY, layerID, len(cs))
		return document.Chunk{}
	}

	gotElevChunk := readChunk(1)
	gotElev := math.Float32frombits(binary.LittleEndian.Uint32(gotElevChunk.Data[lockIdx*4 : lockIdx*4+4]))
	if gotElev != 3850 || !document.LockBitGet(gotElevChunk.LockMask, lockIdx) {
		t.Errorf("locked elevation (120,120) = (%v, locked=%v), want (3850, true)", gotElev, document.LockBitGet(gotElevChunk.LockMask, lockIdx))
	}

	gotFlowChunk := readChunk(16)
	gotFlow := binary.LittleEndian.Uint32(gotFlowChunk.Data[lockIdx*4 : lockIdx*4+4])
	if gotFlow != 4242 || !document.LockBitGet(gotFlowChunk.LockMask, lockIdx) {
		t.Errorf("locked flow_accum (120,120) = (%d, locked=%v), want (4242, true)", gotFlow, document.LockBitGet(gotFlowChunk.LockMask, lockIdx))
	}

	gotBiomeChunk := readChunk(3)
	gotBiome := binary.LittleEndian.Uint16(gotBiomeChunk.Data[lockIdx*2 : lockIdx*2+2])
	if gotBiome != climate.BiomeDesert || !document.LockBitGet(gotBiomeChunk.LockMask, lockIdx) {
		t.Errorf("locked biome (120,120) = (%d, locked=%v), want (%d, true)", gotBiome, document.LockBitGet(gotBiomeChunk.LockMask, lockIdx), climate.BiomeDesert)
	}

	t.Logf("500x500 end-to-end: hydrology=%.1fms (basins=%d, rivers=%d) climate=%.1fms (biomes=%d)",
		hJob.Hydrology.ElapsedMs, hJob.Hydrology.BasinCount, hJob.Hydrology.RiverEdgesWritten,
		cJob.Climate.ElapsedMs, cJob.Climate.DistinctBiomes)
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := v < 0
	if neg {
		v = -v
	}
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
