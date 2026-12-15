package commands

import (
	"context"
	"flag"
	"fmt"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/pkg/document"
	"app/pkg/export"
)

// ExportMap renders an .ottomap file to PDF, SVG, PNG, or JSON from the CLI.
type ExportMap struct {
	format      string
	outPath     string
	viewSlug    string
	paper       string
	orientation string
	scaleMode   string
	hexSizeMM   float64
	marginMM    float64
	overlapMM   float64
	dpi         int
	showTitle   bool
	showScale   bool
	showLegend  bool
	showCrops   bool
	showLabels  bool
	showGrid    bool
}

func (*ExportMap) Name() string      { return "map:export" }
func (*ExportMap) Aliases() []string { return []string{"export-pdf"} }
func (*ExportMap) Description() string {
	return "Export an .ottomap file to vector PDF, SVG, high-DPI PNG, or JSON"
}

func (*ExportMap) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "file", Description: "Path to the .ottomap SQLite document", Required: true},
	}
}

func (e *ExportMap) Flags(flags *flag.FlagSet) {
	flags.StringVar(&e.format, "format", "pdf", "Output format: pdf, svg, png, json")
	flags.StringVar(&e.outPath, "out", "", "Output file path (defaults to <input>.<format>)")
	flags.StringVar(&e.viewSlug, "view", "", "Named view slug (defaults to document default view)")
	flags.StringVar(&e.paper, "paper", "letter", "Paper size: letter, legal, a4, a3")
	flags.StringVar(&e.orientation, "orientation", "landscape", "Page orientation: portrait, landscape")
	flags.StringVar(&e.scaleMode, "scale", "fit", "Scale mode: fit or fixed")
	flags.Float64Var(&e.hexSizeMM, "hex-mm", export.MMPerInch, "Flat-to-flat physical hex size in mm (25.4 = 1 inch)")
	flags.Float64Var(&e.marginMM, "margin-mm", 12.7, "Page margin in mm")
	flags.Float64Var(&e.overlapMM, "overlap-mm", 10.0, "Tile overlap in mm for multipage fixed-scale prints")
	flags.IntVar(&e.dpi, "dpi", 150, "Raster DPI for PNG output (36-600)")
	flags.BoolVar(&e.showTitle, "title", true, "Include title block")
	flags.BoolVar(&e.showScale, "scale-bar", true, "Include geographical scale bar")
	flags.BoolVar(&e.showLegend, "legend", true, "Include category legend")
	flags.BoolVar(&e.showCrops, "crop-marks", true, "Include registration / crop marks")
	flags.BoolVar(&e.showLabels, "tile-labels", true, "Include tile index labels on multipage prints")
	flags.BoolVar(&e.showGrid, "hex-outlines", true, "Render hex outlines")
}

func (e *ExportMap) Run(ctx context.Context, c *console.Console) error {
	if len(c.Args) == 0 {
		return fmt.Errorf("missing required .ottomap file path")
	}
	inPath := c.Args[0]

	doc, err := document.Open(inPath)
	if err != nil {
		return fmt.Errorf("open map: %w", err)
	}
	defer doc.Close()

	opts := export.Options{
		Format:          export.Format(e.format),
		ViewSlug:        e.viewSlug,
		PaperSize:       export.PaperSize(e.paper),
		Orientation:     export.PageOrientation(e.orientation),
		MarginMM:        e.marginMM,
		ScaleMode:       export.ScaleMode(e.scaleMode),
		HexSizeMM:       e.hexSizeMM,
		OverlapMM:       e.overlapMM,
		DPI:             e.dpi,
		ShowTitle:       export.BoolPtr(e.showTitle),
		ShowScaleBar:    export.BoolPtr(e.showScale),
		ShowLegend:      export.BoolPtr(e.showLegend),
		ShowCropMarks:   export.BoolPtr(e.showCrops),
		ShowTileLabels:  export.BoolPtr(e.showLabels),
		ShowHexOutlines: export.BoolPtr(e.showGrid),
	}

	data, plan, err := export.Export(doc, opts)
	if err != nil {
		return err
	}

	outPath := e.outPath
	if outPath == "" {
		outPath = fmt.Sprintf("%s.%s", inPath, export.FileExtension(opts.Format))
	}
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return fmt.Errorf("write output: %w", err)
	}

	c.Successf("Exported %s (%d bytes, %d page(s), %.2f mm/hex)", outPath, len(data), plan.TotalPages, plan.EffectiveHexMM)
	return nil
}
