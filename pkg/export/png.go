package export

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sort"
	"strings"

	"app/pkg/hex"
)

const maxPNGPixels = 36_000_000 // ~6000x6000 safety cap

// RenderPNG rasterizes the selected tile (default tile 0) to a high-DPI PNG image.
func RenderPNG(scene *Scene, tileIdx int) ([]byte, error) {
	plan := scene.Plan
	meta := scene.Meta
	if tileIdx < 0 || tileIdx >= len(plan.Tiles) {
		tileIdx = 0
	}
	tile := plan.Tiles[tileIdx]

	w := plan.PixelWidth
	h := plan.PixelHeight
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("invalid png dimensions %dx%d", w, h)
	}
	if w*h > maxPNGPixels {
		scale := math.Sqrt(float64(maxPNGPixels) / float64(w*h))
		w = max(1, int(math.Floor(float64(w)*scale)))
		h = max(1, int(math.Floor(float64(h)*scale)))
	}

	pxPerMM := float64(w) / plan.PageWidthMM
	toPxX := func(mmX float64) float64 { return mmX * pxPerMM }
	toPxY := func(mmY float64) float64 { return mmY * pxPerMM }

	mr := plan.MapRect
	wToX := func(wx float64) float64 { return toPxX(mr.X + (wx-tile.WorldX0)*plan.MMPerWorldUnit) }
	wToY := func(wy float64) float64 { return toPxY(mr.Y + (wy-tile.WorldY0)*plan.MMPerWorldUnit) }

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fillRect(img, 0, 0, w, h, color.RGBA{255, 255, 255, 255})

	clip := image.Rect(
		int(math.Floor(toPxX(mr.X))),
		int(math.Floor(toPxY(mr.Y))),
		int(math.Ceil(toPxX(mr.X+mr.W))),
		int(math.Ceil(toPxY(mr.Y+mr.H))),
	).Intersect(img.Bounds())

	fillRect(img, clip.Min.X, clip.Min.Y, clip.Max.X, clip.Max.Y, color.RGBA{248, 250, 252, 255})

	// 1. Hex fills + optional outlines.
	corners := FlatCorners
	if meta.Orientation == hex.OrientationPointy {
		corners = PointyCorners
	}
	col0, col1, row0, row1 := VisibleOffsetRange(tile.WorldX0, tile.WorldY0, tile.WorldX1, tile.WorldY1, meta.Cols, meta.Rows, meta.Orientation)

	strokeOutlines := scene.Visibility.HexOutlines && plan.EffectiveHexMM >= 2.2
	outlinePx := math.Max(1.0, plan.EffectiveHexMM*0.02*pxPerMM)
	outlineCol := color.RGBA{71, 85, 105, 190}

	var poly [6][2]float64
	for row := row0; row <= row1; row++ {
		for col := col0; col <= col1; col++ {
			center := OffsetToWorld(col, row, meta.OffsetLayout)
			c := scene.CompositeHexColor(col, row)
			for i := range 6 {
				poly[i][0] = wToX(center.X + corners[i][0])
				poly[i][1] = wToY(center.Y + corners[i][1])
			}
			fillConvexPoly(img, clip, poly[:], color.RGBA{c.R, c.G, c.B, 255})
			if strokeOutlines {
				for i := range 6 {
					next := (i + 1) % 6
					drawThickLine(img, clip, poly[i][0], poly[i][1], poly[next][0], poly[next][1], outlinePx, outlineCol)
				}
			}
		}
	}

	scalePx := plan.MMPerWorldUnit * pxPerMM

	// 2. Rivers.
	if scene.Visibility.Rivers && len(scene.Edges) > 0 {
		alpha := uint8(math.Round(scene.Visibility.RiversOpacity * 255))
		for _, e := range scene.Edges {
			if e.Kind != "river" {
				continue
			}
			a, b := EdgeWorldEndpoints(e.Q, e.R, e.Dir, meta.OffsetLayout)
			if !segIntersectsWorld(a, b, tile) {
				continue
			}
			lw := math.Max(1.5, scalePx*0.14*math.Max(0.5, e.Width))
			drawThickLine(img, clip, wToX(a.X), wToY(a.Y), wToX(b.X), wToY(b.Y), lw+1.6, color.RGBA{12, 74, 110, alpha})
			drawThickLine(img, clip, wToX(a.X), wToY(a.Y), wToX(b.X), wToY(b.Y), lw, color.RGBA{56, 189, 248, alpha})
		}
	}

	// 3. Roads & paths.
	if scene.Visibility.Roads && len(scene.Paths) > 0 {
		alpha := uint8(math.Round(scene.Visibility.RoadsOpacity * 255))
		for _, p := range scene.Paths {
			if len(p.Waypoints) < 2 {
				continue
			}
			mult := 0.10
			if p.Feature.Kind == "trade_route" {
				mult = 0.13
			} else if p.Feature.Kind == "trail" {
				mult = 0.07
			}
			lw := math.Max(1.2, scalePx*mult)
			for i := 0; i < len(p.Waypoints)-1; i++ {
				wp0 := p.Waypoints[i]
				wp1 := p.Waypoints[i+1]
				a := HexOffsetToWorld(wp0.Q, wp0.R, wp0.OffsetX, wp0.OffsetY, meta.OffsetLayout)
				b := HexOffsetToWorld(wp1.Q, wp1.R, wp1.OffsetX, wp1.OffsetY, meta.OffsetLayout)
				switch p.Feature.Kind {
				case "trail":
					drawThickLine(img, clip, wToX(a.X), wToY(a.Y), wToX(b.X), wToY(b.Y), lw, color.RGBA{120, 113, 108, alpha})
				case "trade_route":
					drawThickLine(img, clip, wToX(a.X), wToY(a.Y), wToX(b.X), wToY(b.Y), lw+1.6, color.RGBA{24, 24, 27, alpha})
					drawThickLine(img, clip, wToX(a.X), wToY(a.Y), wToX(b.X), wToY(b.Y), lw, color.RGBA{251, 191, 36, alpha})
				default:
					drawThickLine(img, clip, wToX(a.X), wToY(a.Y), wToX(b.X), wToY(b.Y), lw+1.6, color.RGBA{41, 37, 36, alpha})
					drawThickLine(img, clip, wToX(a.X), wToY(a.Y), wToX(b.X), wToY(b.Y), lw, color.RGBA{217, 119, 6, alpha})
				}
			}
		}
	}

	// 4. Borders / walls / cliffs.
	if scene.Visibility.Borders && len(scene.Edges) > 0 {
		alpha := uint8(math.Round(scene.Visibility.BordersOpacity * 255))
		for _, e := range scene.Edges {
			if e.Kind == "river" {
				continue
			}
			a, b := EdgeWorldEndpoints(e.Q, e.R, e.Dir, meta.OffsetLayout)
			if !segIntersectsWorld(a, b, tile) {
				continue
			}
			lw := math.Max(1.5, scalePx*0.12*math.Max(0.5, e.Width))
			switch e.Kind {
			case "wall":
				drawThickLine(img, clip, wToX(a.X), wToY(a.Y), wToX(b.X), wToY(b.Y), lw+2.0, color.RGBA{24, 24, 27, alpha})
				drawThickLine(img, clip, wToX(a.X), wToY(a.Y), wToX(b.X), wToY(b.Y), lw, color.RGBA{228, 228, 231, alpha})
			case "cliff":
				drawThickLine(img, clip, wToX(a.X), wToY(a.Y), wToX(b.X), wToY(b.Y), lw+1.0, color.RGBA{120, 53, 15, alpha})
			default:
				drawThickLine(img, clip, wToX(a.X), wToY(a.Y), wToX(b.X), wToY(b.Y), lw, color.RGBA{225, 29, 72, alpha})
			}
		}
	}

	// 5. Vertices.
	if scene.Visibility.Vertices && len(scene.Vertices) > 0 {
		rPx := math.Max(2.5, math.Min(8.0, scalePx*0.16))
		for _, v := range scene.Vertices {
			pos := VertexWorldPosition(v.Q, v.R, v.Corner, meta.OffsetLayout)
			if pos.X < tile.WorldX0-1 || pos.X > tile.WorldX1+1 || pos.Y < tile.WorldY0-1 || pos.Y > tile.WorldY1+1 {
				continue
			}
			fill := color.RGBA{245, 158, 11, 255}
			if v.Kind == "junction" {
				fill = color.RGBA{56, 189, 248, 255}
			} else if v.Kind == "outlet" {
				fill = color.RGBA{45, 212, 191, 255}
			}
			drawFilledCircle(img, clip, wToX(pos.X), wToY(pos.Y), rPx+1.2, color.RGBA{9, 9, 11, 255})
			drawFilledCircle(img, clip, wToX(pos.X), wToY(pos.Y), rPx, fill)
		}
	}

	// 6. Settlements / Points.
	if scene.Visibility.Settlements && len(scene.Points) > 0 {
		for _, pt := range scene.Points {
			wpt := HexOffsetToWorld(pt.Q, pt.R, pt.OffsetX, pt.OffsetY, meta.OffsetLayout)
			if wpt.X < tile.WorldX0-2 || wpt.X > tile.WorldX1+2 || wpt.Y < tile.WorldY0-2 || wpt.Y > tile.WorldY1+2 {
				continue
			}
			symScale := 1.0
			fill := color.RGBA{254, 243, 199, 255}
			if pt.SymbolID != nil {
				if sym, ok := scene.SymbolsByID[*pt.SymbolID]; ok {
					symScale = sym.DefaultScale
					if sym.Slug == "capital" {
						fill = color.RGBA{245, 158, 11, 255}
					} else if sym.Slug == "port" {
						fill = color.RGBA{14, 165, 233, 255}
					}
				}
			}
			rPx := math.Max(4.0, math.Min(18.0, scalePx*0.32*symScale))
			cx, cy := wToX(wpt.X), wToY(wpt.Y)
			drawFilledCircle(img, clip, cx, cy, rPx+1.8, color.RGBA{24, 24, 27, 255})
			drawFilledCircle(img, clip, cx, cy, rPx, fill)
			drawFilledCircle(img, clip, cx, cy, rPx*0.35, color.RGBA{24, 24, 27, 255})
		}
	}

	// 7. Settlement Labels.
	if scene.Visibility.Labels && len(scene.Points) > 0 {
		fontScale := max(1, int(math.Round(math.Max(1.0, math.Min(3.0, pxPerMM*0.36)))))
		for _, pt := range scene.Points {
			if strings.TrimSpace(pt.Name) == "" {
				continue
			}
			wpt := HexOffsetToWorld(pt.Q, pt.R, pt.OffsetX, pt.OffsetY, meta.OffsetLayout)
			if wpt.X < tile.WorldX0-2 || wpt.X > tile.WorldX1+2 || wpt.Y < tile.WorldY0-2 || wpt.Y > tile.WorldY1+2 {
				continue
			}
			tw := len(pt.Name) * 6 * fontScale
			lx := int(math.Round(wToX(wpt.X))) - tw/2
			ly := int(math.Round(wToY(wpt.Y) + math.Max(6, scalePx*0.44)))
			fillRectClipped(img, clip, lx-2, ly-2, lx+tw+2, ly+7*fontScale+2, color.RGBA{255, 255, 255, 220})
			drawBitmapText(img, clip, lx, ly, fontScale, color.RGBA{15, 23, 42, 255}, pt.Name)
		}
	}

	fullBounds := img.Bounds()

	// Map frame border.
	strokeRect(img, fullBounds, clip.Min.X, clip.Min.Y, clip.Max.X, clip.Max.Y, max(1, int(math.Round(0.3*pxPerMM))), color.RGBA{30, 41, 59, 255})

	// Registration / crop marks.
	if plan.ShowCropMarks {
		markLen := math.Min(5.0, plan.MarginMM*0.45)
		gap := 1.2
		if markLen >= 1.5 {
			c := color.RGBA{51, 65, 85, 255}
			lw := math.Max(1.0, 0.2*pxPerMM)
			line := func(x0, y0, x1, y1 float64) {
				drawThickLine(img, fullBounds, toPxX(x0), toPxY(y0), toPxX(x1), toPxY(y1), lw, c)
			}
			line(mr.X-gap-markLen, mr.Y, mr.X-gap, mr.Y)
			line(mr.X, mr.Y-gap-markLen, mr.X, mr.Y-gap)
			line(mr.X+mr.W+gap, mr.Y, mr.X+mr.W+gap+markLen, mr.Y)
			line(mr.X+mr.W, mr.Y-gap-markLen, mr.X+mr.W, mr.Y-gap)
			line(mr.X-gap-markLen, mr.Y+mr.H, mr.X-gap, mr.Y+mr.H)
			line(mr.X, mr.Y+mr.H+gap, mr.X, mr.Y+mr.H+gap+markLen)
			line(mr.X+mr.W+gap, mr.Y+mr.H, mr.X+mr.W+gap+markLen, mr.Y+mr.H)
			line(mr.X+mr.W, mr.Y+mr.H+gap, mr.X+mr.W, mr.Y+mr.H+gap+markLen)
		}
	}

	// Title block.
	if plan.ShowTitle && plan.TitleRect.H > 0 {
		tr := plan.TitleRect
		titleScale := max(2, int(math.Round(pxPerMM*0.55)))
		subScale := max(1, int(math.Round(pxPerMM*0.30)))
		drawBitmapText(img, fullBounds, int(toPxX(tr.X)), int(toPxY(tr.Y+1.2)), titleScale, color.RGBA{15, 23, 42, 255}, meta.Name)
		hexKm := (meta.ApothemMeters * 2.0) / 1000.0
		subtitle := fmt.Sprintf("View: %s | %dx%d %s | 1 hex = %.1f km (%.1f mm)",
			scene.ViewName, meta.Cols, meta.Rows, meta.Orientation, hexKm, plan.EffectiveHexMM)
		drawBitmapText(img, fullBounds, int(toPxX(tr.X)), int(toPxY(tr.Y+7.2)), subScale, color.RGBA{71, 85, 105, 255}, subtitle)
	}

	// Footer: scale bar + legend.
	if plan.FooterRect.H > 0 {
		fr := plan.FooterRect
		cursorX := fr.X
		txtScale := max(1, int(math.Round(pxPerMM*0.28)))

		if plan.ShowScaleBar && scene.ScaleBarSpec.LengthMM > 0 {
			bar := scene.ScaleBarSpec
			barY := fr.Y + 3.5
			barH := 2.4
			segW := bar.LengthMM / float64(bar.Segments)
			drawBitmapText(img, fullBounds, int(toPxX(cursorX)), int(toPxY(barY-2.8)), txtScale, color.RGBA{100, 116, 139, 255}, "SCALE")
			for i := range bar.Segments {
				x0 := int(math.Round(toPxX(cursorX + float64(i)*segW)))
				x1 := int(math.Round(toPxX(cursorX + float64(i+1)*segW)))
				y0 := int(math.Round(toPxY(barY)))
				y1 := int(math.Round(toPxY(barY + barH)))
				fill := color.RGBA{15, 23, 42, 255}
				if i%2 == 1 {
					fill = color.RGBA{255, 255, 255, 255}
				}
				fillRect(img, x0, y0, x1, y1, fill)
				strokeRect(img, fullBounds, x0, y0, x1, y1, 1, color.RGBA{15, 23, 42, 255})
			}
			drawBitmapText(img, fullBounds, int(toPxX(cursorX)), int(toPxY(barY+barH+1.2)), txtScale, color.RGBA{30, 41, 59, 255}, "0")
			labelW := len(bar.Label) * 6 * txtScale
			drawBitmapText(img, fullBounds, int(toPxX(cursorX+bar.LengthMM))-labelW, int(toPxY(barY+barH+1.2)), txtScale, color.RGBA{30, 41, 59, 255}, bar.Label)
			cursorX += bar.LengthMM + 10.0
		}

		if plan.ShowLegend && len(scene.LegendItems) > 0 {
			drawBitmapText(img, fullBounds, int(toPxX(cursorX)), int(toPxY(fr.Y+0.6)), txtScale, color.RGBA{100, 116, 139, 255}, "LEGEND")
			availW := (fr.X + fr.W) - cursorX
			cols := max(1, int(availW/36.0))
			if cols > 4 {
				cols = 4
			}
			colW := availW / float64(cols)
			for i, item := range scene.LegendItems {
				rIdx := i / cols
				cIdx := i % cols
				if rIdx >= 3 {
					break
				}
				ix := cursorX + float64(cIdx)*colW
				iy := fr.Y + 4.2 + float64(rIdx)*5.2
				x0, y0 := int(toPxX(ix)), int(toPxY(iy))
				x1, y1 := int(toPxX(ix+4.0)), int(toPxY(iy+3.2))
				fillRect(img, x0, y0, x1, y1, color.RGBA{item.Color.R, item.Color.G, item.Color.B, 255})
				strokeRect(img, fullBounds, x0, y0, x1, y1, 1, color.RGBA{71, 85, 105, 255})
				drawBitmapText(img, fullBounds, int(toPxX(ix+5.2)), int(toPxY(iy+0.4)), txtScale, color.RGBA{30, 41, 59, 255}, truncateLabel(item.Label, 18))
			}
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func fillRect(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	b := img.Bounds()
	x0 = max(x0, b.Min.X)
	y0 = max(y0, b.Min.Y)
	x1 = min(x1, b.Max.X)
	y1 = min(y1, b.Max.Y)
	for y := y0; y < y1; y++ {
		off := img.PixOffset(x0, y)
		for x := x0; x < x1; x++ {
			img.Pix[off] = c.R
			img.Pix[off+1] = c.G
			img.Pix[off+2] = c.B
			img.Pix[off+3] = c.A
			off += 4
		}
	}
}

func fillRectClipped(img *image.RGBA, clip image.Rectangle, x0, y0, x1, y1 int, c color.RGBA) {
	x0 = max(x0, clip.Min.X)
	y0 = max(y0, clip.Min.Y)
	x1 = min(x1, clip.Max.X)
	y1 = min(y1, clip.Max.Y)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			blendPixel(img, x, y, c)
		}
	}
}

func strokeRect(img *image.RGBA, clip image.Rectangle, x0, y0, x1, y1, lw int, c color.RGBA) {
	fillRectClipped(img, clip, x0, y0, x1, y0+lw, c)
	fillRectClipped(img, clip, x0, y1-lw, x1, y1, c)
	fillRectClipped(img, clip, x0, y0, x0+lw, y1, c)
	fillRectClipped(img, clip, x1-lw, y0, x1, y1, c)
}

func blendPixel(img *image.RGBA, x, y int, c color.RGBA) {
	if c.A == 0 {
		return
	}
	off := img.PixOffset(x, y)
	if c.A == 255 {
		img.Pix[off] = c.R
		img.Pix[off+1] = c.G
		img.Pix[off+2] = c.B
		img.Pix[off+3] = 255
		return
	}
	a := uint32(c.A)
	inv := 255 - a
	img.Pix[off] = uint8((uint32(c.R)*a + uint32(img.Pix[off])*inv) / 255)
	img.Pix[off+1] = uint8((uint32(c.G)*a + uint32(img.Pix[off+1])*inv) / 255)
	img.Pix[off+2] = uint8((uint32(c.B)*a + uint32(img.Pix[off+2])*inv) / 255)
	img.Pix[off+3] = 255
}

func fillConvexPoly(img *image.RGBA, clip image.Rectangle, pts [][2]float64, c color.RGBA) {
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts[1:] {
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	yStart := max(clip.Min.Y, int(math.Floor(minY)))
	yEnd := min(clip.Max.Y-1, int(math.Ceil(maxY)))
	if yStart > yEnd {
		return
	}

	var xs [8]float64
	n := len(pts)
	for y := yStart; y <= yEnd; y++ {
		sy := float64(y) + 0.5
		count := 0
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			y0, y1 := pts[i][1], pts[j][1]
			if (y0 <= sy && y1 > sy) || (y1 <= sy && y0 > sy) {
				t := (sy - y0) / (y1 - y0)
				if count < len(xs) {
					xs[count] = pts[i][0] + t*(pts[j][0]-pts[i][0])
					count++
				}
			}
		}
		if count < 2 {
			continue
		}
		sort.Float64s(xs[:count])
		for k := 0; k+1 < count; k += 2 {
			x0 := max(clip.Min.X, int(math.Floor(xs[k]+0.5)))
			x1 := min(clip.Max.X, int(math.Ceil(xs[k+1]-0.5)))
			if x0 >= x1 {
				continue
			}
			off := img.PixOffset(x0, y)
			for x := x0; x < x1; x++ {
				img.Pix[off] = c.R
				img.Pix[off+1] = c.G
				img.Pix[off+2] = c.B
				img.Pix[off+3] = 255
				off += 4
			}
		}
	}
}

func drawThickLine(img *image.RGBA, clip image.Rectangle, x0, y0, x1, y1, width float64, c color.RGBA) {
	r := math.Max(0.5, width*0.5)
	minX := max(clip.Min.X, int(math.Floor(math.Min(x0, x1)-r-1)))
	maxX := min(clip.Max.X-1, int(math.Ceil(math.Max(x0, x1)+r+1)))
	minY := max(clip.Min.Y, int(math.Floor(math.Min(y0, y1)-r-1)))
	maxY := min(clip.Max.Y-1, int(math.Ceil(math.Max(y0, y1)+r+1)))
	if minX > maxX || minY > maxY {
		return
	}

	dx := x1 - x0
	dy := y1 - y0
	lenSq := dx*dx + dy*dy
	rSq := r * r
	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			var distSq float64
			if lenSq < 1e-9 {
				distSq = (px-x0)*(px-x0) + (py-y0)*(py-y0)
			} else {
				t := ((px-x0)*dx + (py-y0)*dy) / lenSq
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				cx := x0 + t*dx
				cy := y0 + t*dy
				distSq = (px-cx)*(px-cx) + (py-cy)*(py-cy)
			}
			if distSq <= rSq {
				blendPixel(img, x, y, c)
			}
		}
	}
}

func drawFilledCircle(img *image.RGBA, clip image.Rectangle, cx, cy, r float64, c color.RGBA) {
	minX := max(clip.Min.X, int(math.Floor(cx-r-1)))
	maxX := min(clip.Max.X-1, int(math.Ceil(cx+r+1)))
	minY := max(clip.Min.Y, int(math.Floor(cy-r-1)))
	maxY := min(clip.Max.Y-1, int(math.Ceil(cy+r+1)))
	rSq := r * r
	for y := minY; y <= maxY; y++ {
		dy := float64(y) + 0.5 - cy
		for x := minX; x <= maxX; x++ {
			dx := float64(x) + 0.5 - cx
			if dx*dx+dy*dy <= rSq {
				blendPixel(img, x, y, c)
			}
		}
	}
}

// Compact 5x7 ASCII bitmap font for crisp PNG labels and print furniture.
var font5x7 = map[rune][7]uint8{
	' ': {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
	'0': {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1': {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2': {0x0E, 0x11, 0x01, 0x02, 0x04, 0x08, 0x1F},
	'3': {0x1F, 0x02, 0x04, 0x02, 0x01, 0x11, 0x0E},
	'4': {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5': {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6': {0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E},
	'7': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8': {0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	'9': {0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	'A': {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B': {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C': {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D': {0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C},
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'G': {0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F},
	'H': {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'I': {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'J': {0x07, 0x02, 0x02, 0x02, 0x02, 0x12, 0x0C},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'M': {0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11},
	'N': {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O': {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P': {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'Q': {0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S': {0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E},
	'T': {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'V': {0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'W': {0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11},
	'X': {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'Y': {0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04},
	'Z': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F},
	'.': {0x00, 0x00, 0x00, 0x00, 0x00, 0x0C, 0x0C},
	',': {0x00, 0x00, 0x00, 0x00, 0x00, 0x04, 0x08},
	':': {0x00, 0x0C, 0x0C, 0x00, 0x0C, 0x0C, 0x00},
	'-': {0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00},
	'/': {0x01, 0x02, 0x02, 0x04, 0x08, 0x08, 0x10},
	'|': {0x04, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'=': {0x00, 0x00, 0x1F, 0x00, 0x1F, 0x00, 0x00},
	'(': {0x02, 0x04, 0x08, 0x08, 0x08, 0x04, 0x02},
	')': {0x08, 0x04, 0x02, 0x02, 0x02, 0x04, 0x08},
	'&': {0x0C, 0x12, 0x14, 0x08, 0x15, 0x12, 0x0D},
}

func drawBitmapText(img *image.RGBA, clip image.Rectangle, x, y, scale int, c color.RGBA, text string) {
	if scale < 1 {
		scale = 1
	}
	cx := x
	for _, r := range strings.ToUpper(text) {
		glyph, ok := font5x7[r]
		if !ok {
			glyph = font5x7[' ']
		}
		for row := range 7 {
			bits := glyph[row]
			for col := range 5 {
				if (bits & (1 << uint(4-col))) != 0 {
					px0 := cx + col*scale
					py0 := y + row*scale
					for dy := range scale {
						py := py0 + dy
						if py < clip.Min.Y || py >= clip.Max.Y {
							continue
						}
						for dx := range scale {
							px := px0 + dx
							if px < clip.Min.X || px >= clip.Max.X {
								continue
							}
							blendPixel(img, px, py, c)
						}
					}
				}
			}
		}
		cx += 6 * scale
	}
}
