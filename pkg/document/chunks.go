package document

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/klauspost/compress/zstd"

	"app/pkg/hex"
)

const (
	EncodingRaw   = "raw"
	EncodingZstd  = "zstd"
	EncodingConst = "const"

	// LockMaskBytes is 4096 bits / 8 = 512 bytes for a 64x64 chunk.
	LockMaskBytes = hex.ChunkArea / 8
)

// Chunk represents a single 64x64 dense layer chunk.
type Chunk struct {
	LayerID   int64
	CX        int
	CY        int
	Encoding  string
	Data      []byte
	LockMask  []byte
	Version   int64
	UpdatedAt string
}

// NewLockMask allocates an empty 512-byte lock bitset for a 64x64 chunk.
func NewLockMask() []byte {
	return make([]byte, LockMaskBytes)
}

func LockBitSet(mask []byte, localIdx int) {
	if localIdx >= 0 && localIdx < hex.ChunkArea && len(mask) == LockMaskBytes {
		mask[localIdx>>3] |= 1 << (uint(localIdx) & 7)
	}
}

func LockBitClear(mask []byte, localIdx int) {
	if localIdx >= 0 && localIdx < hex.ChunkArea && len(mask) == LockMaskBytes {
		mask[localIdx>>3] &^= 1 << (uint(localIdx) & 7)
	}
}

func LockBitGet(mask []byte, localIdx int) bool {
	if localIdx < 0 || localIdx >= hex.ChunkArea || len(mask) != LockMaskBytes {
		return false
	}
	return (mask[localIdx>>3] & (1 << (uint(localIdx) & 7))) != 0
}

// ReadChunk fetches the stored chunk for (layerID, cx, cy). Returns (nil, nil) if not yet written.
func (d *Document) ReadChunk(layerID int64, cx, cy int) (*Chunk, error) {
	var c Chunk
	err := d.db.QueryRow(
		`SELECT layer_id, cx, cy, encoding, data, lock_mask, version, updated_at
		 FROM layer_chunks WHERE layer_id = ? AND cx = ? AND cy = ?`,
		layerID, cx, cy,
	).Scan(&c.LayerID, &c.CX, &c.CY, &c.Encoding, &c.Data, &c.LockMask, &c.Version, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ReadChunkDecoded fetches a chunk and transparently decompresses zstd payloads into raw bytes.
func (d *Document) ReadChunkDecoded(layerID int64, cx, cy int) (*Chunk, error) {
	c, err := d.ReadChunk(layerID, cx, cy)
	if err != nil || c == nil {
		return c, err
	}
	if c.Encoding == EncodingZstd {
		dec, err := zstd.NewReader(nil)
		if err != nil {
			return nil, err
		}
		defer dec.Close()

		raw, err := dec.DecodeAll(c.Data, nil)
		if err != nil {
			return nil, fmt.Errorf("zstd decode chunk (%d,%d): %w", cx, cy, err)
		}
		c.Data = raw
		c.Encoding = EncodingRaw
	}
	return c, nil
}

// ReadChunksDecoded returns all stored chunks for layerID, transparently decompressing zstd payloads.
func (d *Document) ReadChunksDecoded(layerID int64) ([]Chunk, error) {
	rows, err := d.db.Query(
		`SELECT layer_id, cx, cy, encoding, data, lock_mask, version, updated_at
		 FROM layer_chunks WHERE layer_id = ? ORDER BY cy, cx`,
		layerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var dec *zstd.Decoder
	var out []Chunk
	for rows.Next() {
		var c Chunk
		if err := rows.Scan(&c.LayerID, &c.CX, &c.CY, &c.Encoding, &c.Data, &c.LockMask, &c.Version, &c.UpdatedAt); err != nil {
			return nil, err
		}
		if c.Encoding == EncodingZstd {
			if dec == nil {
				dec, err = zstd.NewReader(nil)
				if err != nil {
					return nil, err
				}
				defer dec.Close()
			}
			raw, err := dec.DecodeAll(c.Data, nil)
			if err != nil {
				return nil, fmt.Errorf("zstd decode chunk (%d,%d): %w", c.CX, c.CY, err)
			}
			c.Data = raw
			c.Encoding = EncodingRaw
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// WriteChunks upserts a batch of chunks inside a single SQLite transaction.
// During active editing, chunks default to EncodingRaw for fast WAL commits.
func (d *Document) WriteChunks(chunks []Chunk) error {
	if len(chunks) == 0 {
		return nil
	}
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(
		`INSERT INTO layer_chunks (layer_id, cx, cy, encoding, data, lock_mask, version, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, 1, ?)
		 ON CONFLICT (layer_id, cx, cy) DO UPDATE SET
		     encoding   = excluded.encoding,
		     data       = excluded.data,
		     lock_mask  = excluded.lock_mask,
		     version    = layer_chunks.version + 1,
		     updated_at = excluded.updated_at`,
	)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	for _, c := range chunks {
		enc := c.Encoding
		if enc == "" {
			enc = EncodingRaw
		}
		var lockMask any
		if len(c.LockMask) > 0 {
			lockMask = c.LockMask
		}
		if _, err := stmt.Exec(c.LayerID, c.CX, c.CY, enc, c.Data, lockMask, now); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("upsert chunk layer=%d (%d,%d): %w", c.LayerID, c.CX, c.CY, err)
		}
	}

	if _, err := tx.Exec(`UPDATE map_meta SET updated_at = ? WHERE id = 1`, now); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}

// Compact zstd-compresses all raw chunks and checkpoints WAL into a self-contained single file.
func (d *Document) Compact() error {
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		return err
	}
	defer enc.Close()

	tx, err := d.db.Begin()
	if err != nil {
		return err
	}

	rows, err := tx.Query(`SELECT layer_id, cx, cy, data FROM layer_chunks WHERE encoding = 'raw'`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	type pending struct {
		layerID int64
		cx, cy  int
		data    []byte
	}
	var toCompress []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.layerID, &p.cx, &p.cy, &p.data); err != nil {
			rows.Close()
			_ = tx.Rollback()
			return err
		}
		toCompress = append(toCompress, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		_ = tx.Rollback()
		return err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	for _, p := range toCompress {
		compressed := enc.EncodeAll(p.data, nil)
		if _, err := tx.Exec(
			`UPDATE layer_chunks SET encoding = 'zstd', data = ?, updated_at = ?
			 WHERE layer_id = ? AND cx = ? AND cy = ?`,
			compressed, now, p.layerID, p.cx, p.cy,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	for _, pragma := range []string{
		"PRAGMA wal_checkpoint(TRUNCATE);",
		"PRAGMA journal_mode = DELETE;",
		"VACUUM;",
	} {
		if _, err := d.db.Exec(pragma); err != nil {
			return fmt.Errorf("compact %q: %w", pragma, err)
		}
	}
	return nil
}

// ExportSnapshot writes a self-contained, single-file copy of the document to
// destPath using SQLite VACUUM INTO so active WAL readers/writers are undisturbed
// and no -wal/-shm sidecar files are required.
func (d *Document) ExportSnapshot(destPath string) error {
	if err := os.Remove(destPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove existing snapshot %s: %w", destPath, err)
	}
	if _, err := d.db.Exec("VACUUM INTO ?", destPath); err != nil {
		return fmt.Errorf("vacuum snapshot: %w", err)
	}
	return nil
}
