package export

import (
	"fmt"
	"html"
	"math"
	"strings"

	"app/pkg/hex"
)

// RenderSVG renders the selected tile (default tile 0) as a physical-scale SVG 1.1 document in mm.
func RenderSVG(scene *Scene, tileIdx int) ([]byte, error) {
	plan := scene.Plan
	meta := scene.Meta
	if tileIdx < 0 || tileIdx >= len(plan.Tiles) {
		tileIdx = 0
	}
	tile := plan.Tiles[tileIdx]
	mr := plan.MapRect

	wToX := func(wx float64) float64 { return mr.X + (wx-tile.WorldX0)*plan.MMPerWorldUnit }
	wToY := func(wy float64) float64 { return mr.Y + (wy-tile.WorldY0)*plan.MMPerWorldUnit }

	var sb strings.Builder
	sb.Grow(64 * 1024)

	fmt.Fprintf(&sb, `<?xml version="1.0" encoding="UTF-8"?>`+"\n")
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" width="%.3fmm" height="%.3fmm" viewBox="0 0 %.3f %.3f">`+"\n",
		plan.PageWidthMM, plan.PageHeightMM, plan.PageWidthMM, plan.PageHeightMM)

	// Clip definition for the map viewport.
	fmt.Fprintf(&sb, `<defs><clipPath id="map-clip"><rect x="%.3f" y="%.3f" width="%.3f" height="%.3f"/></clipPath></defs>`+"\n",
		mr.X, mr.Y, mr.W, mr.H)

	// Page background.
	fmt.Fprintf(&sb, `<rect x="0" y="0" width="%.3f" height="%.3f" fill="#ffffff"/>`+"\n", plan.PageWidthMM, plan.PageHeightMM)

	// Clipped map group.
	sb.WriteString(`<g clip-path="url(#map-clip)">` + "\n")
	fmt.Fprintf(&sb, `<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f" fill="#f8fafc"/>`+"\n", mr.X, mr.Y, mr.W, mr.H)

	// 1. Hexes.
	corners := FlatCorners
	if meta.Orientation == hex.OrientationPointy {
		corners = PointyCorners
	}
	col0, col1, row0, row1 := VisibleOffsetRange(tile.WorldX0, tile.WorldY0, tile.WorldX1, tile.WorldY1, meta.Cols, meta.Rows, meta.Orientation)

	strokeOutlines := scene.Visibility.HexOutlines && plan.EffectiveHexMM >= 2.2
	outlineW := math.Max(0.08, math.Min(0.25, plan.EffectiveHexMM*0.02))
	if strokeOutlines {
		fmt.Fprintf(&sb, `<g id="hexes" stroke="#475569" stroke-width="%.3f" stroke-linejoin="round">`+"\n", outlineW)
	} else {
		sb.WriteString(`<g id="hexes" stroke="none">` + "\n")
	}

	for row := row0; row <= row1; row++ {
		for col := col0; col <= col1; col++ {
			center := OffsetToWorld(col, row, meta.OffsetLayout)
			c := scene.CompositeHexColor(col, row)
			sb.WriteString(`<polygon fill="`)
			sb.WriteString(c.Hex())
			sb.WriteString(`" points="`)
			for i := range 6 {
				if i > 0 {
					sb.WriteByte(' ')
				}
				fmt.Fprintf(&sb, "%.3f,%.3f", wToX(center.X+corners[i][0]), wToY(center.Y+corners[i][1]))
			}
			sb.WriteString(`"/>` + "\n")
		}
	}
	sb.WriteString("</g>\n")

	scaleMM := plan.MMPerWorldUnit

	// 2. Rivers.
	if scene.Visibility.Rivers && len(scene.Edges) > 0 {
		fmt.Fprintf(&sb, `<g id="rivers" fill="none" stroke-linecap="round" stroke-linejoin="round" opacity="%.2f">`+"\n", scene.Visibility.RiversOpacity)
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
			lw := math.Max(0.3, scaleMM*0.14*math.Max(0.5, e.Width))
			fmt.Fprintf(&sb, `<line x1="%.3f" y1="%.3f" x2="%.3f" y2="%.3f" stroke="#0c4a6e" stroke-width="%.3f"/>`+"\n", ax, ay, bx, by, lw+0.35)
			fmt.Fprintf(&sb, `<line x1="%.3f" y1="%.3f" x2="%.3f" y2="%.3f" stroke="#38bdf8" stroke-width="%.3f"/>`+"\n", ax, ay, bx, by, lw)
		}
		sb.WriteString("</g>\n")
	}

	// 3. Roads & paths.
	if scene.Visibility.Roads && len(scene.Paths) > 0 {
		fmt.Fprintf(&sb, `<g id="roads" fill="none" stroke-linecap="round" stroke-linejoin="round" opacity="%.2f">`+"\n", scene.Visibility.RoadsOpacity)
		for _, p := range scene.Paths {
			if len(p.Waypoints) < 2 {
				continue
			}
			var pts strings.Builder
			for i, wp := range p.Waypoints {
				wpt := HexOffsetToWorld(wp.Q, wp.R, wp.OffsetX, wp.OffsetY, meta.OffsetLayout)
				if i > 0 {
					pts.WriteByte(' ')
				}
				fmt.Fprintf(&pts, "%.3f,%.3f", wToX(wpt.X), wToY(wpt.Y))
			}
			mult := 0.10
			if p.Feature.Kind == "trade_route" {
				mult = 0.13
			} else if p.Feature.Kind == "trail" {
				mult = 0.07
			}
			lw := math.Max(0.25, scaleMM*mult)
			switch p.Feature.Kind {
			case "trail":
				fmt.Fprintf(&sb, `<polyline points="%s" stroke="#78716c" stroke-width="%.3f" stroke-dasharray="%.2f %.2f"/>`+"\n",
					pts.String(), lw, math.Max(0.8, scaleMM*0.2), math.Max(0.8, scaleMM*0.18))
			case "trade_route":
				dash := fmt.Sprintf("%.2f %.2f", math.Max(1.5, scaleMM*0.35), math.Max(1.0, scaleMM*0.2))
				fmt.Fprintf(&sb, `<polyline points="%s" stroke="#18181b" stroke-width="%.3f" stroke-dasharray="%s"/>`+"\n", pts.String(), lw+0.35, dash)
				fmt.Fprintf(&sb, `<polyline points="%s" stroke="#d97706" stroke-width="%.3f" stroke-dasharray="%s"/>`+"\n", pts.String(), lw, dash)
			default:
				fmt.Fprintf(&sb, `<polyline points="%s" stroke="#292524" stroke-width="%.3f"/>`+"\n", pts.String(), lw+0.35)
				fmt.Fprintf(&sb, `<polyline points="%s" stroke="#d97706" stroke-width="%.3f"/>`+"\n", pts.String(), lw)
			}
		}
		sb.WriteString("</g>\n")
	}

	// 4. Borders, walls, cliffs.
	if scene.Visibility.Borders && len(scene.Edges) > 0 {
		fmt.Fprintf(&sb, `<g id="borders" fill="none" stroke-linecap="round" opacity="%.2f">`+"\n", scene.Visibility.BordersOpacity)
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
			lw := math.Max(0.3, scaleMM*0.12*math.Max(0.5, e.Width))
			switch e.Kind {
			case "wall":
				fmt.Fprintf(&sb, `<line x1="%.3f" y1="%.3f" x2="%.3f" y2="%.3f" stroke="#18181b" stroke-width="%.3f"/>`+"\n", ax, ay, bx, by, lw+0.4)
				fmt.Fprintf(&sb, `<line x1="%.3f" y1="%.3f" x2="%.3f" y2="%.3f" stroke="#e4e4e7" stroke-width="%.3f"/>`+"\n", ax, ay, bx, by, lw)
			case "cliff":
				fmt.Fprintf(&sb, `<line x1="%.3f" y1="%.3f" x2="%.3f" y2="%.3f" stroke="#78350f" stroke-width="%.3f" stroke-dasharray="%.2f %.2f"/>`+"\n",
					ax, ay, bx, by, lw+0.2, math.Max(0.6, scaleMM*0.12), math.Max(0.5, scaleMM*0.10))
			default:
				fmt.Fprintf(&sb, `<line x1="%.3f" y1="%.3f" x2="%.3f" y2="%.3f" stroke="#e11d48" stroke-width="%.3f" stroke-dasharray="%.2f %.2f"/>`+"\n",
					ax, ay, bx, by, lw, math.Max(1.2, scaleMM*0.28), math.Max(0.8, scaleMM*0.16))
			}
		}
		sb.WriteString("</g>\n")
	}

	// 5. Vertices.
	if scene.Visibility.Vertices && len(scene.Vertices) > 0 {
		fmt.Fprintf(&sb, `<g id="vertices" opacity="%.2f">`+"\n", scene.Visibility.VerticesOpacity)
		rMM := math.Max(0.6, math.Min(1.6, scaleMM*0.16))
		for _, v := range scene.Vertices {
			pos := VertexWorldPosition(v.Q, v.R, v.Corner, meta.OffsetLayout)
			if pos.X < tile.WorldX0-1 || pos.X > tile.WorldX1+1 || pos.Y < tile.WorldY0-1 || pos.Y > tile.WorldY1+1 {
				continue
			}
			fill := "#f59e0b"
			if v.Kind == "junction" {
				fill = "#38bdf8"
			} else if v.Kind == "outlet" {
				fill = "#2dd4bf"
			}
			fmt.Fprintf(&sb, `<circle cx="%.3f" cy="%.3f" r="%.3f" fill="%s" stroke="#09090b" stroke-width="0.25"/>`+"\n",
				wToX(pos.X), wToY(pos.Y), rMM, fill)
		}
		sb.WriteString("</g>\n")
	}

	// 6. Settlements / Points (embedding native SVG symbols where available).
	if scene.Visibility.Settlements && len(scene.Points) > 0 {
		fmt.Fprintf(&sb, `<g id="settlements" opacity="%.2f">`+"\n", scene.Visibility.SettlementsOpacity)
		for _, pt := range scene.Points {
			wpt := HexOffsetToWorld(pt.Q, pt.R, pt.OffsetX, pt.OffsetY, meta.OffsetLayout)
			if wpt.X < tile.WorldX0-2 || wpt.X > tile.WorldX1+2 || wpt.Y < tile.WorldY0-2 || wpt.Y > tile.WorldY1+2 {
				continue
			}
			cx, cy := wToX(wpt.X), wToY(wpt.Y)
			if pt.SymbolID != nil {
				if sym, ok := scene.SymbolsByID[*pt.SymbolID]; ok && strings.Contains(sym.SVGContent, "<svg") {
					sz := math.Max(2.5, math.Min(12.0, scaleMM*0.90*sym.DefaultScale))
					x := cx - sz*sym.AnchorX
					y := cy - sz*sym.AnchorY
					// Inject x, y, width, height into the nested <svg ...> tag.
					nested := injectSVGAttrs(sym.SVGContent, fmt.Sprintf(`x="%.3f" y="%.3f" width="%.3f" height="%.3f"`, x, y, sz, sz))
					sb.WriteString(nested)
					sb.WriteByte('\n')
					continue
				}
			}
			rMM := math.Max(1.0, math.Min(3.5, scaleMM*0.26))
			fmt.Fprintf(&sb, `<circle cx="%.3f" cy="%.3f" r="%.3f" fill="#fef3c7" stroke="#18181b" stroke-width="0.35"/>`+"\n", cx, cy, rMM)
		}
		sb.WriteString("</g>\n")
	}

	// 7. Labels.
	if scene.Visibility.Labels && len(scene.Points) > 0 {
		fontMM := math.Max(2.0, math.Min(3.6, scaleMM*0.30))
		fmt.Fprintf(&sb, `<g id="labels" font-family="Helvetica, Arial, sans-serif" font-size="%.2f" font-weight="600" text-anchor="middle" opacity="%.2f">`+"\n",
			fontMM, scene.Visibility.LabelsOpacity)
		for _, pt := range scene.Points {
			if strings.TrimSpace(pt.Name) == "" {
				continue
			}
			wpt := HexOffsetToWorld(pt.Q, pt.R, pt.OffsetX, pt.OffsetY, meta.OffsetLayout)
			if wpt.X < tile.WorldX0-2 || wpt.X > tile.WorldX1+2 || wpt.Y < tile.WorldY0-2 || wpt.Y > tile.WorldY1+2 {
				continue
			}
			cx, cy := wToX(wpt.X), wToY(wpt.Y)+math.Max(1.8, scaleMM*0.48)+fontMM*0.8
			escaped := html.EscapeString(pt.Name)
			fmt.Fprintf(&sb, `<text x="%.3f" y="%.3f" fill="#ffffff" stroke="#ffffff" stroke-width="0.6" stroke-linejoin="round">%s</text>`+"\n", cx, cy, escaped)
			fmt.Fprintf(&sb, `<text x="%.3f" y="%.3f" fill="#0f172a">%s</text>`+"\n", cx, cy, escaped)
		}
		sb.WriteString("</g>\n")
	}

	sb.WriteString("</g>\n") // End map-clip group.

	// Map frame.
	fmt.Fprintf(&sb, `<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f" fill="none" stroke="#1e293b" stroke-width="0.3"/>`+"\n",
		mr.X, mr.Y, mr.W, mr.H)

	// Registration / crop marks.
	if plan.ShowCropMarks {
		svgDrawCropMarks(&sb, plan, tile)
	}

	// Title block.
	if plan.ShowTitle && plan.TitleRect.H > 0 {
		tr := plan.TitleRect
		hexKm := (meta.ApothemMeters * 2.0) / 1000.0
		subtitle := fmt.Sprintf("View: %s  |  %d×%d %s hexes  |  1 hex = %.1f km (%.1f mm on page)",
			scene.ViewName, meta.Cols, meta.Rows, meta.Orientation, hexKm, plan.EffectiveHexMM)
		fmt.Fprintf(&sb, `<g id="title-block" font-family="Helvetica, Arial, sans-serif">`+"\n")
		fmt.Fprintf(&sb, `<text x="%.3f" y="%.3f" font-size="4.6" font-weight="700" fill="#0f172a">%s</text>`+"\n",
			tr.X, tr.Y+4.8, html.EscapeString(meta.Name))
		fmt.Fprintf(&sb, `<text x="%.3f" y="%.3f" font-size="2.6" fill="#475569">%s</text>`+"\n",
			tr.X, tr.Y+9.6, html.EscapeString(subtitle))
		if plan.ShowTileLabels && plan.TotalPages > 1 {
			fmt.Fprintf(&sb, `<text x="%.3f" y="%.3f" font-size="2.6" font-weight="600" text-anchor="end" fill="#334155">%s</text>`+"\n",
				tr.X+tr.W, tr.Y+4.8, html.EscapeString(tile.Label))
		}
		sb.WriteString("</g>\n")
	}

	// Footer: scale bar & legend.
	if plan.FooterRect.H > 0 {
		fr := plan.FooterRect
		cursorX := fr.X
		sb.WriteString(`<g id="footer" font-family="Helvetica, Arial, sans-serif">` + "\n")

		if plan.ShowScaleBar && scene.ScaleBarSpec.LengthMM > 0 {
			bar := scene.ScaleBarSpec
			barY := fr.Y + 3.5
			barH := 2.4
			segW := bar.LengthMM / float64(bar.Segments)
			fmt.Fprintf(&sb, `<text x="%.3f" y="%.3f" font-size="2.1" fill="#64748b">SCALE</text>`+"\n", cursorX, barY-1.0)
			for i := range bar.Segments {
				fill := "#0f172a"
				if i%2 == 1 {
					fill = "#ffffff"
				}
				fmt.Fprintf(&sb, `<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f" fill="%s" stroke="#0f172a" stroke-width="0.22"/>`+"\n",
					cursorX+float64(i)*segW, barY, segW, barH, fill)
			}
			fmt.Fprintf(&sb, `<text x="%.3f" y="%.3f" font-size="2.4" fill="#1e293b">0</text>`+"\n", cursorX, barY+barH+3.0)
			fmt.Fprintf(&sb, `<text x="%.3f" y="%.3f" font-size="2.4" font-weight="600" text-anchor="end" fill="#1e293b">%s</text>`+"\n",
				cursorX+bar.LengthMM, barY+barH+3.0, html.EscapeString(bar.Label))
			cursorX += bar.LengthMM + 10.0
		}

		if plan.ShowLegend && len(scene.LegendItems) > 0 {
			fmt.Fprintf(&sb, `<text x="%.3f" y="%.3f" font-size="2.1" fill="#64748b">LEGEND</text>`+"\n", cursorX, fr.Y+2.5)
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
				fmt.Fprintf(&sb, `<rect x="%.3f" y="%.3f" width="4.0" height="3.2" fill="%s" stroke="#475569" stroke-width="0.18"/>`+"\n",
					ix, iy, item.Color.Hex())
				fmt.Fprintf(&sb, `<text x="%.3f" y="%.3f" font-size="2.4" fill="#1e293b">%s</text>`+"\n",
					ix+5.2, iy+2.5, html.EscapeString(truncateLabel(item.Label, 20)))
			}
		} else if plan.ShowTileLabels {
			fmt.Fprintf(&sb, `<text x="%.3f" y="%.3f" font-size="2.5" fill="#475569">%s</text>`+"\n",
				cursorX, fr.Y+6.0, html.EscapeString(tile.Label))
		}
		sb.WriteString("</g>\n")
	}

	sb.WriteString("</svg>\n")
	return []byte(sb.String()), nil
}

func svgDrawCropMarks(sb *strings.Builder, plan Plan, tile TilePlan) {
	mr := plan.MapRect
	markLen := math.Min(5.0, plan.MarginMM*0.45)
	gap := 1.2
	if markLen < 1.5 {
		return
	}
	sb.WriteString(`<g id="crop-marks" stroke="#334155" stroke-width="0.18">` + "\n")
	line := func(x0, y0, x1, y1 float64) {
		fmt.Fprintf(sb, `<line x1="%.3f" y1="%.3f" x2="%.3f" y2="%.3f"/>`+"\n", x0, y0, x1, y1)
	}
	line(mr.X-gap-markLen, mr.Y, mr.X-gap, mr.Y)
	line(mr.X, mr.Y-gap-markLen, mr.X, mr.Y-gap)
	line(mr.X+mr.W+gap, mr.Y, mr.X+mr.W+gap+markLen, mr.Y)
	line(mr.X+mr.W, mr.Y-gap-markLen, mr.X+mr.W, mr.Y-gap)
	line(mr.X-gap-markLen, mr.Y+mr.H, mr.X-gap, mr.Y+mr.H)
	line(mr.X, mr.Y+mr.H+gap, mr.X, mr.Y+mr.H+gap+markLen)
	line(mr.X+mr.W+gap, mr.Y+mr.H, mr.X+mr.W+gap+markLen, mr.Y+mr.H)
	line(mr.X+mr.W, mr.Y+mr.H+gap, mr.X+mr.W, mr.Y+mr.H+gap+markLen)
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
	sb.WriteString("</g>\n")
}

func injectSVGAttrs(svgContent, attrs string) string {
	idx := strings.Index(svgContent, "<svg")
	if idx < 0 {
		return svgContent
	}
	return svgContent[:idx+4] + " " + attrs + svgContent[idx+4:]
}
