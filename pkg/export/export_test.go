package export_test

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"image/png"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"app/pkg/document"
	"app/pkg/export"
	"app/pkg/hex"
)

func createSampleMap(t *testing.T, orientation hex.Orientation, cols, rows int) *document.Document {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sample.ottomap")
	doc, err := document.Create(path, document.CreateOptions{
		Name:             "Realm of Valoria",
		Cols:             cols,
		Rows:             rows,
		Orientation:      orientation,
		ApothemMeters:    5000,
		DefaultTerrain:   0,
		DefaultElevation: 120,
	})
	if err != nil {
		t.Fatalf("create document: %v", err)
	}
	t.Cleanup(func() { _ = doc.Close() })

	// Paint a couple of distinct terrain hexes so legend and pixels have variety.
	terrain, err := doc.LayerBySlug("terrain")
	if err != nil {
		t.Fatalf("terrain layer: %v", err)
	}
	buf := make([]byte, hex.ChunkArea*2)
	for r := 0; r < min(rows, hex.ChunkSize); r++ {
		for c := 0; c < min(cols, hex.ChunkSize); c++ {
			code := uint16(0) // Plains
			if c == 1 && r == 1 {
				code = 3 // Mountains
			} else if c == 2 && r == 1 {
				code = 10 // Lake
			}
			binary.LittleEndian.PutUint16(buf[(r*hex.ChunkSize+c)*2:], code)
		}
	}
	if err := doc.WriteChunks([]document.Chunk{{
		LayerID:  terrain.ID,
		CX:       0,
		CY:       0,
		Encoding: document.EncodingRaw,
		Data:     buf,
	}}); err != nil {
		t.Fatalf("write terrain chunk: %v", err)
	}

	// Add a river edge, border edge, vertex, road path, and settlement point.
	if _, err := doc.UpsertEdge(document.Edge{Q: 1, R: 1, Dir: 0, Kind: "river", Name: "Silverflow", Width: 1.8}); err != nil {
		t.Fatalf("upsert river: %v", err)
	}
	if _, err := doc.UpsertEdge(document.Edge{Q: 2, R: 1, Dir: 1, Kind: "border", Name: "Crown March", Width: 1.2}); err != nil {
		t.Fatalf("upsert border: %v", err)
	}
	if _, err := doc.UpsertVertex(document.Vertex{Q: 1, R: 1, Corner: 0, Kind: "junction", Name: "Fork"}, true); err != nil {
		t.Fatalf("upsert vertex: %v", err)
	}
	syms, err := doc.Symbols()
	if err != nil || len(syms) == 0 {
		t.Fatalf("symbols: %v (count=%d)", err, len(syms))
	}
	symID := syms[0].ID
	if _, err := doc.CreatePoint(document.PointFeature{
		Q: 1, R: 1, Kind: "settlement", Name: "Highkeep", SymbolID: &symID,
	}); err != nil {
		t.Fatalf("create point: %v", err)
	}
	if _, err := doc.CreatePath(document.PathFeature{
		Kind:          "road",
		Name:          "King's Road",
		WaypointsJSON: `[{"q":0,"r":0,"offset_x":0,"offset_y":0},{"q":1,"r":1,"offset_x":0,"offset_y":0},{"q":2,"r":1,"offset_x":0,"offset_y":0}]`,
	}); err != nil {
		t.Fatalf("create path: %v", err)
	}

	return doc
}

func extractPDFStreams(t *testing.T, pdf []byte) []string {
	t.Helper()
	var streams []string
	data := pdf
	for {
		start := bytes.Index(data, []byte("stream\n"))
		if start < 0 {
			break
		}
		data = data[start+len("stream\n"):]
		end := bytes.Index(data, []byte("\nendstream"))
		if end < 0 {
			t.Fatalf("unterminated PDF stream")
		}
		raw := data[:end]
		data = data[end+len("\nendstream"):]

		zr, err := zlib.NewReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("zlib.NewReader: %v", err)
		}
		decompressed, err := io.ReadAll(zr)
		_ = zr.Close()
		if err != nil {
			t.Fatalf("zlib decompress: %v", err)
		}
		streams = append(streams, string(decompressed))
	}
	return streams
}

func TestPDFExactOneInchHexScale(t *testing.T) {
	hexLineRe := regexp.MustCompile(`(-?\d+\.\d+) (-?\d+\.\d+) m (-?\d+\.\d+) (-?\d+\.\d+) l (-?\d+\.\d+) (-?\d+\.\d+) l (-?\d+\.\d+) (-?\d+\.\d+) l (-?\d+\.\d+) (-?\d+\.\d+) l (-?\d+\.\d+) (-?\d+\.\d+) l h [Bf]`)

	for _, orient := range []hex.Orientation{hex.OrientationFlat, hex.OrientationPointy} {
		t.Run(string(orient), func(t *testing.T) {
			doc := createSampleMap(t, orient, 4, 4)
			pdfBytes, plan, err := export.Export(doc, export.Options{
				Format:      export.FormatPDF,
				PaperSize:   export.PaperLetter,
				Orientation: export.OrientationLandscape,
				ScaleMode:   export.ScaleFixed,
				HexSizeMM:   export.MMPerInch, // 25.4 mm = exact 1.0 inch = 72.0 pt
				MarginMM:    12.7,
			})
			if err != nil {
				t.Fatalf("Export PDF: %v", err)
			}
			if !bytes.HasPrefix(pdfBytes, []byte("%PDF-1.4\n")) {
				t.Fatalf("missing PDF-1.4 header")
			}
			if math.Abs(plan.EffectiveHexMM-25.4) > 1e-6 {
				t.Fatalf("EffectiveHexMM = %.4f, want 25.4", plan.EffectiveHexMM)
			}

			streams := extractPDFStreams(t, pdfBytes)
			if len(streams) != plan.TotalPages {
				t.Fatalf("streams = %d, want %d", len(streams), plan.TotalPages)
			}

			m := hexLineRe.FindStringSubmatch(streams[0])
			if m == nil {
				t.Fatalf("could not find hex polygon command in PDF stream")
			}
			minX, maxX := math.Inf(1), math.Inf(-1)
			minY, maxY := math.Inf(1), math.Inf(-1)
			for i := 0; i < 6; i++ {
				x, _ := strconv.ParseFloat(m[1+i*2], 64)
				y, _ := strconv.ParseFloat(m[2+i*2], 64)
				minX = math.Min(minX, x)
				maxX = math.Max(maxX, x)
				minY = math.Min(minY, y)
				maxY = math.Max(maxY, y)
			}

			// 1.0 inch flat-to-flat = exactly 72.0 PDF points.
			measuredPt := maxY - minY
			if orient == hex.OrientationPointy {
				measuredPt = maxX - minX
			}
			if math.Abs(measuredPt-72.0) > 0.05 {
				t.Fatalf("flat-to-flat hex size in PDF = %.3f pt, want 72.000 pt (±0.05)", measuredPt)
			}
		})
	}
}

func TestPDFMultipageTilingWithOverlapAndFurniture(t *testing.T) {
	doc := createSampleMap(t, hex.OrientationFlat, 20, 15)
	pdfBytes, plan, err := export.Export(doc, export.Options{
		Format:         export.FormatPDF,
		PaperSize:      export.PaperLetter,
		Orientation:    export.OrientationLandscape,
		ScaleMode:      export.ScaleFixed,
		HexSizeMM:      25.4,
		MarginMM:       12.7,
		OverlapMM:      10.0,
		ShowTitle:      export.BoolPtr(true),
		ShowScaleBar:   export.BoolPtr(true),
		ShowLegend:     export.BoolPtr(true),
		ShowCropMarks:  export.BoolPtr(true),
		ShowTileLabels: export.BoolPtr(true),
	})
	if err != nil {
		t.Fatalf("Export multipage PDF: %v", err)
	}
	if plan.TotalPages <= 1 || plan.TileCols < 2 || plan.TileRows < 2 {
		t.Fatalf("expected multipage grid >= 2x2, got %dx%d (%d pages)", plan.TileCols, plan.TileRows, plan.TotalPages)
	}
	if !bytes.Contains(pdfBytes, []byte("/Type /Page ")) {
		t.Fatalf("missing /Type /Page objects")
	}

	streams := extractPDFStreams(t, pdfBytes)
	if len(streams) != plan.TotalPages {
		t.Fatalf("got %d PDF page streams, want %d", len(streams), plan.TotalPages)
	}
	for i, s := range streams {
		wantLabel := strings.NewReplacer("(", `\(`, ")", `\)`).Replace(plan.Tiles[i].Label)
		if !strings.Contains(s, wantLabel) {
			t.Errorf("page %d missing tile label %q", i+1, wantLabel)
		}
		if !strings.Contains(s, "(SCALE)") {
			t.Errorf("page %d missing scale bar furniture", i+1)
		}
		if !strings.Contains(s, "(LEGEND)") {
			t.Errorf("page %d missing legend furniture", i+1)
		}
	}
}

func TestSVGExportPhysicalDimensionsAndFeatures(t *testing.T) {
	doc := createSampleMap(t, hex.OrientationFlat, 8, 6)
	svgBytes, plan, err := export.Export(doc, export.Options{
		Format:      export.FormatSVG,
		PaperSize:   export.PaperA4,
		Orientation: export.OrientationLandscape,
		ScaleMode:   export.ScaleFit,
	})
	if err != nil {
		t.Fatalf("Export SVG: %v", err)
	}
	svg := string(svgBytes)
	if !strings.Contains(svg, `width="297.000mm" height="210.000mm"`) {
		t.Fatalf("SVG missing A4 landscape mm dimensions; plan=%.1fx%.1f", plan.PageWidthMM, plan.PageHeightMM)
	}
	for _, want := range []string{`<g id="hexes"`, `<g id="rivers"`, `<g id="roads"`, `<g id="settlements"`, `<g id="labels"`, `Highkeep`, `SCALE`, `LEGEND`} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG missing expected element %q", want)
		}
	}
}

func TestPNGExportExactDPI(t *testing.T) {
	doc := createSampleMap(t, hex.OrientationPointy, 6, 5)
	pngBytes, plan, err := export.Export(doc, export.Options{
		Format:      export.FormatPNG,
		PaperSize:   export.PaperLetter,
		Orientation: export.OrientationPortrait,
		ScaleMode:   export.ScaleFit,
		DPI:         72,
	})
	if err != nil {
		t.Fatalf("Export PNG: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	bounds := img.Bounds()
	if bounds.Dx() != plan.PixelWidth || bounds.Dy() != plan.PixelHeight {
		t.Fatalf("PNG dimensions = %dx%d, want %dx%d", bounds.Dx(), bounds.Dy(), plan.PixelWidth, plan.PixelHeight)
	}
	// 8.5 x 11 inches at 72 DPI = 612 x 792 pixels.
	if bounds.Dx() != 612 || bounds.Dy() != 792 {
		t.Fatalf("US Letter 72 DPI PNG = %dx%d, want 612x792", bounds.Dx(), bounds.Dy())
	}
}

func TestJSONExport(t *testing.T) {
	doc := createSampleMap(t, hex.OrientationFlat, 5, 4)
	raw, _, err := export.Export(doc, export.Options{Format: export.FormatJSON})
	if err != nil {
		t.Fatalf("Export JSON: %v", err)
	}
	var parsed struct {
		Meta   document.MapMeta        `json:"meta"`
		Edges  []document.Edge         `json:"edges"`
		Points []document.PointFeature `json:"points"`
		Paths  []document.PathFeature  `json:"paths"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if parsed.Meta.Name != "Realm of Valoria" || len(parsed.Edges) != 2 || len(parsed.Points) != 1 || len(parsed.Paths) != 1 {
		t.Fatalf("unexpected JSON export payload: %+v", parsed)
	}
}

func TestPaintedTerrainNotOccludedByUnpaintedOverlays(t *testing.T) {
	doc := createSampleMap(t, hex.OrientationFlat, 6, 5)

	// Paint High Mountains (code 4 = #c8c5c0) and Plateau (code 5 = #cbb889) on terrain,
	// leaving land_cover and hillshade unpainted (0 chunks) under the default "player" view.
	terrain, err := doc.LayerBySlug("terrain")
	if err != nil {
		t.Fatalf("terrain layer: %v", err)
	}
	buf := make([]byte, hex.ChunkArea*2)
	binary.LittleEndian.PutUint16(buf[(1*hex.ChunkSize+1)*2:], 4) // High Mountains
	binary.LittleEndian.PutUint16(buf[(1*hex.ChunkSize+2)*2:], 5) // Plateau
	if err := doc.WriteChunks([]document.Chunk{{
		LayerID:  terrain.ID,
		CX:       0,
		CY:       0,
		Encoding: document.EncodingRaw,
		Data:     buf,
	}}); err != nil {
		t.Fatalf("write terrain chunk: %v", err)
	}

	scene, err := export.BuildScene(doc, export.Options{Format: export.FormatSVG, ViewSlug: "player"})
	if err != nil {
		t.Fatalf("BuildScene: %v", err)
	}
	if len(scene.Layers) != 1 || scene.Layers[0].Layer.Slug != "terrain" {
		t.Fatalf("expected only painted terrain layer, got %d layers", len(scene.Layers))
	}
	if got := scene.CompositeHexColor(1, 1).Hex(); got != "#c8c5c0" {
		t.Fatalf("High Mountains hex color = %s, want #c8c5c0", got)
	}
	if got := scene.CompositeHexColor(2, 1).Hex(); got != "#cbb889" {
		t.Fatalf("Plateau hex color = %s, want #cbb889", got)
	}

	svgBytes, _, err := export.Export(doc, export.Options{Format: export.FormatSVG, ViewSlug: "player"})
	if err != nil {
		t.Fatalf("Export SVG: %v", err)
	}
	svg := string(svgBytes)
	for _, want := range []string{`fill="#c8c5c0"`, `fill="#cbb889"`, "High Mountains", "Plateau"} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG missing %q", want)
		}
	}
}
