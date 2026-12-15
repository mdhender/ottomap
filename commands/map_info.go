package commands

import (
	"context"
	"fmt"
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/pkg/document"
)

// MapInfo prints metadata, layers, views, and feature counts for an .ottomap document.
type MapInfo struct{}

func (*MapInfo) Name() string        { return "map:info" }
func (*MapInfo) Aliases() []string   { return []string{"info"} }
func (*MapInfo) Description() string { return "Inspect metadata, layers, views, and features of an .ottomap file" }

func (*MapInfo) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "file", Description: "Path to the .ottomap SQLite document", Required: true},
	}
}

func (*MapInfo) Run(ctx context.Context, c *console.Console) error {
	if len(c.Args) == 0 {
		return fmt.Errorf("missing required .ottomap file path")
	}
	path := c.Args[0]

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat map: %w", err)
	}

	doc, err := document.Open(path)
	if err != nil {
		return fmt.Errorf("open map: %w", err)
	}
	defer doc.Close()

	meta := doc.Meta()
	layers, err := doc.Layers()
	if err != nil {
		return fmt.Errorf("load layers: %w", err)
	}
	views, err := doc.Views()
	if err != nil {
		return fmt.Errorf("load views: %w", err)
	}
	edges, err := doc.Edges()
	if err != nil {
		return fmt.Errorf("load edges: %w", err)
	}
	vertices, err := doc.Vertices()
	if err != nil {
		return fmt.Errorf("load vertices: %w", err)
	}
	points, err := doc.Points()
	if err != nil {
		return fmt.Errorf("load points: %w", err)
	}
	paths, err := doc.Paths()
	if err != nil {
		return fmt.Errorf("load paths: %w", err)
	}

	layerNames := make([]string, 0, len(layers))
	for _, l := range layers {
		layerNames = append(layerNames, l.Slug)
	}

	viewNames := make([]string, 0, len(views))
	for _, v := range views {
		viewNames = append(viewNames, v.Slug)
	}

	wrap := "none"
	switch {
	case meta.WrapX && meta.WrapY:
		wrap = "horizontal + vertical"
	case meta.WrapX:
		wrap = "horizontal"
	case meta.WrapY:
		wrap = "vertical"
	}

	c.Table([]string{"Field", "Value"}, [][]string{
		{"Name", meta.Name},
		{"File", path},
		{"File Size", fmt.Sprintf("%d bytes", info.Size())},
		{"Dimensions", fmt.Sprintf("%d x %d (%d hexes)", meta.Cols, meta.Rows, meta.Cols*meta.Rows)},
		{"Orientation", fmt.Sprintf("%s (%s, %s)", meta.Orientation, meta.OffsetLayout, meta.Origin)},
		{"Scale", fmt.Sprintf("%.2f km / hex (apothem %.1f m)", (meta.ApothemMeters*2)/1000, meta.ApothemMeters)},
		{"Wrapping", wrap},
		{"Layers", fmt.Sprintf("%d (%s)", len(layers), strings.Join(layerNames, ", "))},
		{"Views", fmt.Sprintf("%d (%s)", len(views), strings.Join(viewNames, ", "))},
		{"Features", fmt.Sprintf("%d edges, %d vertices, %d points, %d paths", len(edges), len(vertices), len(points), len(paths))},
		{"Updated", meta.UpdatedAt},
	})

	return nil
}
