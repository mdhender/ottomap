package hydrology

import (
	"encoding/binary"
	"fmt"
	"math"

	"app/pkg/document"
	"app/pkg/hex"
)

// ChunkRef identifies a chunk modified by the hydrology simulation.
type ChunkRef struct {
	LayerID   int64  `json:"layer_id"`
	LayerSlug string `json:"layer_slug"`
	CX        int    `json:"cx"`
	CY        int    `json:"cy"`
}

func chunkKey(cx, cy int) uint64 {
	return (uint64(uint32(cy)) << 32) | uint64(uint32(cx))
}

type float32LayerBuffer struct {
	layer      document.Layer
	cols       int
	rows       int
	values     []float32
	locks      []bool
	origChunks map[uint64]document.Chunk
}

func loadFloat32Layer(doc *document.Document, slug string) (*float32LayerBuffer, error) {
	layer, err := doc.LayerBySlug(slug)
	if err != nil {
		return nil, fmt.Errorf("layer %q: %w", slug, err)
	}
	if layer.StorageType != "float32" {
		return nil, fmt.Errorf("layer %q has storage_type %q, want float32", slug, layer.StorageType)
	}
	meta := doc.Meta()
	total := meta.Cols * meta.Rows
	values := make([]float32, total)
	def := float32(layer.DefaultValue)
	if def != 0 {
		for i := range values {
			values[i] = def
		}
	}
	locks := make([]bool, total)

	chunks, err := doc.ReadChunksDecoded(layer.ID)
	if err != nil {
		return nil, fmt.Errorf("read %q chunks: %w", slug, err)
	}
	origChunks := make(map[uint64]document.Chunk, len(chunks))
	for _, c := range chunks {
		origChunks[chunkKey(c.CX, c.CY)] = c
		col0, row0, col1, row1 := hex.ChunkBounds(c.CX, c.CY, meta.Cols, meta.Rows)
		for row := row0; row < row1; row++ {
			lr := row - row0
			rowOff := row * meta.Cols
			for col := col0; col < col1; col++ {
				lc := col - col0
				localIdx := lr*hex.ChunkSize + lc
				if c.Encoding == document.EncodingConst {
					if len(c.Data) >= 4 {
						values[rowOff+col] = math.Float32frombits(binary.LittleEndian.Uint32(c.Data[0:4]))
					}
				} else if localIdx*4+4 <= len(c.Data) {
					off := localIdx * 4
					values[rowOff+col] = math.Float32frombits(binary.LittleEndian.Uint32(c.Data[off : off+4]))
				}
				if len(c.LockMask) == document.LockMaskBytes && document.LockBitGet(c.LockMask, localIdx) {
					locks[rowOff+col] = true
				}
			}
		}
	}
	return &float32LayerBuffer{
		layer:      layer,
		cols:       meta.Cols,
		rows:       meta.Rows,
		values:     values,
		locks:      locks,
		origChunks: origChunks,
	}, nil
}

type uint8LayerBuffer struct {
	layer      document.Layer
	cols       int
	rows       int
	values     []uint8
	locks      []bool
	origChunks map[uint64]document.Chunk
}

func loadUint8Layer(doc *document.Document, slug string) (*uint8LayerBuffer, error) {
	layer, err := doc.LayerBySlug(slug)
	if err != nil {
		return nil, fmt.Errorf("layer %q: %w", slug, err)
	}
	if layer.StorageType != "uint8" {
		return nil, fmt.Errorf("layer %q has storage_type %q, want uint8", slug, layer.StorageType)
	}
	meta := doc.Meta()
	total := meta.Cols * meta.Rows
	values := make([]uint8, total)
	def := uint8(math.Round(layer.DefaultValue))
	if def != 0 {
		for i := range values {
			values[i] = def
		}
	}
	locks := make([]bool, total)

	chunks, err := doc.ReadChunksDecoded(layer.ID)
	if err != nil {
		return nil, fmt.Errorf("read %q chunks: %w", slug, err)
	}
	origChunks := make(map[uint64]document.Chunk, len(chunks))
	for _, c := range chunks {
		origChunks[chunkKey(c.CX, c.CY)] = c
		col0, row0, col1, row1 := hex.ChunkBounds(c.CX, c.CY, meta.Cols, meta.Rows)
		for row := row0; row < row1; row++ {
			lr := row - row0
			rowOff := row * meta.Cols
			for col := col0; col < col1; col++ {
				lc := col - col0
				localIdx := lr*hex.ChunkSize + lc
				if c.Encoding == document.EncodingConst {
					if len(c.Data) >= 1 {
						values[rowOff+col] = c.Data[0]
					}
				} else if localIdx < len(c.Data) {
					values[rowOff+col] = c.Data[localIdx]
				}
				if len(c.LockMask) == document.LockMaskBytes && document.LockBitGet(c.LockMask, localIdx) {
					locks[rowOff+col] = true
				}
			}
		}
	}
	return &uint8LayerBuffer{
		layer:      layer,
		cols:       meta.Cols,
		rows:       meta.Rows,
		values:     values,
		locks:      locks,
		origChunks: origChunks,
	}, nil
}

func (b *uint8LayerBuffer) buildDirtyChunks(dirtyChunkKeys map[uint64]struct{}) ([]document.Chunk, []ChunkRef) {
	if len(dirtyChunkKeys) == 0 {
		return nil, nil
	}
	cxCount, cyCount := hex.ChunkCount(b.cols, b.rows)
	chunks := make([]document.Chunk, 0, len(dirtyChunkKeys))
	refs := make([]ChunkRef, 0, len(dirtyChunkKeys))
	def := uint8(math.Round(b.layer.DefaultValue))

	for cy := range cyCount {
		for cx := range cxCount {
			k := chunkKey(cx, cy)
			if _, ok := dirtyChunkKeys[k]; !ok {
				continue
			}
			data := make([]byte, hex.ChunkArea)
			if def != 0 {
				for i := range data {
					data[i] = def
				}
			}
			var lockMask []byte
			if orig, ok := b.origChunks[k]; ok && len(orig.LockMask) == document.LockMaskBytes {
				lockMask = append([]byte(nil), orig.LockMask...)
			}
			col0, row0, col1, row1 := hex.ChunkBounds(cx, cy, b.cols, b.rows)
			for row := row0; row < row1; row++ {
				lr := row - row0
				rowOff := row * b.cols
				for col := col0; col < col1; col++ {
					lc := col - col0
					localIdx := lr*hex.ChunkSize + lc
					data[localIdx] = b.values[rowOff+col]
				}
			}
			chunks = append(chunks, document.Chunk{
				LayerID:  b.layer.ID,
				CX:       cx,
				CY:       cy,
				Encoding: document.EncodingRaw,
				Data:     data,
				LockMask: lockMask,
			})
			refs = append(refs, ChunkRef{
				LayerID:   b.layer.ID,
				LayerSlug: b.layer.Slug,
				CX:        cx,
				CY:        cy,
			})
		}
	}
	return chunks, refs
}

type uint16LayerBuffer struct {
	layer      document.Layer
	cols       int
	rows       int
	values     []uint16
	locks      []bool
	origChunks map[uint64]document.Chunk
}

func loadUint16Layer(doc *document.Document, slug string) (*uint16LayerBuffer, error) {
	layer, err := doc.LayerBySlug(slug)
	if err != nil {
		return nil, fmt.Errorf("layer %q: %w", slug, err)
	}
	if layer.StorageType != "uint16" {
		return nil, fmt.Errorf("layer %q has storage_type %q, want uint16", slug, layer.StorageType)
	}
	meta := doc.Meta()
	total := meta.Cols * meta.Rows
	values := make([]uint16, total)
	def := uint16(math.Round(layer.DefaultValue))
	if def != 0 {
		for i := range values {
			values[i] = def
		}
	}
	locks := make([]bool, total)

	chunks, err := doc.ReadChunksDecoded(layer.ID)
	if err != nil {
		return nil, fmt.Errorf("read %q chunks: %w", slug, err)
	}
	origChunks := make(map[uint64]document.Chunk, len(chunks))
	for _, c := range chunks {
		origChunks[chunkKey(c.CX, c.CY)] = c
		col0, row0, col1, row1 := hex.ChunkBounds(c.CX, c.CY, meta.Cols, meta.Rows)
		for row := row0; row < row1; row++ {
			lr := row - row0
			rowOff := row * meta.Cols
			for col := col0; col < col1; col++ {
				lc := col - col0
				localIdx := lr*hex.ChunkSize + lc
				if c.Encoding == document.EncodingConst {
					if len(c.Data) >= 2 {
						values[rowOff+col] = binary.LittleEndian.Uint16(c.Data[0:2])
					}
				} else if localIdx*2+2 <= len(c.Data) {
					off := localIdx * 2
					values[rowOff+col] = binary.LittleEndian.Uint16(c.Data[off : off+2])
				}
				if len(c.LockMask) == document.LockMaskBytes && document.LockBitGet(c.LockMask, localIdx) {
					locks[rowOff+col] = true
				}
			}
		}
	}
	return &uint16LayerBuffer{
		layer:      layer,
		cols:       meta.Cols,
		rows:       meta.Rows,
		values:     values,
		locks:      locks,
		origChunks: origChunks,
	}, nil
}

func (b *uint16LayerBuffer) buildDirtyChunks(dirtyChunkKeys map[uint64]struct{}) ([]document.Chunk, []ChunkRef) {
	if len(dirtyChunkKeys) == 0 {
		return nil, nil
	}
	cxCount, cyCount := hex.ChunkCount(b.cols, b.rows)
	chunks := make([]document.Chunk, 0, len(dirtyChunkKeys))
	refs := make([]ChunkRef, 0, len(dirtyChunkKeys))
	def := uint16(math.Round(b.layer.DefaultValue))

	for cy := range cyCount {
		for cx := range cxCount {
			k := chunkKey(cx, cy)
			if _, ok := dirtyChunkKeys[k]; !ok {
				continue
			}
			data := make([]byte, hex.ChunkArea*2)
			if def != 0 {
				for i := range hex.ChunkArea {
					binary.LittleEndian.PutUint16(data[i*2:], def)
				}
			}
			var lockMask []byte
			if orig, ok := b.origChunks[k]; ok && len(orig.LockMask) == document.LockMaskBytes {
				lockMask = append([]byte(nil), orig.LockMask...)
			}
			col0, row0, col1, row1 := hex.ChunkBounds(cx, cy, b.cols, b.rows)
			for row := row0; row < row1; row++ {
				lr := row - row0
				rowOff := row * b.cols
				for col := col0; col < col1; col++ {
					lc := col - col0
					localIdx := lr*hex.ChunkSize + lc
					binary.LittleEndian.PutUint16(data[localIdx*2:], b.values[rowOff+col])
				}
			}
			chunks = append(chunks, document.Chunk{
				LayerID:  b.layer.ID,
				CX:       cx,
				CY:       cy,
				Encoding: document.EncodingRaw,
				Data:     data,
				LockMask: lockMask,
			})
			refs = append(refs, ChunkRef{
				LayerID:   b.layer.ID,
				LayerSlug: b.layer.Slug,
				CX:        cx,
				CY:        cy,
			})
		}
	}
	return chunks, refs
}

type uint32LayerBuffer struct {
	layer      document.Layer
	cols       int
	rows       int
	values     []uint32
	locks      []bool
	origChunks map[uint64]document.Chunk
}

func loadUint32Layer(doc *document.Document, slug string) (*uint32LayerBuffer, error) {
	layer, err := doc.LayerBySlug(slug)
	if err != nil {
		return nil, fmt.Errorf("layer %q: %w", slug, err)
	}
	if layer.StorageType != "uint32" {
		return nil, fmt.Errorf("layer %q has storage_type %q, want uint32", slug, layer.StorageType)
	}
	meta := doc.Meta()
	total := meta.Cols * meta.Rows
	values := make([]uint32, total)
	def := uint32(math.Round(layer.DefaultValue))
	if def != 0 {
		for i := range values {
			values[i] = def
		}
	}
	locks := make([]bool, total)

	chunks, err := doc.ReadChunksDecoded(layer.ID)
	if err != nil {
		return nil, fmt.Errorf("read %q chunks: %w", slug, err)
	}
	origChunks := make(map[uint64]document.Chunk, len(chunks))
	for _, c := range chunks {
		origChunks[chunkKey(c.CX, c.CY)] = c
		col0, row0, col1, row1 := hex.ChunkBounds(c.CX, c.CY, meta.Cols, meta.Rows)
		for row := row0; row < row1; row++ {
			lr := row - row0
			rowOff := row * meta.Cols
			for col := col0; col < col1; col++ {
				lc := col - col0
				localIdx := lr*hex.ChunkSize + lc
				if c.Encoding == document.EncodingConst {
					if len(c.Data) >= 4 {
						values[rowOff+col] = binary.LittleEndian.Uint32(c.Data[0:4])
					}
				} else if localIdx*4+4 <= len(c.Data) {
					off := localIdx * 4
					values[rowOff+col] = binary.LittleEndian.Uint32(c.Data[off : off+4])
				}
				if len(c.LockMask) == document.LockMaskBytes && document.LockBitGet(c.LockMask, localIdx) {
					locks[rowOff+col] = true
				}
			}
		}
	}
	return &uint32LayerBuffer{
		layer:      layer,
		cols:       meta.Cols,
		rows:       meta.Rows,
		values:     values,
		locks:      locks,
		origChunks: origChunks,
	}, nil
}

func (b *uint32LayerBuffer) buildDirtyChunks(dirtyChunkKeys map[uint64]struct{}) ([]document.Chunk, []ChunkRef) {
	if len(dirtyChunkKeys) == 0 {
		return nil, nil
	}
	cxCount, cyCount := hex.ChunkCount(b.cols, b.rows)
	chunks := make([]document.Chunk, 0, len(dirtyChunkKeys))
	refs := make([]ChunkRef, 0, len(dirtyChunkKeys))
	def := uint32(math.Round(b.layer.DefaultValue))

	for cy := range cyCount {
		for cx := range cxCount {
			k := chunkKey(cx, cy)
			if _, ok := dirtyChunkKeys[k]; !ok {
				continue
			}
			data := make([]byte, hex.ChunkArea*4)
			if def != 0 {
				for i := range hex.ChunkArea {
					binary.LittleEndian.PutUint32(data[i*4:], def)
				}
			}
			var lockMask []byte
			if orig, ok := b.origChunks[k]; ok && len(orig.LockMask) == document.LockMaskBytes {
				lockMask = append([]byte(nil), orig.LockMask...)
			}
			col0, row0, col1, row1 := hex.ChunkBounds(cx, cy, b.cols, b.rows)
			for row := row0; row < row1; row++ {
				lr := row - row0
				rowOff := row * b.cols
				for col := col0; col < col1; col++ {
					lc := col - col0
					localIdx := lr*hex.ChunkSize + lc
					binary.LittleEndian.PutUint32(data[localIdx*4:], b.values[rowOff+col])
				}
			}
			chunks = append(chunks, document.Chunk{
				LayerID:  b.layer.ID,
				CX:       cx,
				CY:       cy,
				Encoding: document.EncodingRaw,
				Data:     data,
				LockMask: lockMask,
			})
			refs = append(refs, ChunkRef{
				LayerID:   b.layer.ID,
				LayerSlug: b.layer.Slug,
				CX:        cx,
				CY:        cy,
			})
		}
	}
	return chunks, refs
}
