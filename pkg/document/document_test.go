package document

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"app/pkg/hex"
)

func TestCreateOpenAndPreset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marajanda.ottomap")

	doc, err := Create(path, CreateOptions{
		Name:             "Kingdom of Marajanda",
		Cols:             200,
		Rows:             150,
		Orientation:      hex.OrientationFlat,
		ApothemMeters:    5000,
		DefaultTerrain:   0,
		DefaultElevation: 100.0,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := doc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer reopened.Close()

	meta := reopened.Meta()
	if meta.Name != "Kingdom of Marajanda" || meta.Cols != 200 || meta.Rows != 150 {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	if meta.Orientation != hex.OrientationFlat || meta.OffsetLayout != hex.OffsetOddQ {
		t.Fatalf("unexpected layout: %s / %s", meta.Orientation, meta.OffsetLayout)
	}

	layers, err := reopened.Layers()
	if err != nil {
		t.Fatalf("Layers: %v", err)
	}
	if len(layers) < 10 {
		t.Fatalf("expected default fantasy world layers, got %d", len(layers))
	}

	terrain, err := reopened.LayerBySlug("terrain")
	if err != nil {
		t.Fatalf("LayerBySlug(terrain): %v", err)
	}
	cats, err := reopened.Categories(terrain.ID)
	if err != nil {
		t.Fatalf("Categories(terrain): %v", err)
	}
	if len(cats) < 10 {
		t.Fatalf("expected terrestrial + marine terrain categories, got %d", len(cats))
	}

	views, err := reopened.Views()
	if err != nil {
		t.Fatalf("Views: %v", err)
	}
	if len(views) != 6 {
		t.Fatalf("expected 6 default views, got %d", len(views))
	}
}

func TestChunksLockMaskAndCompact(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chunks.ottomap")

	doc, err := Create(path, CreateOptions{
		Name: "Chunk Test",
		Cols: 128,
		Rows: 128,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	defer doc.Close()

	terrain, err := doc.LayerBySlug("terrain")
	if err != nil {
		t.Fatalf("LayerBySlug: %v", err)
	}

	// Build a 64x64 uint16 chunk (8192 bytes) with a recognizable pattern.
	raw := make([]byte, hex.ChunkArea*2)
	for i := range hex.ChunkArea {
		binary.LittleEndian.PutUint16(raw[i*2:], uint16(i%11))
	}

	mask := NewLockMask()
	LockBitSet(mask, 0)
	LockBitSet(mask, 42)
	LockBitSet(mask, 4095)

	if err := doc.WriteChunks([]Chunk{{
		LayerID:  terrain.ID,
		CX:       0,
		CY:       0,
		Data:     raw,
		LockMask: mask,
	}}); err != nil {
		t.Fatalf("WriteChunks: %v", err)
	}

	got, err := doc.ReadChunk(terrain.ID, 0, 0)
	if err != nil || got == nil {
		t.Fatalf("ReadChunk: got=%v err=%v", got, err)
	}
	if got.Encoding != EncodingRaw {
		t.Fatalf("encoding = %q, want %q", got.Encoding, EncodingRaw)
	}
	if !bytes.Equal(got.Data, raw) {
		t.Fatal("raw chunk payload mismatch")
	}
	if !LockBitGet(got.LockMask, 0) || !LockBitGet(got.LockMask, 42) || !LockBitGet(got.LockMask, 4095) || LockBitGet(got.LockMask, 1) {
		t.Fatal("lock mask bits mismatch")
	}

	// Compact should zstd-compress the chunk and remove the WAL sidecar.
	if err := doc.Compact(); err != nil {
		t.Fatalf("Compact: %v", err)
	}

	stored, err := doc.ReadChunk(terrain.ID, 0, 0)
	if err != nil || stored == nil {
		t.Fatalf("ReadChunk after Compact: %v", err)
	}
	if stored.Encoding != EncodingZstd {
		t.Fatalf("encoding after Compact = %q, want %q", stored.Encoding, EncodingZstd)
	}
	if len(stored.Data) >= len(raw) {
		t.Fatalf("expected zstd chunk (%d bytes) to be smaller than raw (%d bytes)", len(stored.Data), len(raw))
	}

	decoded, err := doc.ReadChunkDecoded(terrain.ID, 0, 0)
	if err != nil || decoded == nil {
		t.Fatalf("ReadChunkDecoded: %v", err)
	}
	if !bytes.Equal(decoded.Data, raw) {
		t.Fatal("decoded chunk payload mismatch after Compact")
	}

	if _, err := os.Stat(path + "-wal"); !os.IsNotExist(err) {
		t.Fatalf("expected WAL sidecar to be removed after Compact, stat err=%v", err)
	}
}

func TestCustomLayersAndCategoriesCRUD(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom-layers.ottomap")
	doc, err := Create(path, CreateOptions{Name: "Custom Test", Cols: 64, Rows: 64})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	defer doc.Close()

	layer, cats, err := doc.CreateLayer(CreateLayerOptions{
		Name:        "Magic Leylines",
		Kind:        "data",
		StorageType: "uint16",
		Categories: []Category{
			{Code: 0, Domain: "any", Label: "Dormant", ColorHex: "#27272a"},
			{Code: 1, Domain: "any", Label: "Arcane Node", ColorHex: "#a855f7"},
		},
	})
	if err != nil {
		t.Fatalf("CreateLayer: %v", err)
	}
	if layer.Slug != "magic_leylines" || len(cats) != 2 {
		t.Fatalf("unexpected layer/cats: %+v / %+v", layer, cats)
	}

	added, err := doc.CreateCategory(layer.ID, Category{
		Code:     -1,
		Domain:   "terrestrial",
		Label:    "Fey Nexus",
		ColorHex: "#10b981",
	})
	if err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}
	if added.Code != 2 || added.Slug != "fey_nexus" {
		t.Fatalf("unexpected added category: %+v", added)
	}

	updatedCat, err := doc.UpdateCategory(layer.ID, added.Code, Category{
		Domain:   "any",
		Label:    "Grand Nexus",
		ColorHex: "#34d399",
	})
	if err != nil {
		t.Fatalf("UpdateCategory: %v", err)
	}
	if updatedCat.Label != "Grand Nexus" || updatedCat.ColorHex != "#34d399" {
		t.Fatalf("unexpected updated category: %+v", updatedCat)
	}

	locked := true
	newName := "Arcane Leylines"
	updatedLayer, err := doc.UpdateLayer(layer.ID, UpdateLayerOptions{
		Name:     &newName,
		IsLocked: &locked,
	})
	if err != nil {
		t.Fatalf("UpdateLayer: %v", err)
	}
	if updatedLayer.Name != "Arcane Leylines" || !updatedLayer.IsLocked {
		t.Fatalf("unexpected updated layer: %+v", updatedLayer)
	}

	if err := doc.DeleteCategory(layer.ID, added.Code); err != nil {
		t.Fatalf("DeleteCategory: %v", err)
	}
	remaining, err := doc.Categories(layer.ID)
	if err != nil || len(remaining) != 2 {
		t.Fatalf("expected 2 remaining categories, got %d (err=%v)", len(remaining), err)
	}

	if err := doc.DeleteLayer(layer.ID); err != nil {
		t.Fatalf("DeleteLayer: %v", err)
	}
	if _, err := doc.LayerByID(layer.ID); err == nil {
		t.Fatal("expected deleted layer to return error")
	}
}
