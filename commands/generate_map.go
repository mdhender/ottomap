package commands

import (
	"context"
	"flag"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/pkg/climate"
	"app/pkg/document"
	"app/pkg/elevation"
	"app/pkg/hydrology"
)

// GenerateMap runs procedural elevation, hillshade, hydrology, and/or climate
// generation on an .ottomap document from the CLI while respecting locked hexes.
type GenerateMap struct {
	stage string
	seed  int64
}

func (*GenerateMap) Name() string      { return "map:generate" }
func (*GenerateMap) Aliases() []string { return []string{"generate"} }
func (*GenerateMap) Description() string {
	return "Run elevation, hillshade, hydrology, or climate generation on an .ottomap file"
}

func (*GenerateMap) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "file", Description: "Path to the .ottomap SQLite document", Required: true},
	}
}

func (g *GenerateMap) Flags(flags *flag.FlagSet) {
	flags.StringVar(&g.stage, "stage", "all", "Stage to run: all, elevation, hillshade, hydrology, climate")
	flags.Int64Var(&g.seed, "seed", 42, "Deterministic random seed for elevation noise")
}

func (g *GenerateMap) Run(ctx context.Context, c *console.Console) error {
	if len(c.Args) == 0 {
		return fmt.Errorf("missing required .ottomap file path")
	}
	path := c.Args[0]

	stage := strings.ToLower(strings.TrimSpace(g.stage))
	switch stage {
	case "all", "elevation", "hillshade", "hydrology", "climate":
	default:
		return fmt.Errorf("unknown stage %q (expected all, elevation, hillshade, hydrology, or climate)", g.stage)
	}

	doc, err := document.Open(path)
	if err != nil {
		return fmt.Errorf("open map: %w", err)
	}
	defer doc.Close()

	if stage == "all" || stage == "elevation" {
		opts, err := elevation.NormalizeGenerateOptions(elevation.GenerateOptions{
			Mode: elevation.ModeNoise,
			Seed: g.seed,
		})
		if err != nil {
			return fmt.Errorf("elevation options: %w", err)
		}
		res, err := elevation.Generate(doc, opts)
		if err != nil {
			return fmt.Errorf("generate elevation: %w", err)
		}
		c.Successf("Elevation: updated %d hexes (%d locked skipped)", res.UpdatedHexes, res.LockedSkippedHexes)
	}

	if stage == "hillshade" {
		res, err := elevation.Derive(doc, elevation.DeriveOptions{})
		if err != nil {
			return fmt.Errorf("derive hillshade: %w", err)
		}
		c.Successf("Hillshade: updated %d chunk(s)", len(res.ModifiedChunks))
	}

	if stage == "all" || stage == "hydrology" {
		res, err := hydrology.Compute(doc, hydrology.Options{})
		if err != nil {
			return fmt.Errorf("compute hydrology: %w", err)
		}
		c.Successf("Hydrology: %d basins, %d river edges, %d endorheic hexes", res.BasinCount, res.RiverEdgesWritten, res.EndorheicHexes)
	}

	if stage == "all" || stage == "climate" {
		res, err := climate.Compute(doc, climate.Options{})
		if err != nil {
			return fmt.Errorf("compute climate: %w", err)
		}
		c.Successf("Climate: %d hexes updated, %d biomes (%d locked skipped)", res.UpdatedHexes, res.DistinctBiomes, res.LockedSkippedHexes)
	}

	return nil
}
