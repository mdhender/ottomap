package export

import (
	"fmt"

	"app/pkg/document"
)

// ContentType returns the MIME type for an export format.
func ContentType(f Format) string {
	switch f {
	case FormatPDF:
		return "application/pdf"
	case FormatSVG:
		return "image/svg+xml"
	case FormatPNG:
		return "image/png"
	case FormatJSON:
		return "application/json"
	default:
		return "application/octet-stream"
	}
}

// FileExtension returns the file extension (without leading dot) for an export format.
func FileExtension(f Format) string {
	switch f {
	case FormatPDF:
		return "pdf"
	case FormatSVG:
		return "svg"
	case FormatPNG:
		return "png"
	case FormatJSON:
		return "json"
	default:
		return "bin"
	}
}

// Export renders doc according to opts and returns the encoded bytes and computed Plan.
func Export(doc *document.Document, opts Options) ([]byte, Plan, error) {
	opts, err := NormalizeOptions(opts)
	if err != nil {
		return nil, Plan{}, err
	}

	if opts.Format == FormatJSON {
		plan, err := ComputePlan(doc.Meta(), opts)
		if err != nil {
			return nil, Plan{}, err
		}
		data, err := RenderJSON(doc)
		return data, plan, err
	}

	scene, err := BuildScene(doc, opts)
	if err != nil {
		return nil, Plan{}, err
	}

	tileIdx := resolveTileIndex(scene.Plan, opts.TileCol, opts.TileRow)

	switch opts.Format {
	case FormatPDF:
		data, err := RenderPDF(scene)
		return data, scene.Plan, err
	case FormatSVG:
		data, err := RenderSVG(scene, tileIdx)
		return data, scene.Plan, err
	case FormatPNG:
		data, err := RenderPNG(scene, tileIdx)
		return data, scene.Plan, err
	default:
		return nil, Plan{}, fmt.Errorf("unsupported export format %q", opts.Format)
	}
}

func resolveTileIndex(plan Plan, col, row *int) int {
	if col == nil && row == nil {
		return 0
	}
	tc, tr := 0, 0
	if col != nil {
		tc = max(0, min(plan.TileCols-1, *col))
	}
	if row != nil {
		tr = max(0, min(plan.TileRows-1, *row))
	}
	return tr*plan.TileCols + tc
}
