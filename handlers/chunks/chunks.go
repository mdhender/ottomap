package chunks

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"go.laravel.com/web"

	"app/actions"
	"app/pkg/document"
	"app/services"
)

const (
	wireEncodingRaw   byte = 0
	wireEncodingConst byte = 1
)

// Index streams all stored chunks for a map layer as a compact little-endian binary frame:
// [count:uint32] followed by count records of:
// [cx:uint16, cy:uint16, encoding:uint8, dataLen:uint32, data, lockLen:uint32, lockMask]
func Index(r *web.Request) *web.Response {
	slug := r.PathValue("map")
	layerID, err := r.PathInt("layer")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	svc := services.From(r)
	path, err := svc.ResolveMapPath(r, slug)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	doc, err := document.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}
	defer doc.Close()

	list, err := doc.ReadChunksDecoded(layerID)
	if err != nil {
		return web.Fail(err)
	}

	payload := EncodeFrame(list)
	return web.Text(string(payload)).WithHeader("Content-Type", "application/octet-stream")
}

// Update decodes a binary chunk frame and persists all chunks in a single SQLite transaction.
func Update(r *web.Request) *web.Response {
	slug := r.PathValue("map")
	layerID, err := r.PathInt("layer")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	svc := services.From(r)
	path, err := svc.ResolveMapPath(r, slug)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		return web.Fail(err)
	}

	list, err := DecodeFrame(layerID, body)
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusBadRequest)
	}

	doc, err := document.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}
	defer doc.Close()

	if err := doc.WriteChunks(list); err != nil {
		return web.Fail(err)
	}
	_ = doc.Close()

	if _, err := actions.SyncCloudMap(r, slug); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"saved": len(list)})
}

func EncodeFrame(chunks []document.Chunk) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(chunks)))
	for _, c := range chunks {
		enc := wireEncodingRaw
		if c.Encoding == document.EncodingConst {
			enc = wireEncodingConst
		}
		_ = binary.Write(&buf, binary.LittleEndian, uint16(c.CX))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(c.CY))
		buf.WriteByte(enc)
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(c.Data)))
		buf.Write(c.Data)
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(c.LockMask)))
		buf.Write(c.LockMask)
	}
	return buf.Bytes()
}

func DecodeFrame(layerID int64, data []byte) ([]document.Chunk, error) {
	rd := bytes.NewReader(data)
	var count uint32
	if err := binary.Read(rd, binary.LittleEndian, &count); err != nil {
		return nil, fmt.Errorf("read chunk count: %w", err)
	}
	if count > 4096 {
		return nil, fmt.Errorf("too many chunks in single frame: %d", count)
	}

	out := make([]document.Chunk, 0, count)
	for range count {
		var cx, cy uint16
		var encByte byte
		var dataLen, lockLen uint32

		if err := binary.Read(rd, binary.LittleEndian, &cx); err != nil {
			return nil, fmt.Errorf("read cx: %w", err)
		}
		if err := binary.Read(rd, binary.LittleEndian, &cy); err != nil {
			return nil, fmt.Errorf("read cy: %w", err)
		}
		encByte, err := rd.ReadByte()
		if err != nil {
			return nil, fmt.Errorf("read encoding: %w", err)
		}
		if err := binary.Read(rd, binary.LittleEndian, &dataLen); err != nil {
			return nil, fmt.Errorf("read dataLen: %w", err)
		}
		if dataLen > 1<<20 {
			return nil, fmt.Errorf("chunk payload too large: %d", dataLen)
		}
		payload := make([]byte, dataLen)
		if _, err := io.ReadFull(rd, payload); err != nil {
			return nil, fmt.Errorf("read payload: %w", err)
		}
		if err := binary.Read(rd, binary.LittleEndian, &lockLen); err != nil {
			return nil, fmt.Errorf("read lockLen: %w", err)
		}
		if lockLen > 4096 {
			return nil, fmt.Errorf("lock mask too large: %d", lockLen)
		}
		var lockMask []byte
		if lockLen > 0 {
			lockMask = make([]byte, lockLen)
			if _, err := io.ReadFull(rd, lockMask); err != nil {
				return nil, fmt.Errorf("read lockMask: %w", err)
			}
		}

		enc := document.EncodingRaw
		if encByte == wireEncodingConst {
			enc = document.EncodingConst
		}
		out = append(out, document.Chunk{
			LayerID:  layerID,
			CX:       int(cx),
			CY:       int(cy),
			Encoding: enc,
			Data:     payload,
			LockMask: lockMask,
		})
	}
	return out, nil
}
