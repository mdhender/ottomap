package feature_test

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/url"
	"testing"

	"app/handlers/chunks"
	"app/pkg/document"
	"app/pkg/hex"
	"app/tests"
)

func TestBinaryChunkSyncRoundTrip(t *testing.T) {
	client := tests.New(t)

	client.From("/").Post("/maps", url.Values{
		"name":              {"Chunk Sync World"},
		"cols":              {"128"},
		"rows":              {"128"},
		"orientation":       {"flat"},
		"apothem_meters":    {"5000"},
		"default_terrain":   {"0"},
		"default_elevation": {"100"},
	}).AssertRedirect("/maps/chunk-sync-world")

	raw := make([]byte, hex.ChunkArea*2)
	for i := range hex.ChunkArea {
		binary.LittleEndian.PutUint16(raw[i*2:], uint16(i%7))
	}
	frame := chunks.EncodeFrame([]document.Chunk{{
		CX:       0,
		CY:       0,
		Encoding: document.EncodingRaw,
		Data:     raw,
	}})

	req, err := http.NewRequest(http.MethodPut, "/api/maps/chunk-sync-world/layers/2/chunks", bytes.NewReader(frame))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	client.Do(req).AssertOK()

	resp := client.Get("/api/maps/chunk-sync-world/layers/2/chunks").AssertOK()
	decoded, err := chunks.DecodeFrame(2, []byte(resp.Body))
	if err != nil {
		t.Fatalf("DecodeFrame: %v", err)
	}
	if len(decoded) != 1 || decoded[0].CX != 0 || decoded[0].CY != 0 {
		t.Fatalf("unexpected decoded chunks: %+v", decoded)
	}
	if !bytes.Equal(decoded[0].Data, raw) {
		t.Fatal("binary chunk round-trip payload mismatch")
	}
}
