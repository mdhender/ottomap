package export

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"

	"app/pkg/document"
	"app/pkg/hex"
)

// RGB is an 8-bit sRGB color.
type RGB struct {
	R, G, B uint8
}

func (c RGB) Hex() string {
	const digits = "0123456789abcdef"
	b := [7]byte{'#', digits[c.R>>4], digits[c.R&15], digits[c.G>>4], digits[c.G&15], digits[c.B>>4], digits[c.B&15]}
	return string(b[:])
}

func ParseHexColor(s string) RGB {
	clean := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(clean) == 3 {
		clean = string([]byte{clean[0], clean[0], clean[1], clean[1], clean[2], clean[2]})
	}
	if len(clean) != 6 {
		return RGB{120, 120, 120}
	}
	r, err1 := strconv.ParseUint(clean[0:2], 16, 8)
	g, err2 := strconv.ParseUint(clean[2:4], 16, 8)
	b, err3 := strconv.ParseUint(clean[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return RGB{120, 120, 120}
	}
	return RGB{uint8(r), uint8(g), uint8(b)}
}

func BlendRGB(dst, src RGB, alpha float64) RGB {
	if alpha >= 0.999 {
		return src
	}
	if alpha <= 0.001 {
		return dst
	}
	inv := 1.0 - alpha
	return RGB{
		R: uint8(math.Round(float64(src.R)*alpha + float64(dst.R)*inv)),
		G: uint8(math.Round(float64(src.G)*alpha + float64(dst.G)*inv)),
		B: uint8(math.Round(float64(src.B)*alpha + float64(dst.B)*inv)),
	}
}

type numericRampKind int

const (
	rampNone numericRampKind = iota
	rampElevation
	rampHillshade
	rampSlope
	rampRelief
	rampTemperature
	rampPrecipitation
	rampPercent
	rampGeneric
)

func lerpRGB(t float64, a, b RGB) RGB {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return RGB{
		R: uint8(math.Round(float64(a.R) + float64(int(b.R)-int(a.R))*t)),
		G: uint8(math.Round(float64(a.G) + float64(int(b.G)-int(a.G))*t)),
		B: uint8(math.Round(float64(a.B) + float64(int(b.B)-int(a.B))*t)),
	}
}

func elevationRGB(elev float64) RGB {
	switch {
	case elev < -1500:
		return RGB{18, 52, 96}
	case elev < -200:
		return RGB{31, 83, 128}
	case elev < -20:
		return RGB{60, 141, 188}
	case elev < 0:
		return RGB{108, 188, 214}
	case elev < 200:
		return RGB{165, 214, 111}
	case elev < 500:
		return RGB{180, 196, 120}
	case elev < 900:
		return RGB{196, 178, 126}
	case elev < 1400:
		return RGB{152, 136, 116}
	case elev < 1900:
		return RGB{138, 132, 126}
	default:
		return RGB{236, 242, 246}
	}
}

func numericRGB(val float64, kind numericRampKind) RGB {
	switch kind {
	case rampElevation:
		return elevationRGB(val)
	case rampHillshade:
		g := uint8(math.Max(0, math.Min(255, math.Round(val))))
		return RGB{g, g, g}
	case rampSlope:
		t := val / 45.0
		if t < 0.5 {
			return lerpRGB(t*2, RGB{34, 197, 94}, RGB{250, 204, 21})
		}
		return lerpRGB((t-0.5)*2, RGB{250, 204, 21}, RGB{220, 38, 38})
	case rampRelief:
		t := val / 1500.0
		if t < 0.5 {
			return lerpRGB(t*2, RGB{30, 58, 138}, RGB{16, 185, 129})
		}
		return lerpRGB((t-0.5)*2, RGB{16, 185, 129}, RGB{245, 158, 11})
	case rampTemperature:
		t := (val + 200) / 550
		if t < 0.5 {
			return lerpRGB(t*2, RGB{59, 130, 246}, RGB{134, 239, 172})
		}
		return lerpRGB((t-0.5)*2, RGB{134, 239, 172}, RGB{239, 68, 68})
	case rampPrecipitation:
		t := val / 2500
		if t < 0.5 {
			return lerpRGB(t*2, RGB{214, 188, 124}, RGB{94, 186, 145})
		}
		return lerpRGB((t-0.5)*2, RGB{94, 186, 145}, RGB{29, 78, 216})
	case rampPercent:
		return lerpRGB(val/100, RGB{168, 138, 102}, RGB{56, 161, 105})
	default:
		t := val / 1000
		if t < 0.5 {
			return lerpRGB(t*2, RGB{30, 41, 59}, RGB{56, 189, 248})
		}
		return lerpRGB((t-0.5)*2, RGB{56, 189, 248}, RGB{250, 204, 21})
	}
}

// ResolvedLayer holds a visible dense layer, its opacity, palette, and loaded chunks.
type ResolvedLayer struct {
	Layer      document.Layer
	Categories []document.Category
	Opacity    float64 // 0..1
	colorByCat map[int]RGB
	defaultRGB RGB
	ramp       numericRampKind
	chunks     map[uint64]document.Chunk
}

func chunkMapKey(cx, cy int) uint64 {
	return (uint64(uint32(cy)) << 32) | uint64(uint32(cx))
}

// ValueAt returns the raw numeric value of this layer at offset coordinate (col, row).
func (rl *ResolvedLayer) ValueAt(col, row int) float64 {
	cx, cy, idx := hex.ChunkCoord(col, row)
	c, ok := rl.chunks[chunkMapKey(cx, cy)]
	if !ok {
		return rl.Layer.DefaultValue
	}
	if c.Encoding == document.EncodingConst {
		return decodeScalar(rl.Layer.StorageType, c.Data, 0, rl.Layer.DefaultValue)
	}
	return decodeScalar(rl.Layer.StorageType, c.Data, idx, rl.Layer.DefaultValue)
}

// ColorAt returns the RGB color for offset coordinate (col, row).
func (rl *ResolvedLayer) ColorAt(col, row int) RGB {
	val := rl.ValueAt(col, row)
	if rl.ramp != rampNone {
		return numericRGB(val, rl.ramp)
	}
	if c, ok := rl.colorByCat[int(val)]; ok {
		return c
	}
	return rl.defaultRGB
}

func decodeScalar(storageType string, data []byte, idx int, fallback float64) float64 {
	switch storageType {
	case "float32":
		off := idx * 4
		if off+4 > len(data) {
			return fallback
		}
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(data[off : off+4])))
	case "int16":
		off := idx * 2
		if off+2 > len(data) {
			return fallback
		}
		return float64(int16(binary.LittleEndian.Uint16(data[off : off+2])))
	case "uint16":
		off := idx * 2
		if off+2 > len(data) {
			return fallback
		}
		return float64(binary.LittleEndian.Uint16(data[off : off+2]))
	case "uint32":
		off := idx * 4
		if off+4 > len(data) {
			return fallback
		}
		return float64(binary.LittleEndian.Uint32(data[off : off+4]))
	case "uint8":
		if idx >= len(data) {
			return fallback
		}
		return float64(data[idx])
	default:
		return fallback
	}
}

type FeatureVisibility struct {
	Rivers             bool
	Borders            bool
	Roads              bool
	Vertices           bool
	Settlements        bool
	Labels             bool
	HexOutlines        bool
	RiversOpacity      float64
	BordersOpacity     float64
	RoadsOpacity       float64
	VerticesOpacity    float64
	SettlementsOpacity float64
	LabelsOpacity      float64
}

type LegendSwatch struct {
	Label string
	Color RGB
}

type LegendSymbolItem struct {
	Name   string
	Symbol document.Symbol
}

// DecodedPath is a PathFeature with its waypoints already parsed.
type DecodedPath struct {
	Feature   document.PathFeature
	Waypoints []document.PathWaypoint
}

// Scene holds everything loaded from a Document needed to render an export.
type Scene struct {
	Meta         document.MapMeta
	ViewName     string
	ViewSlug     string
	Plan         Plan
	Layers       []ResolvedLayer
	Visibility   FeatureVisibility
	Edges        []document.Edge
	Vertices     []document.Vertex
	Points       []document.PointFeature
	Paths        []DecodedPath
	SymbolsByID  map[int64]document.Symbol
	LegendItems  []LegendSwatch
	LegendSyms   []LegendSymbolItem
	ScaleBarSpec ScaleBarSpec
}

type viewConfigJSON struct {
	Visible []string       `json:"visible"`
	Opacity map[string]int `json:"opacity"`
}

// BuildScene loads the document's active view, dense layers, vector features, and legend entries.
func BuildScene(doc *document.Document, opts Options) (*Scene, error) {
	meta := doc.Meta()
	plan, err := ComputePlan(meta, opts)
	if err != nil {
		return nil, err
	}

	views, err := doc.Views()
	if err != nil {
		return nil, err
	}
	var activeView document.View
	for _, v := range views {
		if opts.ViewSlug != "" && v.Slug == opts.ViewSlug {
			activeView = v
			break
		}
		if activeView.ID == 0 && v.IsDefault {
			activeView = v
		}
	}
	if activeView.ID == 0 && len(views) > 0 {
		activeView = views[0]
	}

	var vcfg viewConfigJSON
	if activeView.ConfigJSON != "" {
		_ = json.Unmarshal([]byte(activeView.ConfigJSON), &vcfg)
	}
	visibleSet := make(map[string]bool, len(vcfg.Visible))
	if len(opts.VisibleLayers) > 0 {
		for _, slug := range opts.VisibleLayers {
			visibleSet[slug] = true
		}
	} else {
		for _, slug := range vcfg.Visible {
			visibleSet[slug] = true
		}
	}
	if len(visibleSet) == 0 {
		visibleSet["terrain"] = true
		visibleSet["land_cover"] = true
		visibleSet["rivers"] = true
		visibleSet["roads"] = true
		visibleSet["settlements"] = true
		visibleSet["labels"] = true
		visibleSet["hex_outlines"] = true
	}

	opacityFor := func(slug string, def int) float64 {
		if opts.LayerOpacity != nil {
			if v, ok := opts.LayerOpacity[slug]; ok {
				return math.Max(0, math.Min(1, float64(v)/100.0))
			}
		}
		if v, ok := vcfg.Opacity[slug]; ok {
			return math.Max(0, math.Min(1, float64(v)/100.0))
		}
		return float64(def) / 100.0
	}

	showOutlines := visibleSet["hex_outlines"]
	if plan.HexOutlinesForced {
		showOutlines = plan.ShowHexOutlines
	} else {
		plan.ShowHexOutlines = showOutlines
	}

	vis := FeatureVisibility{
		Rivers:             visibleSet["rivers"],
		Borders:            visibleSet["borders"],
		Roads:              visibleSet["roads"],
		Vertices:           visibleSet["vertices"],
		Settlements:        visibleSet["settlements"],
		Labels:             visibleSet["labels"],
		HexOutlines:        showOutlines,
		RiversOpacity:      opacityFor("rivers", 100),
		BordersOpacity:     opacityFor("borders", 100),
		RoadsOpacity:       opacityFor("roads", 100),
		VerticesOpacity:    opacityFor("vertices", 100),
		SettlementsOpacity: opacityFor("settlements", 100),
		LabelsOpacity:      opacityFor("labels", 100),
	}

	allLayers, err := doc.Layers()
	if err != nil {
		return nil, err
	}

	resolved := make([]ResolvedLayer, 0, len(allLayers))
	anyHasChunks := false
	for _, l := range allLayers {
		if !visibleSet[l.Slug] {
			continue
		}
		if l.StorageType == "composition" || l.StorageType == "vector" {
			continue
		}
		op := opacityFor(l.Slug, 100)
		if op <= 0.001 {
			continue
		}
		cats, err := doc.Categories(l.ID)
		if err != nil {
			return nil, err
		}
		chunks, err := doc.ReadChunksDecoded(l.ID)
		if err != nil {
			return nil, err
		}
		if len(chunks) > 0 {
			anyHasChunks = true
		}
		chunkMap := make(map[uint64]document.Chunk, len(chunks))
		for _, c := range chunks {
			chunkMap[chunkMapKey(c.CX, c.CY)] = c
		}

		colorByCat := make(map[int]RGB, len(cats))
		for _, c := range cats {
			colorByCat[c.Code] = ParseHexColor(c.ColorHex)
		}

		ramp := rampNone
		if len(cats) == 0 {
			switch {
			case l.Slug == "elevation":
				ramp = rampElevation
			case l.Slug == "hillshade":
				ramp = rampHillshade
			case l.Slug == "slope":
				ramp = rampSlope
			case l.Slug == "local_relief":
				ramp = rampRelief
			case l.Slug == "temperature":
				ramp = rampTemperature
			case l.Slug == "precipitation":
				ramp = rampPrecipitation
			case l.Unit == "%":
				ramp = rampPercent
			default:
				ramp = rampGeneric
			}
		}

		defRGB := RGB{107, 114, 128}
		if ramp != rampNone {
			defRGB = numericRGB(l.DefaultValue, ramp)
		} else if c, ok := colorByCat[int(l.DefaultValue)]; ok {
			defRGB = c
		}

		resolved = append(resolved, ResolvedLayer{
			Layer:      l,
			Categories: cats,
			Opacity:    op,
			colorByCat: colorByCat,
			defaultRGB: defRGB,
			ramp:       ramp,
			chunks:     chunkMap,
		})
	}

	// Filter out unpainted overlay/derived layers so blank default layers (e.g. unpainted
	// land_cover or ungenerated hillshade) do not wash out painted terrain/data layers.
	if len(resolved) > 1 {
		filtered := make([]ResolvedLayer, 0, len(resolved))
		for _, rl := range resolved {
			if len(rl.chunks) == 0 && (anyHasChunks || rl.Layer.Kind == "derived") {
				continue
			}
			filtered = append(filtered, rl)
		}
		if len(filtered) > 0 {
			resolved = filtered
		}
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
	rawPaths, err := doc.Paths()
	if err != nil {
		return nil, err
	}
	paths := make([]DecodedPath, 0, len(rawPaths))
	for _, p := range rawPaths {
		var wps []document.PathWaypoint
		_ = json.Unmarshal([]byte(p.WaypointsJSON), &wps)
		paths = append(paths, DecodedPath{Feature: p, Waypoints: wps})
	}
	syms, err := doc.Symbols()
	if err != nil {
		return nil, err
	}
	symMap := make(map[int64]document.Symbol, len(syms))
	for _, s := range syms {
		symMap[s.ID] = s
	}

	legendItems := buildLegendSwatches(meta, resolved)
	legendSyms := buildLegendSymbols(points, symMap)

	maxBarMM := math.Min(65.0, plan.FooterRect.W*0.32)
	if !plan.ShowLegend {
		maxBarMM = math.Min(80.0, plan.FooterRect.W*0.45)
	}
	scaleBar := ComputeScaleBar(plan.MetersPerMM, maxBarMM)

	viewName := activeView.Name
	if viewName == "" {
		viewName = "Default"
	}

	return &Scene{
		Meta:         meta,
		ViewName:     viewName,
		ViewSlug:     activeView.Slug,
		Plan:         plan,
		Layers:       resolved,
		Visibility:   vis,
		Edges:        edges,
		Vertices:     vertices,
		Points:       points,
		Paths:        paths,
		SymbolsByID:  symMap,
		LegendItems:  legendItems,
		LegendSyms:   legendSyms,
		ScaleBarSpec: scaleBar,
	}, nil
}

// CompositeHexColor blends all visible dense layers at (col, row) over the canvas background.
func (s *Scene) CompositeHexColor(col, row int) RGB {
	bg := RGB{244, 244, 245}
	for i := range s.Layers {
		rl := &s.Layers[i]
		c := rl.ColorAt(col, row)
		if rl.Layer.Slug == "hillshade" && i > 0 {
			mult := RGB{
				R: uint8(math.Round(float64(bg.R) * float64(c.R) / 255.0)),
				G: uint8(math.Round(float64(bg.G) * float64(c.G) / 255.0)),
				B: uint8(math.Round(float64(bg.B) * float64(c.B) / 255.0)),
			}
			bg = BlendRGB(bg, mult, rl.Opacity)
		} else {
			bg = BlendRGB(bg, c, rl.Opacity)
		}
	}
	return bg
}

// buildLegendSwatches collects categories actually present in the primary visible categorical layer
// (or all categories if the map is uniform/unpainted), capped cleanly for print layout.
func buildLegendSwatches(meta document.MapMeta, layers []ResolvedLayer) []LegendSwatch {
	// Prefer the top-most categorical layer that has painted chunks; fall back to any categorical layer.
	var primary *ResolvedLayer
	for i := len(layers) - 1; i >= 0; i-- {
		if len(layers[i].Categories) > 0 && len(layers[i].chunks) > 0 {
			primary = &layers[i]
			break
		}
	}
	if primary == nil {
		for i := len(layers) - 1; i >= 0; i-- {
			if len(layers[i].Categories) > 0 {
				primary = &layers[i]
				break
			}
		}
	}
	if primary == nil {
		return nil
	}

	// Sample used codes (full scan up to 250k hexes, strided sample above that).
	used := make(map[int]bool)
	total := meta.Cols * meta.Rows
	step := 1
	if total > 250_000 {
		step = int(math.Ceil(math.Sqrt(float64(total) / 250_000.0)))
	}
	for r := 0; r < meta.Rows; r += step {
		for c := 0; c < meta.Cols; c += step {
			used[int(primary.ValueAt(c, r))] = true
		}
	}

	out := make([]LegendSwatch, 0, len(primary.Categories))
	for _, cat := range primary.Categories {
		if used[cat.Code] {
			out = append(out, LegendSwatch{Label: cat.Label, Color: ParseHexColor(cat.ColorHex)})
		}
	}
	// If only 1 or 0 categories are painted so far, include up to 6 defaults so the legend is informative.
	if len(out) <= 1 {
		out = out[:0]
		for _, cat := range primary.Categories {
			out = append(out, LegendSwatch{Label: cat.Label, Color: ParseHexColor(cat.ColorHex)})
			if len(out) >= 8 {
				break
			}
		}
	}
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func buildLegendSymbols(points []document.PointFeature, symMap map[int64]document.Symbol) []LegendSymbolItem {
	seen := make(map[int64]bool)
	out := make([]LegendSymbolItem, 0)
	for _, pt := range points {
		if pt.SymbolID == nil || seen[*pt.SymbolID] {
			continue
		}
		if sym, ok := symMap[*pt.SymbolID]; ok {
			seen[*pt.SymbolID] = true
			out = append(out, LegendSymbolItem{Name: sym.Name, Symbol: sym})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}
