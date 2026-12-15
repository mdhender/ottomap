package export

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"math"
	"strings"

	"app/pkg/hex"
)

// RenderPDF renders all tiles in scene.Plan as a standards-compliant multipage vector PDF 1.4.
func RenderPDF(scene *Scene) ([]byte, error) {
	plan := scene.Plan
	pageWpt := plan.PageWidthMM * PtPerMM
	pageHpt := plan.PageHeightMM * PtPerMM

	var w pdfWriter
	w.init()

	// Reserve object IDs: 1 = Catalog, 2 = Pages, 3 = Helvetica, 4 = Helvetica-Bold.
	catalogID := w.allocObj()
	pagesID := w.allocObj()
	fontRegID := w.allocObj()
	fontBoldID := w.allocObj()

	pageIDs := make([]int, 0, len(plan.Tiles))
	for _, tile := range plan.Tiles {
		stream := renderPDFPageStream(scene, tile)

		var compressed bytes.Buffer
		zw, err := zlib.NewWriterLevel(&compressed, zlib.DefaultCompression)
		if err != nil {
			return nil, err
		}
		if _, err := zw.Write(stream); err != nil {
			return nil, err
		}
		if err := zw.Close(); err != nil {
			return nil, err
		}

		contentID := w.allocObj()
		w.setObj(contentID, fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", compressed.Len(), compressed.String()))

		pageID := w.allocObj()
		w.setObj(pageID, fmt.Sprintf(
			"<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %.3f %.3f] /Resources << /Font << /F1 %d 0 R /F2 %d 0 R >> >> /Contents %d 0 R >>",
			pagesID, pageWpt, pageHpt, fontRegID, fontBoldID, contentID,
		))
		pageIDs = append(pageIDs, pageID)
	}

	var kids strings.Builder
	for i, id := range pageIDs {
		if i > 0 {
			kids.WriteByte(' ')
		}
		fmt.Fprintf(&kids, "%d 0 R", id)
	}

	w.setObj(catalogID, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pagesID))
	w.setObj(pagesID, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), len(pageIDs)))
	w.setObj(fontRegID, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	w.setObj(fontBoldID, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")

	return w.finish(), nil
}

type pdfWriter struct {
	objs []string
}

func (w *pdfWriter) init() {
	w.objs = make([]string, 0, 16)
}

func (w *pdfWriter) allocObj() int {
	w.objs = append(w.objs, "")
	return len(w.objs)
}

func (w *pdfWriter) setObj(id int, body string) {
	w.objs[id-1] = body
}

func (w *pdfWriter) finish() []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")

	offsets := make([]int, len(w.objs)+1)
	for i, body := range w.objs {
		offsets[i+1] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}

	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(w.objs)+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(w.objs); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(w.objs)+1, xrefPos)
	return buf.Bytes()
}

func pdfEscape(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 4)
	for _, r := range s {
		if r > 126 || r < 32 {
			switch r {
			case '°':
				b.WriteString("\\260")
			case '×':
				b.WriteString("x")
			case '—', '–':
				b.WriteByte('-')
			default:
				b.WriteByte(' ')
			}
			continue
		}
		switch r {
		case '(', ')', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func renderPDFPageStream(scene *Scene, tile TilePlan) []byte {
	plan := scene.Plan
	meta := scene.Meta
	mr := plan.MapRect

	ptX := func(mmX float64) float64 { return mmX * PtPerMM }
	ptY := func(mmY float64) float64 { return (plan.PageHeightMM - mmY) * PtPerMM }
	wToX := func(wx float64) float64 { return ptX(mr.X + (wx-tile.WorldX0)*plan.MMPerWorldUnit) }
	wToY := func(wy float64) float64 { return ptY(mr.Y + (wy-tile.WorldY0)*plan.MMPerWorldUnit) }

	var sb strings.Builder
	sb.Grow(32 * 1024)

	setFill := func(c RGB) {
		fmt.Fprintf(&sb, "%.3f %.3f %.3f rg\n", float64(c.R)/255, float64(c.G)/255, float64(c.B)/255)
	}
	setStroke := func(c RGB) {
		fmt.Fprintf(&sb, "%.3f %.3f %.3f RG\n", float64(c.R)/255, float64(c.G)/255, float64(c.B)/255)
	}
	drawText := func(font string, sizePt float64, mmX, mmY float64, c RGB, text string) {
		setFill(c)
		fmt.Fprintf(&sb, "BT /%s %.2f Tf %.3f %.3f Td (%s) Tj ET\n", font, sizePt, ptX(mmX), ptY(mmY), pdfEscape(text))
	}

	// White page background.
	setFill(RGB{255, 255, 255})
	fmt.Fprintf(&sb, "0 0 %.3f %.3f re f\n", plan.PageWidthMM*PtPerMM, plan.PageHeightMM*PtPerMM)

	// Map viewport background + clip.
	sb.WriteString("q\n")
	clipX := ptX(mr.X)
	clipY := ptY(mr.Y + mr.H)
	clipW := mr.W * PtPerMM
	clipH := mr.H * PtPerMM
	fmt.Fprintf(&sb, "%.3f %.3f %.3f %.3f re W n\n", clipX, clipY, clipW, clipH)

	setFill(RGB{248, 250, 252})
	fmt.Fprintf(&sb, "%.3f %.3f %.3f %.3f re f\n", clipX, clipY, clipW, clipH)

	// 1. Hex fills + optional outlines.
	corners := FlatCorners
	if meta.Orientation == hex.OrientationPointy {
		corners = PointyCorners
	}
	col0, col1, row0, row1 := VisibleOffsetRange(tile.WorldX0, tile.WorldY0, tile.WorldX1, tile.WorldY1, meta.Cols, meta.Rows, meta.Orientation)

	// Only stroke hex outlines if hexes are large enough to be legible on paper.
	strokeOutlines := scene.Visibility.HexOutlines && plan.EffectiveHexMM >= 2.2
	outlineWidthPt := math.Max(0.2, math.Min(0.6, plan.EffectiveHexMM*0.025*PtPerMM))
	if strokeOutlines {
		setStroke(RGB{71, 85, 105})
		fmt.Fprintf(&sb, "%.3f w 1 j 1 J\n", outlineWidthPt)
	}

	for row := row0; row <= row1; row++ {
		for col := col0; col <= col1; col++ {
			center := OffsetToWorld(col, row, meta.OffsetLayout)
			c := scene.CompositeHexColor(col, row)
			setFill(c)
			for i := range 6 {
				x := wToX(center.X + corners[i][0])
				y := wToY(center.Y + corners[i][1])
				if i == 0 {
					fmt.Fprintf(&sb, "%.3f %.3f m ", x, y)
				} else {
					fmt.Fprintf(&sb, "%.3f %.3f l ", x, y)
				}
			}
			if strokeOutlines {
				sb.WriteString("h B\n")
			} else {
				sb.WriteString("h f\n")
			}
		}
	}

	scalePt := plan.MMPerWorldUnit * PtPerMM

	// 2. Rivers (canonical edges with kind == "river").
	if scene.Visibility.Rivers && len(scene.Edges) > 0 {
		sb.WriteString("1 J 1 j [] 0 d\n")
		for _, e := range scene.Edges {
			if e.Kind != "river" {
				continue
			}
			a, b := EdgeWorldEndpoints(e.Q, e.R, e.Dir, meta.OffsetLayout)
			if !segIntersectsWorld(a, b, tile) {
				continue
			}
			ax, ay := wToX(a.X), wToY(a.Y)
			bx, by := wToX(b.X), wToY(b.Y)
			lw := math.Max(0.8, scalePt*0.14*math.Max(0.5, e.Width))
			setStroke(RGB{12, 74, 110})
			fmt.Fprintf(&sb, "%.3f w %.3f %.3f m %.3f %.3f l S\n", lw+1.0, ax, ay, bx, by)
			setStroke(RGB{56, 189, 248})
			fmt.Fprintf(&sb, "%.3f w %.3f %.3f m %.3f %.3f l S\n", lw, ax, ay, bx, by)
		}
	}

	// 3. Roads / trade routes / trails.
	if scene.Visibility.Roads && len(scene.Paths) > 0 {
		sb.WriteString("1 J 1 j\n")
		for _, p := range scene.Paths {
			if len(p.Waypoints) < 2 {
				continue
			}
			var pathBuf strings.Builder
			for i, wp := range p.Waypoints {
				wpt := HexOffsetToWorld(wp.Q, wp.R, wp.OffsetX, wp.OffsetY, meta.OffsetLayout)
				x, y := wToX(wpt.X), wToY(wpt.Y)
				if i == 0 {
					fmt.Fprintf(&pathBuf, "%.3f %.3f m ", x, y)
				} else {
					fmt.Fprintf(&pathBuf, "%.3f %.3f l ", x, y)
				}
			}
			pathCmd := pathBuf.String()
			mult := 0.10
			if p.Feature.Kind == "trade_route" {
				mult = 0.13
			} else if p.Feature.Kind == "trail" {
				mult = 0.07
			}
			lw := math.Max(0.7, scalePt*mult)

			switch p.Feature.Kind {
			case "trail":
				fmt.Fprintf(&sb, "[%.2f %.2f] 0 d %.3f w ", math.Max(2, scalePt*0.2), math.Max(2, scalePt*0.18), lw)
				setStroke(RGB{120, 113, 108})
				sb.WriteString(pathCmd + "S\n[] 0 d\n")
			case "trade_route":
				fmt.Fprintf(&sb, "[%.2f %.2f] 0 d ", math.Max(4, scalePt*0.35), math.Max(2.5, scalePt*0.2))
				setStroke(RGB{24, 24, 27})
				fmt.Fprintf(&sb, "%.3f w %sS\n", lw+1.0, pathCmd)
				setStroke(RGB{217, 119, 6})
				fmt.Fprintf(&sb, "%.3f w %sS\n[] 0 d\n", lw, pathCmd)
			default:
				sb.WriteString("[] 0 d\n")
				setStroke(RGB{41, 37, 36})
				fmt.Fprintf(&sb, "%.3f w %sS\n", lw+1.0, pathCmd)
				setStroke(RGB{217, 119, 6})
				fmt.Fprintf(&sb, "%.3f w %sS\n", lw, pathCmd)
			}
		}
	}

	// 4. Borders / walls / cliffs.
	if scene.Visibility.Borders && len(scene.Edges) > 0 {
		sb.WriteString("1 J 1 j\n")
		for _, e := range scene.Edges {
			if e.Kind == "river" {
				continue
			}
			a, b := EdgeWorldEndpoints(e.Q, e.R, e.Dir, meta.OffsetLayout)
			if !segIntersectsWorld(a, b, tile) {
				continue
			}
			ax, ay := wToX(a.X), wToY(a.Y)
			bx, by := wToX(b.X), wToY(b.Y)
			lw := math.Max(0.8, scalePt*0.12*math.Max(0.5, e.Width))
			switch e.Kind {
			case "wall":
				sb.WriteString("[] 0 d\n")
				setStroke(RGB{24, 24, 27})
				fmt.Fprintf(&sb, "%.3f w %.3f %.3f m %.3f %.3f l S\n", lw+1.2, ax, ay, bx, by)
				setStroke(RGB{228, 228, 231})
				fmt.Fprintf(&sb, "%.3f w %.3f %.3f m %.3f %.3f l S\n", lw, ax, ay, bx, by)
			case "cliff":
				fmt.Fprintf(&sb, "[%.2f %.2f] 0 d ", math.Max(1.5, scalePt*0.12), math.Max(1.5, scalePt*0.10))
				setStroke(RGB{120, 53, 15})
				fmt.Fprintf(&sb, "%.3f w %.3f %.3f m %.3f %.3f l S\n[] 0 d\n", lw+0.6, ax, ay, bx, by)
			default:
				fmt.Fprintf(&sb, "[%.2f %.2f] 0 d ", math.Max(3.5, scalePt*0.28), math.Max(2.0, scalePt*0.16))
				setStroke(RGB{225, 29, 72})
				fmt.Fprintf(&sb, "%.3f w %.3f %.3f m %.3f %.3f l S\n[] 0 d\n", lw, ax, ay, bx, by)
			}
		}
	}

	// 5. Canonical vertices.
	if scene.Visibility.Vertices && len(scene.Vertices) > 0 {
		rPt := math.Max(1.8, math.Min(4.5, scalePt*0.16))
		for _, v := range scene.Vertices {
			pos := VertexWorldPosition(v.Q, v.R, v.Corner, meta.OffsetLayout)
			if pos.X < tile.WorldX0-1 || pos.X > tile.WorldX1+1 || pos.Y < tile.WorldY0-1 || pos.Y > tile.WorldY1+1 {
				continue
			}
			fill := RGB{245, 158, 11}
			if v.Kind == "junction" {
				fill = RGB{56, 189, 248}
			} else if v.Kind == "outlet" {
				fill = RGB{45, 212, 191}
			}
			pdfDrawCircle(&sb, wToX(pos.X), wToY(pos.Y), rPt, fill, RGB{9, 9, 11}, 0.7)
		}
	}

	// 6. Settlements / Points.
	if scene.Visibility.Settlements && len(scene.Points) > 0 {
		for _, pt := range scene.Points {
			wpt := HexOffsetToWorld(pt.Q, pt.R, pt.OffsetX, pt.OffsetY, meta.OffsetLayout)
			if wpt.X < tile.WorldX0-2 || wpt.X > tile.WorldX1+2 || wpt.Y < tile.WorldY0-2 || wpt.Y > tile.WorldY1+2 {
				continue
			}
			cx, cy := wToX(wpt.X), wToY(wpt.Y)
			symSlug := ""
			symScale := 1.0
			if pt.SymbolID != nil {
				if sym, ok := scene.SymbolsByID[*pt.SymbolID]; ok {
					symSlug = sym.Slug
					symScale = sym.DefaultScale
				}
			}
			rPt := math.Max(2.4, math.Min(12.0, scalePt*0.36*symScale))
			pdfDrawSymbolMarker(&sb, cx, cy, rPt, symSlug)
		}
	}

	// 7. Labels.
	if scene.Visibility.Labels && len(scene.Points) > 0 {
		fontPt := math.Max(6.0, math.Min(10.0, scalePt*0.30))
		for _, pt := range scene.Points {
			if strings.TrimSpace(pt.Name) == "" {
				continue
			}
			wpt := HexOffsetToWorld(pt.Q, pt.R, pt.OffsetX, pt.OffsetY, meta.OffsetLayout)
			if wpt.X < tile.WorldX0-2 || wpt.X > tile.WorldX1+2 || wpt.Y < tile.WorldY0-2 || wpt.Y > tile.WorldY1+2 {
				continue
			}
			cx, cy := wToX(wpt.X), wToY(wpt.Y)
			estW := float64(len(pt.Name)) * fontPt * 0.52
			lx := cx - estW/2
			ly := cy - math.Max(4.0, scalePt*0.46) - fontPt*0.75

			// Light halo box for legibility over dark terrain.
			setFill(RGB{255, 255, 255})
			fmt.Fprintf(&sb, "%.3f %.3f %.3f %.3f re f\n", lx-1.5, ly-1.5, estW+3.0, fontPt+2.5)
			setFill(RGB{15, 23, 42})
			fmt.Fprintf(&sb, "BT /F2 %.2f Tf %.3f %.3f Td (%s) Tj ET\n", fontPt, lx, ly, pdfEscape(pt.Name))
		}
	}

	sb.WriteString("Q\n") // End map clip.

	// Map frame border.
	setStroke(RGB{30, 41, 59})
	fmt.Fprintf(&sb, "0.75 w [] 0 d %.3f %.3f %.3f %.3f re S\n", clipX, clipY, clipW, clipH)

	// Registration / crop marks around MapRect + overlap guides for tiled prints.
	if plan.ShowCropMarks {
		pdfDrawCropMarks(&sb, plan, tile, ptX, ptY)
	}

	// Title block.
	if plan.ShowTitle && plan.TitleRect.H > 0 {
		tr := plan.TitleRect
		drawText("F2", 13.0, tr.X, tr.Y+4.8, RGB{15, 23, 42}, meta.Name)

		hexKm := (meta.ApothemMeters * 2.0) / 1000.0
		subtitle := fmt.Sprintf("View: %s  |  %dx%d %s hexes  |  1 hex = %.1f km (%.1f mm on page)",
			scene.ViewName, meta.Cols, meta.Rows, meta.Orientation, hexKm, plan.EffectiveHexMM)
		drawText("F1", 7.5, tr.X, tr.Y+9.6, RGB{71, 85, 105}, subtitle)

		if plan.ShowTileLabels && plan.TotalPages > 1 {
			labelWmm := float64(len(tile.Label)) * 7.5 * 0.52 / PtPerMM
			drawText("F2", 7.5, tr.X+tr.W-labelWmm, tr.Y+4.8, RGB{51, 65, 85}, tile.Label)
		}
	}

	// Footer: Scale bar, Legend, Tile index label.
	if plan.FooterRect.H > 0 {
		fr := plan.FooterRect
		cursorX := fr.X

		if plan.ShowScaleBar && scene.ScaleBarSpec.LengthMM > 0 {
			bar := scene.ScaleBarSpec
			barY := fr.Y + 3.5
			barH := 2.4
			segW := bar.LengthMM / float64(bar.Segments)
			setStroke(RGB{15, 23, 42})
			sb.WriteString("0.6 w [] 0 d\n")
			for i := range bar.Segments {
				if i%2 == 0 {
					setFill(RGB{15, 23, 42})
				} else {
					setFill(RGB{255, 255, 255})
				}
				fmt.Fprintf(&sb, "%.3f %.3f %.3f %.3f re B\n",
					ptX(cursorX+float64(i)*segW), ptY(barY+barH), segW*PtPerMM, barH*PtPerMM)
			}
			drawText("F1", 6.8, cursorX, barY+barH+3.2, RGB{30, 41, 59}, "0")
			drawText("F2", 6.8, cursorX+bar.LengthMM-float64(len(bar.Label))*1.1, barY+barH+3.2, RGB{30, 41, 59}, bar.Label)
			drawText("F1", 6.0, cursorX, barY-1.0, RGB{100, 116, 139}, "SCALE")
			cursorX += bar.LengthMM + 10.0
		}

		if plan.ShowLegend && len(scene.LegendItems) > 0 {
			drawText("F1", 6.0, cursorX, fr.Y+2.5, RGB{100, 116, 139}, "LEGEND")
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
				setFill(item.Color)
				setStroke(RGB{71, 85, 105})
				fmt.Fprintf(&sb, "0.4 w %.3f %.3f %.3f %.3f re B\n", ptX(ix), ptY(iy+3.2), 4.0*PtPerMM, 3.2*PtPerMM)
				drawText("F1", 6.8, ix+5.2, iy+2.5, RGB{30, 41, 59}, truncateLabel(item.Label, 18))
			}
		} else if plan.ShowTileLabels {
			drawText("F1", 7.0, cursorX, fr.Y+6.0, RGB{71, 85, 105}, tile.Label)
		}
	}

	return []byte(sb.String())
}

func pdfDrawCropMarks(sb *strings.Builder, plan Plan, tile TilePlan, ptX, ptY func(float64) float64) {
	mr := plan.MapRect
	markLen := math.Min(5.0, plan.MarginMM*0.45)
	gap := 1.2
	if markLen < 1.5 {
		return
	}

	sb.WriteString("0.200 0.250 0.330 RG 0.45 w [] 0 d\n")
	line := func(x0, y0, x1, y1 float64) {
		fmt.Fprintf(sb, "%.3f %.3f m %.3f %.3f l S\n", ptX(x0), ptY(y0), ptX(x1), ptY(y1))
	}

	// 4 outer corner crop marks.
	// Top-left
	line(mr.X-gap-markLen, mr.Y, mr.X-gap, mr.Y)
	line(mr.X, mr.Y-gap-markLen, mr.X, mr.Y-gap)
	// Top-right
	line(mr.X+mr.W+gap, mr.Y, mr.X+mr.W+gap+markLen, mr.Y)
	line(mr.X+mr.W, mr.Y-gap-markLen, mr.X+mr.W, mr.Y-gap)
	// Bottom-left
	line(mr.X-gap-markLen, mr.Y+mr.H, mr.X-gap, mr.Y+mr.H)
	line(mr.X, mr.Y+mr.H+gap, mr.X, mr.Y+mr.H+gap+markLen)
	// Bottom-right
	line(mr.X+mr.W+gap, mr.Y+mr.H, mr.X+mr.W+gap+markLen, mr.Y+mr.H)
	line(mr.X+mr.W, mr.Y+mr.H+gap, mr.X+mr.W, mr.Y+mr.H+gap+markLen)

	// Overlap alignment ticks along shared tile seams.
	if plan.OverlapMM > 0 {
		ov := plan.OverlapMM
		tick := math.Min(3.5, markLen)
		if tile.HasLeft {
			line(mr.X+ov, mr.Y-gap-tick, mr.X+ov, mr.Y-gap)
			line(mr.X+ov, mr.Y+mr.H+gap, mr.X+ov, mr.Y+mr.H+gap+tick)
		}
		if tile.HasRight {
			line(mr.X+mr.W-ov, mr.Y-gap-tick, mr.X+mr.W-ov, mr.Y-gap)
			line(mr.X+mr.W-ov, mr.Y+mr.H+gap, mr.X+mr.W-ov, mr.Y+mr.H+gap+tick)
		}
		if tile.HasTop {
			line(mr.X-gap-tick, mr.Y+ov, mr.X-gap, mr.Y+ov)
			line(mr.X+mr.W+gap, mr.Y+ov, mr.X+mr.W+gap+tick, mr.Y+ov)
		}
		if tile.HasBot {
			line(mr.X-gap-tick, mr.Y+mr.H-ov, mr.X-gap, mr.Y+mr.H-ov)
			line(mr.X+mr.W+gap, mr.Y+mr.H-ov, mr.X+mr.W+gap+tick, mr.Y+mr.H-ov)
		}
	}
}

func pdfDrawCircle(sb *strings.Builder, cx, cy, r float64, fill, stroke RGB, lw float64) {
	k := r * 0.5522847498
	fmt.Fprintf(sb, "%.3f %.3f %.3f rg %.3f %.3f %.3f RG %.3f w\n",
		float64(fill.R)/255, float64(fill.G)/255, float64(fill.B)/255,
		float64(stroke.R)/255, float64(stroke.G)/255, float64(stroke.B)/255, lw)
	fmt.Fprintf(sb, "%.3f %.3f m %.3f %.3f %.3f %.3f %.3f %.3f c %.3f %.3f %.3f %.3f %.3f %.3f c %.3f %.3f %.3f %.3f %.3f %.3f c %.3f %.3f %.3f %.3f %.3f %.3f c h B\n",
		cx+r, cy,
		cx+r, cy+k, cx+k, cy+r, cx, cy+r,
		cx-k, cy+r, cx-r, cy+k, cx-r, cy,
		cx-r, cy-k, cx-k, cy-r, cx, cy-r,
		cx+k, cy-r, cx+r, cy-k, cx+r, cy,
	)
}

func pdfDrawSymbolMarker(sb *strings.Builder, cx, cy, r float64, slug string) {
	switch slug {
	case "capital":
		pdfDrawCircle(sb, cx, cy, r, RGB{245, 158, 11}, RGB{24, 24, 27}, 1.0)
		pdfDrawCircle(sb, cx, cy, r*0.42, RGB{24, 24, 27}, RGB{24, 24, 27}, 0.5)
	case "city":
		pdfDrawCircle(sb, cx, cy, r*0.9, RGB{254, 243, 199}, RGB{24, 24, 27}, 1.0)
		pdfDrawCircle(sb, cx, cy, r*0.38, RGB{24, 24, 27}, RGB{24, 24, 27}, 0.5)
	case "port":
		pdfDrawCircle(sb, cx, cy, r*0.9, RGB{14, 165, 233}, RGB{24, 24, 27}, 0.9)
	case "peak", "temple", "cave":
		fill := RGB{161, 161, 170}
		if slug == "temple" {
			fill = RGB{253, 230, 138}
		} else if slug == "cave" {
			fill = RGB{113, 113, 122}
		}
		fmt.Fprintf(sb, "%.3f %.3f %.3f rg 0.094 0.094 0.106 RG 0.9 w\n",
			float64(fill.R)/255, float64(fill.G)/255, float64(fill.B)/255)
		fmt.Fprintf(sb, "%.3f %.3f m %.3f %.3f l %.3f %.3f l h B\n",
			cx, cy+r, cx+r, cy-r*0.8, cx-r, cy-r*0.8)
	case "castle", "tower":
		fmt.Fprintf(sb, "0.894 0.894 0.906 rg 0.094 0.094 0.106 RG 0.9 w %.3f %.3f %.3f %.3f re B\n",
			cx-r*0.8, cy-r*0.8, r*1.6, r*1.6)
	default:
		pdfDrawCircle(sb, cx, cy, r*0.75, RGB{254, 243, 199}, RGB{24, 24, 27}, 0.9)
	}
}

func segIntersectsWorld(a, b WorldPoint, tile TilePlan) bool {
	pad := 2.0
	if math.Max(a.X, b.X) < tile.WorldX0-pad || math.Min(a.X, b.X) > tile.WorldX1+pad {
		return false
	}
	if math.Max(a.Y, b.Y) < tile.WorldY0-pad || math.Min(a.Y, b.Y) > tile.WorldY1+pad {
		return false
	}
	return true
}

func truncateLabel(s string, maxChars int) string {
	if len(s) <= maxChars {
		return s
	}
	if maxChars <= 3 {
		return s[:maxChars]
	}
	return s[:maxChars-1] + "…"
}
