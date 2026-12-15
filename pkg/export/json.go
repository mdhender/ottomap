package export

import (
	"encoding/json"

	"app/pkg/document"
)

type jsonLayerDump struct {
	Layer      document.Layer      `json:"layer"`
	Categories []document.Category `json:"categories"`
	// Values holds row-major dense layer values for small/medium maps (<= 100,000 hexes).
	// Larger maps omit inline values and direct engines to read SQLite chunks directly.
	Values []float64 `json:"values,omitempty"`
}

type jsonExportPayload struct {
	Meta     document.MapMeta        `json:"meta"`
	Views    []document.View         `json:"views"`
	Layers   []jsonLayerDump         `json:"layers"`
	Edges    []document.Edge         `json:"edges"`
	Vertices []document.Vertex       `json:"vertices"`
	Points   []document.PointFeature `json:"points"`
	Paths    []document.PathFeature  `json:"paths"`
	Symbols  []document.Symbol       `json:"symbols"`
}

const maxInlineJSONHexes = 100_000

// RenderJSON exports the map document as structured JSON for external game engines and tools.
func RenderJSON(doc *document.Document) ([]byte, error) {
	meta := doc.Meta()
	views, err := doc.Views()
	if err != nil {
		return nil, err
	}
	layers, err := doc.Layers()
	if err != nil {
		return nil, err
	}
	edges, err := doc.Edges()
	if err != nil {
		return nil, err
	}
	vertices, err := doc.Vertices()
	if err != nil {
		return nil, err
	}
	points, err := doc.Points()
	if err != nil {
		return nil, err
	}
	paths, err := doc.Paths()
	if err != nil {
		return nil, err
	}
	symbols, err := doc.Symbols()
	if err != nil {
		return nil, err
	}

	includeValues := meta.Cols*meta.Rows <= maxInlineJSONHexes
	dumps := make([]jsonLayerDump, 0, len(layers))
	for _, l := range layers {
		cats, err := doc.Categories(l.ID)
		if err != nil {
			return nil, err
		}
		dump := jsonLayerDump{
			Layer:      l,
			Categories: cats,
		}
		if includeValues && l.StorageType != "composition" && l.StorageType != "vector" {
			chunks, err := doc.ReadChunksDecoded(l.ID)
			if err != nil {
				return nil, err
			}
			if len(chunks) > 0 {
				chunkMap := make(map[uint64]document.Chunk, len(chunks))
				for _, c := range chunks {
					chunkMap[chunkMapKey(c.CX, c.CY)] = c
				}
				rl := ResolvedLayer{Layer: l, chunks: chunkMap}
				vals := make([]float64, meta.Cols*meta.Rows)
				idx := 0
				for r := range meta.Rows {
					for c := range meta.Cols {
						vals[idx] = rl.ValueAt(c, r)
						idx++
					}
				}
				dump.Values = vals
			}
		}
		dumps = append(dumps, dump)
	}

	payload := jsonExportPayload{
		Meta:     meta,
		Views:    views,
		Layers:   dumps,
		Edges:    edges,
		Vertices: vertices,
		Points:   points,
		Paths:    paths,
		Symbols:  symbols,
	}

	return json.MarshalIndent(payload, "", "  ")
}
