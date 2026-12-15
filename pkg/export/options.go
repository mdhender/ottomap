package export

import (
	"errors"
	"fmt"
	"math"

	"app/pkg/document"
	"app/pkg/hex"
)

const (
	MMPerInch = 25.4
	PtPerInch = 72.0
	PtPerMM   = PtPerInch / MMPerInch
)

var Sqrt3 = math.Sqrt(3)

type Format string

const (
	FormatPDF  Format = "pdf"
	FormatSVG  Format = "svg"
	FormatPNG  Format = "png"
	FormatJSON Format = "json"
)

type PaperSize string

const (
	PaperLetter PaperSize = "letter"
	PaperLegal  PaperSize = "legal"
	PaperA4     PaperSize = "a4"
	PaperA3     PaperSize = "a3"
	PaperCustom PaperSize = "custom"
)

type PageOrientation string

const (
	OrientationPortrait  PageOrientation = "portrait"
	OrientationLandscape PageOrientation = "landscape"
)

type ScaleMode string

const (
	ScaleFit   ScaleMode = "fit"
	ScaleFixed ScaleMode = "fixed"
)

// Options configures a print or data export of an .ottomap document.
type Options struct {
	Format          Format          `json:"format"`
	ViewSlug        string          `json:"view_slug"`
	PaperSize       PaperSize       `json:"paper_size"`
	Orientation     PageOrientation `json:"orientation"`
	CustomWidthMM   float64         `json:"custom_width_mm"`
	CustomHeightMM  float64         `json:"custom_height_mm"`
	MarginMM        float64         `json:"margin_mm"`
	ScaleMode       ScaleMode       `json:"scale_mode"`
	HexSizeMM       float64         `json:"hex_size_mm"` // Flat-to-flat physical hex size in mm (25.4 = 1.0 in)
	OverlapMM       float64         `json:"overlap_mm"`
	DPI             int             `json:"dpi"`
	ShowTitle       *bool           `json:"show_title,omitempty"`
	ShowScaleBar    *bool           `json:"show_scale_bar,omitempty"`
	ShowLegend      *bool           `json:"show_legend,omitempty"`
	ShowCropMarks   *bool           `json:"show_crop_marks,omitempty"`
	ShowTileLabels  *bool           `json:"show_tile_labels,omitempty"`
	ShowHexOutlines *bool           `json:"show_hex_outlines,omitempty"`
	TileCol         *int            `json:"tile_col,omitempty"` // Optional 0-based tile column for single-tile SVG/PNG
	TileRow         *int            `json:"tile_row,omitempty"` // Optional 0-based tile row for single-tile SVG/PNG
	VisibleLayers   []string        `json:"visible_layers,omitempty"`
	LayerOpacity    map[string]int  `json:"layer_opacity,omitempty"`
}

func BoolPtr(v bool) *bool { return &v }

func boolOr(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

// RectMM is a rectangle in page millimeters with origin at top-left.
type RectMM struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// TilePlan describes a single printed page tile in a potentially multipage grid.
type TilePlan struct {
	Index    int     `json:"index"`     // 1-based page number
	Col      int     `json:"col"`       // 0-based tile column
	Row      int     `json:"row"`       // 0-based tile row
	WorldX0  float64 `json:"world_x0"`  // World-space X at left edge of MapRect
	WorldY0  float64 `json:"world_y0"`  // World-space Y at top edge of MapRect
	WorldX1  float64 `json:"world_x1"`  // World-space X at right edge of MapRect
	WorldY1  float64 `json:"world_y1"`  // World-space Y at bottom edge of MapRect
	Label    string  `json:"label"`     // e.g., "Row 1, Col 2 (Page 2 of 6)"
	HasLeft  bool    `json:"has_left"`  // Adjacent tile exists on left
	HasRight bool    `json:"has_right"` // Adjacent tile exists on right
	HasTop   bool    `json:"has_top"`   // Adjacent tile exists above
	HasBot   bool    `json:"has_bot"`   // Adjacent tile exists below
}

// Plan holds the resolved physical page layout and tiling grid for an export.
type Plan struct {
	Format            Format          `json:"format"`
	PaperSize         PaperSize       `json:"paper_size"`
	Orientation       PageOrientation `json:"orientation"`
	ScaleMode         ScaleMode       `json:"scale_mode"`
	PageWidthMM       float64         `json:"page_width_mm"`
	PageHeightMM      float64         `json:"page_height_mm"`
	MarginMM          float64         `json:"margin_mm"`
	OverlapMM         float64         `json:"overlap_mm"`
	MapRect           RectMM          `json:"map_rect"`
	TitleRect         RectMM          `json:"title_rect"`
	FooterRect        RectMM          `json:"footer_rect"`
	MapWidthMM        float64         `json:"map_width_mm"`
	MapHeightMM       float64         `json:"map_height_mm"`
	MMPerWorldUnit    float64         `json:"mm_per_world_unit"`
	EffectiveHexMM    float64         `json:"effective_hex_mm"`
	MetersPerMM       float64         `json:"meters_per_mm"`
	TileCols          int             `json:"tile_cols"`
	TileRows          int             `json:"tile_rows"`
	TotalPages        int             `json:"total_pages"`
	DPI               int             `json:"dpi"`
	PixelWidth        int             `json:"pixel_width"`
	PixelHeight       int             `json:"pixel_height"`
	ShowTitle         bool            `json:"show_title"`
	ShowScaleBar      bool            `json:"show_scale_bar"`
	ShowLegend        bool            `json:"show_legend"`
	ShowCropMarks     bool            `json:"show_crop_marks"`
	ShowTileLabels    bool            `json:"show_tile_labels"`
	ShowHexOutlines   bool            `json:"show_hex_outlines"`
	HexOutlinesForced bool            `json:"-"`
	Tiles             []TilePlan      `json:"tiles"`
}

// PaperDimensionsMM returns the portrait (width, height) in millimeters for a paper size.
func PaperDimensionsMM(size PaperSize, customW, customH float64) (float64, float64, error) {
	switch size {
	case "", PaperLetter:
		return 215.9, 279.4, nil
	case PaperLegal:
		return 215.9, 355.6, nil
	case PaperA4:
		return 210.0, 297.0, nil
	case PaperA3:
		return 297.0, 420.0, nil
	case PaperCustom:
		if customW < 50 || customH < 50 || customW > 3000 || customH > 3000 {
			return 0, 0, errors.New("custom paper dimensions must be between 50 mm and 3000 mm")
		}
		return customW, customH, nil
	default:
		return 0, 0, fmt.Errorf("unsupported paper size %q", size)
	}
}

// NormalizeOptions applies sensible defaults and validates export options.
func NormalizeOptions(opts Options) (Options, error) {
	if opts.Format == "" {
		opts.Format = FormatPDF
	}
	switch opts.Format {
	case FormatPDF, FormatSVG, FormatPNG, FormatJSON:
	default:
		return opts, fmt.Errorf("unsupported export format %q", opts.Format)
	}

	if opts.PaperSize == "" {
		opts.PaperSize = PaperLetter
	}
	if _, _, err := PaperDimensionsMM(opts.PaperSize, opts.CustomWidthMM, opts.CustomHeightMM); err != nil {
		return opts, err
	}

	if opts.Orientation == "" {
		opts.Orientation = OrientationLandscape
	}
	if opts.Orientation != OrientationPortrait && opts.Orientation != OrientationLandscape {
		return opts, fmt.Errorf("invalid page orientation %q", opts.Orientation)
	}

	if opts.ScaleMode == "" {
		opts.ScaleMode = ScaleFit
	}
	if opts.ScaleMode != ScaleFit && opts.ScaleMode != ScaleFixed {
		return opts, fmt.Errorf("invalid scale mode %q", opts.ScaleMode)
	}

	if opts.HexSizeMM <= 0 {
		opts.HexSizeMM = MMPerInch // 25.4 mm = exact 1.0 inch tabletop hex
	}
	if opts.HexSizeMM < 2 || opts.HexSizeMM > 500 {
		return opts, errors.New("hex_size_mm must be between 2 and 500")
	}

	if opts.MarginMM <= 0 {
		opts.MarginMM = 12.7 // 0.5 inch
	}
	if opts.MarginMM < 0 || opts.MarginMM > 80 {
		return opts, errors.New("margin_mm must be between 0 and 80")
	}

	if opts.OverlapMM < 0 || opts.OverlapMM > 50 {
		return opts, errors.New("overlap_mm must be between 0 and 50")
	}

	if opts.DPI <= 0 {
		opts.DPI = 150
	}
	if opts.DPI < 36 || opts.DPI > 600 {
		return opts, errors.New("dpi must be between 36 and 600")
	}

	return opts, nil
}

// ComputePlan calculates exact page dimensions, physical scale, furniture rects, and tiling grid.
func ComputePlan(meta document.MapMeta, opts Options) (Plan, error) {
	opts, err := NormalizeOptions(opts)
	if err != nil {
		return Plan{}, err
	}

	pw, ph, err := PaperDimensionsMM(opts.PaperSize, opts.CustomWidthMM, opts.CustomHeightMM)
	if err != nil {
		return Plan{}, err
	}
	if opts.Orientation == OrientationLandscape && pw < ph {
		pw, ph = ph, pw
	} else if opts.Orientation == OrientationPortrait && pw > ph {
		pw, ph = ph, pw
	}

	margin := opts.MarginMM
	innerW := pw - 2*margin
	innerH := ph - 2*margin
	if innerW < 30 || innerH < 30 {
		return Plan{}, errors.New("margins leave insufficient printable area on page")
	}

	showTitle := boolOr(opts.ShowTitle, true)
	showScaleBar := boolOr(opts.ShowScaleBar, true)
	showLegend := boolOr(opts.ShowLegend, true)
	showCropMarks := boolOr(opts.ShowCropMarks, opts.ScaleMode == ScaleFixed)
	showTileLabels := boolOr(opts.ShowTileLabels, opts.ScaleMode == ScaleFixed)

	titleH := 0.0
	if showTitle {
		titleH = 12.0
	}
	footerH := 0.0
	if showLegend {
		footerH = 22.0
	} else if showScaleBar || showTileLabels {
		footerH = 11.0
	}

	titleRect := RectMM{X: margin, Y: margin, W: innerW, H: titleH}
	gapTop := 0.0
	if titleH > 0 {
		gapTop = 2.5
	}
	gapBot := 0.0
	if footerH > 0 {
		gapBot = 2.5
	}

	mapY := margin + titleH + gapTop
	mapH := innerH - titleH - gapTop - footerH - gapBot
	if mapH < 20 {
		// Reclaim furniture space on tiny custom paper sizes.
		titleH = 0
		footerH = 0
		showTitle = false
		showLegend = false
		showScaleBar = false
		mapY = margin
		mapH = innerH
	}
	mapRect := RectMM{X: margin, Y: mapY, W: innerW, H: mapH}
	footerRect := RectMM{X: margin, Y: mapY + mapH + gapBot, W: innerW, H: footerH}

	bounds := MapWorldBounds(meta.Cols, meta.Rows, meta.Orientation)

	var mmPerWorld float64
	var overlap float64
	var tileCols, tileRows int
	var tiles []TilePlan

	if opts.ScaleMode == ScaleFit {
		pad := 2.0
		availW := math.Max(10, mapRect.W-2*pad)
		availH := math.Max(10, mapRect.H-2*pad)
		mmPerWorld = math.Min(availW/bounds.Width, availH/bounds.Height)
		tileCols = 1
		tileRows = 1
		overlap = 0

		visWorldW := mapRect.W / mmPerWorld
		visWorldH := mapRect.H / mmPerWorld
		cx := bounds.MinX + bounds.Width/2
		cy := bounds.MinY + bounds.Height/2
		tiles = []TilePlan{{
			Index:   1,
			Col:     0,
			Row:     0,
			WorldX0: cx - visWorldW/2,
			WorldY0: cy - visWorldH/2,
			WorldX1: cx + visWorldW/2,
			WorldY1: cy + visWorldH/2,
			Label:   "Row 1, Col 1 (Page 1 of 1)",
		}}
	} else {
		// Exact physical flat-to-flat hex sizing:
		// Flat-to-flat distance in unit-radius world space is Sqrt3.
		mmPerWorld = opts.HexSizeMM / Sqrt3
		mapWMM := bounds.Width * mmPerWorld
		mapHMM := bounds.Height * mmPerWorld

		overlap = opts.OverlapMM
		maxOverlap := math.Min(mapRect.W, mapRect.H) * 0.35
		if overlap > maxOverlap {
			overlap = maxOverlap
		}

		if mapWMM <= mapRect.W+1e-6 {
			tileCols = 1
		} else {
			stepW := mapRect.W - overlap
			tileCols = int(math.Ceil((mapWMM-overlap)/stepW - 1e-9))
			if tileCols < 1 {
				tileCols = 1
			}
		}

		if mapHMM <= mapRect.H+1e-6 {
			tileRows = 1
		} else {
			stepH := mapRect.H - overlap
			tileRows = int(math.Ceil((mapHMM-overlap)/stepH - 1e-9))
			if tileRows < 1 {
				tileRows = 1
			}
		}

		if tileCols == 1 && tileRows == 1 {
			overlap = 0
		}

		total := tileCols * tileRows
		if total > 400 {
			return Plan{}, fmt.Errorf("tiling requires %d pages (%d×%d); increase paper size or decrease hex size", total, tileCols, tileRows)
		}

		stepW := mapRect.W - overlap
		stepH := mapRect.H - overlap
		visWorldW := mapRect.W / mmPerWorld
		visWorldH := mapRect.H / mmPerWorld

		// Center single-axis fits nicely on the sheet.
		originMMX := 0.0
		if tileCols == 1 {
			originMMX = -(mapRect.W - mapWMM) / 2
		}
		originMMY := 0.0
		if tileRows == 1 {
			originMMY = -(mapRect.H - mapHMM) / 2
		}

		tiles = make([]TilePlan, 0, total)
		idx := 0
		for tr := range tileRows {
			for tc := range tileCols {
				idx++
				mmX0 := originMMX + float64(tc)*stepW
				mmY0 := originMMY + float64(tr)*stepH
				wx0 := bounds.MinX + mmX0/mmPerWorld
				wy0 := bounds.MinY + mmY0/mmPerWorld
				tiles = append(tiles, TilePlan{
					Index:    idx,
					Col:      tc,
					Row:      tr,
					WorldX0:  wx0,
					WorldY0:  wy0,
					WorldX1:  wx0 + visWorldW,
					WorldY1:  wy0 + visWorldH,
					Label:    fmt.Sprintf("Row %d, Col %d (Page %d of %d)", tr+1, tc+1, idx, total),
					HasLeft:  tc > 0,
					HasRight: tc < tileCols-1,
					HasTop:   tr > 0,
					HasBot:   tr < tileRows-1,
				})
			}
		}
	}

	effectiveHexMM := mmPerWorld * Sqrt3
	// 1 hex flat-to-flat = 2 * ApothemMeters = effectiveHexMM mm on paper.
	metersPerMM := (2.0 * meta.ApothemMeters) / effectiveHexMM

	pixW := int(math.Round(pw / MMPerInch * float64(opts.DPI)))
	pixH := int(math.Round(ph / MMPerInch * float64(opts.DPI)))

	plan := Plan{
		Format:            opts.Format,
		PaperSize:         opts.PaperSize,
		Orientation:       opts.Orientation,
		ScaleMode:         opts.ScaleMode,
		PageWidthMM:       pw,
		PageHeightMM:      ph,
		MarginMM:          margin,
		OverlapMM:         overlap,
		MapRect:           mapRect,
		TitleRect:         titleRect,
		FooterRect:        footerRect,
		MapWidthMM:        bounds.Width * mmPerWorld,
		MapHeightMM:       bounds.Height * mmPerWorld,
		MMPerWorldUnit:    mmPerWorld,
		EffectiveHexMM:    effectiveHexMM,
		MetersPerMM:       metersPerMM,
		TileCols:          tileCols,
		TileRows:          tileRows,
		TotalPages:        len(tiles),
		DPI:               opts.DPI,
		PixelWidth:        pixW,
		PixelHeight:       pixH,
		ShowTitle:         showTitle,
		ShowScaleBar:      showScaleBar,
		ShowLegend:        showLegend,
		ShowCropMarks:     showCropMarks,
		ShowTileLabels:    showTileLabels,
		ShowHexOutlines:   boolOr(opts.ShowHexOutlines, true),
		HexOutlinesForced: opts.ShowHexOutlines != nil,
		Tiles:             tiles,
	}

	return plan, nil
}

// WorldBounds describes the bounding box of a hex map in unit-radius world space.
type WorldBounds struct {
	MinX, MinY, MaxX, MaxY, Width, Height float64
}

// WorldPoint is a 2D coordinate in unit-radius hex world space.
type WorldPoint struct {
	X, Y float64
}

var (
	FlatCorners   [6][2]float64
	PointyCorners [6][2]float64
)

func init() {
	for i := range 6 {
		radFlat := (math.Pi / 3.0) * float64(i)
		FlatCorners[i] = [2]float64{math.Cos(radFlat), math.Sin(radFlat)}

		radPointy := (math.Pi/3.0)*float64(i) + math.Pi/6.0
		PointyCorners[i] = [2]float64{math.Cos(radPointy), math.Sin(radPointy)}
	}
}

// MapWorldBounds matches resources/js/editor/hexMath.ts mapWorldBounds.
func MapWorldBounds(cols, rows int, orientation hex.Orientation) WorldBounds {
	if orientation == hex.OrientationFlat {
		minX := -1.0
		minY := -Sqrt3 / 2.0
		maxX := 1.5*float64(cols-1) + 1.0
		maxY := Sqrt3*(float64(rows)-0.5) + Sqrt3/2.0
		return WorldBounds{minX, minY, maxX, maxY, maxX - minX, maxY - minY}
	}
	minX := -Sqrt3 / 2.0
	minY := -1.0
	maxX := Sqrt3*(float64(cols)-0.5) + Sqrt3/2.0
	maxY := 1.5*float64(rows-1) + 1.0
	return WorldBounds{minX, minY, maxX, maxY, maxX - minX, maxY - minY}
}

// OffsetToWorld returns unit-radius world coordinates for hex (col, row).
func OffsetToWorld(col, row int, layout hex.OffsetLayout) WorldPoint {
	switch layout {
	case hex.OffsetOddQ:
		return WorldPoint{X: 1.5 * float64(col), Y: Sqrt3 * (float64(row) + 0.5*float64(col&1))}
	case hex.OffsetEvenQ:
		return WorldPoint{X: 1.5 * float64(col), Y: Sqrt3 * (float64(row) + 0.5*float64((col+1)&1))}
	case hex.OffsetOddR:
		return WorldPoint{X: Sqrt3 * (float64(col) + 0.5*float64(row&1)), Y: 1.5 * float64(row)}
	default: // even-r
		return WorldPoint{X: Sqrt3 * (float64(col) + 0.5*float64((row+1)&1)), Y: 1.5 * float64(row)}
	}
}

func AxialToOffset(q, r int, layout hex.OffsetLayout) (col, row int) {
	switch layout {
	case hex.OffsetOddQ:
		return q, r + ((q - (q & 1)) >> 1)
	case hex.OffsetEvenQ:
		return q, r + ((q + (q & 1)) >> 1)
	case hex.OffsetOddR:
		return q + ((r - (r & 1)) >> 1), r
	default: // even-r
		return q + ((r + (r & 1)) >> 1), r
	}
}

func AxialToWorld(q, r int, layout hex.OffsetLayout) WorldPoint {
	col, row := AxialToOffset(q, r, layout)
	return OffsetToWorld(col, row, layout)
}

func HexOffsetToWorld(q, r int, offsetX, offsetY float64, layout hex.OffsetLayout) WorldPoint {
	c := AxialToWorld(q, r, layout)
	return WorldPoint{X: c.X + offsetX, Y: c.Y + offsetY}
}

var flatDirCorners = [6][2]int{
	{0, 1}, {5, 0}, {4, 5}, {3, 4}, {2, 3}, {1, 2},
}

var pointyDirCorners = [6][2]int{
	{5, 0}, {4, 5}, {3, 4}, {2, 3}, {1, 2}, {0, 1},
}

// EdgeWorldEndpoints matches hexMath.ts edgeWorldEndpoints.
func EdgeWorldEndpoints(q, r, dir int, layout hex.OffsetLayout) (WorldPoint, WorldPoint) {
	center := AxialToWorld(q, r, layout)
	isFlat := layout == hex.OffsetOddQ || layout == hex.OffsetEvenQ
	d := ((dir % 6) + 6) % 6
	if isFlat {
		c := flatDirCorners[d]
		return WorldPoint{X: center.X + FlatCorners[c[0]][0], Y: center.Y + FlatCorners[c[0]][1]},
			WorldPoint{X: center.X + FlatCorners[c[1]][0], Y: center.Y + FlatCorners[c[1]][1]}
	}
	c := pointyDirCorners[d]
	return WorldPoint{X: center.X + PointyCorners[c[0]][0], Y: center.Y + PointyCorners[c[0]][1]},
		WorldPoint{X: center.X + PointyCorners[c[1]][0], Y: center.Y + PointyCorners[c[1]][1]}
}

// VertexWorldPosition matches hexMath.ts vertexWorldPosition.
func VertexWorldPosition(q, r, cornerSlot int, layout hex.OffsetLayout) WorldPoint {
	center := AxialToWorld(q, r, layout)
	isFlat := layout == hex.OffsetOddQ || layout == hex.OffsetEvenQ
	if isFlat {
		idx := 1
		if cornerSlot == 0 {
			idx = 2
		}
		return WorldPoint{X: center.X + FlatCorners[idx][0], Y: center.Y + FlatCorners[idx][1]}
	}
	idx := 0
	if cornerSlot == 0 {
		idx = 1
	}
	return WorldPoint{X: center.X + PointyCorners[idx][0], Y: center.Y + PointyCorners[idx][1]}
}

// VisibleOffsetRange returns the inclusive [col0..col1], [row0..row1] overlapping a world rect.
func VisibleOffsetRange(wx0, wy0, wx1, wy1 float64, cols, rows int, orientation hex.Orientation) (col0, col1, row0, row1 int) {
	if orientation == hex.OrientationFlat {
		col0 = max(0, int(math.Floor((wx0-1)/1.5))-1)
		col1 = min(cols-1, int(math.Ceil((wx1+1)/1.5))+1)
		row0 = max(0, int(math.Floor((wy0-Sqrt3)/Sqrt3))-1)
		row1 = min(rows-1, int(math.Ceil((wy1+Sqrt3)/Sqrt3))+1)
		return col0, col1, row0, row1
	}
	col0 = max(0, int(math.Floor((wx0-Sqrt3)/Sqrt3))-1)
	col1 = min(cols-1, int(math.Ceil((wx1+Sqrt3)/Sqrt3))+1)
	row0 = max(0, int(math.Floor((wy0-1)/1.5))-1)
	row1 = min(rows-1, int(math.Ceil((wy1+1)/1.5))+1)
	return col0, col1, row0, row1
}

// ScaleBarSpec holds the computed geographical scale bar parameters for a page.
type ScaleBarSpec struct {
	LengthMM  float64
	DistanceM float64
	Label     string
	Segments  int
}

// ComputeScaleBar picks a cartographically clean scale bar length fitting within maxMM.
func ComputeScaleBar(metersPerMM float64, maxMM float64) ScaleBarSpec {
	if metersPerMM <= 0 || maxMM <= 5 {
		return ScaleBarSpec{}
	}
	maxMeters := metersPerMM * maxMM
	// Candidate nice distances in meters.
	bases := []float64{1, 2, 5}
	bestM := 100.0
	for exp := 0; exp <= 8; exp++ {
		mult := math.Pow(10, float64(exp))
		for _, b := range bases {
			cand := b * mult
			if cand <= maxMeters {
				bestM = cand
			}
		}
	}
	lengthMM := bestM / metersPerMM
	if lengthMM < 10 && maxMM >= 15 {
		lengthMM = maxMM * 0.6
		bestM = lengthMM * metersPerMM
	}
	var label string
	if bestM >= 1000 {
		km := bestM / 1000
		if math.Abs(km-math.Round(km)) < 1e-6 {
			label = fmt.Sprintf("%.0f km", km)
		} else {
			label = fmt.Sprintf("%.1f km", km)
		}
	} else {
		label = fmt.Sprintf("%.0f m", bestM)
	}
	return ScaleBarSpec{
		LengthMM:  lengthMM,
		DistanceM: bestM,
		Label:     label,
		Segments:  4,
	}
}
