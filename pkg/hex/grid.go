package hex

import (
	"errors"
	"fmt"

	"github.com/maloquacious/hexg"
)

// ChunkSize is the fixed width and height (in hexes) of every dense layer chunk.
const (
	ChunkSize = 64
	ChunkArea = ChunkSize * ChunkSize
)

// Type aliases re-exported from github.com/maloquacious/hexg so Ottomap packages
// share a single canonical hex/edge/vertex vocabulary.
type (
	Hex          = hexg.Hex
	Edge         = hexg.Edge
	Vertex       = hexg.Vertex
	OffsetCoord  = hexg.OffsetCoord
	Layout       = hexg.Layout
	LayoutOffset = hexg.LayoutOffset
	Point        = hexg.Point
	Cylinder     = hexg.Cylinder
)

// Re-exported constructors and parsers from hexg.
var (
	NewHex      = hexg.NewHex
	EdgeBetween = hexg.EdgeBetween
	ParseEdge   = hexg.ParseEdge
	ParseVertex = hexg.ParseVertex
)

type Orientation string

const (
	OrientationFlat   Orientation = "flat"
	OrientationPointy Orientation = "pointy"
)

type OffsetLayout string

const (
	OffsetOddQ  OffsetLayout = "odd-q"
	OffsetEvenQ OffsetLayout = "even-q"
	OffsetOddR  OffsetLayout = "odd-r"
	OffsetEvenR OffsetLayout = "even-r"
)

type Origin string

const (
	OriginUpperLeft Origin = "upper-left"
	OriginLowerLeft Origin = "lower-left"
)

func (o Orientation) Valid() bool {
	return o == OrientationFlat || o == OrientationPointy
}

func (l OffsetLayout) Valid() bool {
	switch l {
	case OffsetOddQ, OffsetEvenQ, OffsetOddR, OffsetEvenR:
		return true
	default:
		return false
	}
}

func (l OffsetLayout) Orientation() Orientation {
	switch l {
	case OffsetOddQ, OffsetEvenQ:
		return OrientationFlat
	default:
		return OrientationPointy
	}
}

func (l OffsetLayout) ToHexg() (hexg.LayoutOffset, error) {
	switch l {
	case OffsetOddQ:
		return hexg.OddQ, nil
	case OffsetEvenQ:
		return hexg.EvenQ, nil
	case OffsetOddR:
		return hexg.OddR, nil
	case OffsetEvenR:
		return hexg.EvenR, nil
	default:
		return 0, fmt.Errorf("invalid offset layout: %q", l)
	}
}

func (o Origin) Valid() bool {
	return o == OriginUpperLeft || o == OriginLowerLeft
}

// DefaultOffsetLayout returns the default offset layout for a given orientation.
func DefaultOffsetLayout(o Orientation) OffsetLayout {
	if o == OrientationPointy {
		return OffsetOddR
	}
	return OffsetOddQ
}

// ChunkCoord maps an offset coordinate (col, row) to its chunk index (cx, cy)
// and local row-major index within the 64x64 chunk.
func ChunkCoord(col, row int) (cx, cy, localIdx int) {
	cx = col / ChunkSize
	cy = row / ChunkSize
	localIdx = (row%ChunkSize)*ChunkSize + (col % ChunkSize)
	return cx, cy, localIdx
}

// ChunkCount returns the number of chunks along X and Y for a grid of cols x rows.
func ChunkCount(cols, rows int) (cxCount, cyCount int) {
	return (cols + ChunkSize - 1) / ChunkSize, (rows + ChunkSize - 1) / ChunkSize
}

// ChunkBounds returns the clamped [col0, col1) and [row0, row1) bounds for chunk (cx, cy).
func ChunkBounds(cx, cy, cols, rows int) (col0, row0, col1, row1 int) {
	col0 = cx * ChunkSize
	row0 = cy * ChunkSize
	col1 = min(col0+ChunkSize, cols)
	row1 = min(row0+ChunkSize, rows)
	return col0, row0, col1, row1
}

// GridConfig configures a bounded Ottomap hex grid.
type GridConfig struct {
	Cols         int
	Rows         int
	Orientation  Orientation
	OffsetLayout OffsetLayout
	WrapX        bool
	WrapY        bool
}

// Grid wraps a bounded rectangular hex map with optional wrapping topology.
type Grid struct {
	Cols         int
	Rows         int
	Orientation  Orientation
	OffsetLayout OffsetLayout
	WrapX        bool
	WrapY        bool
	Layout       hexg.Layout
	cylinder     *hexg.Cylinder
}

// NewGrid constructs and validates a bounded hex grid backed by hexg.
func NewGrid(cfg GridConfig) (*Grid, error) {
	if cfg.Cols <= 0 || cfg.Rows <= 0 {
		return nil, errors.New("grid dimensions must be positive")
	}
	if cfg.OffsetLayout == "" {
		cfg.OffsetLayout = DefaultOffsetLayout(cfg.Orientation)
	}
	if !cfg.OffsetLayout.Valid() {
		return nil, fmt.Errorf("invalid offset layout: %q", cfg.OffsetLayout)
	}
	if cfg.Orientation == "" {
		cfg.Orientation = cfg.OffsetLayout.Orientation()
	}
	if cfg.Orientation != cfg.OffsetLayout.Orientation() {
		return nil, fmt.Errorf("orientation %q does not match offset layout %q", cfg.Orientation, cfg.OffsetLayout)
	}

	lo, err := cfg.OffsetLayout.ToHexg()
	if err != nil {
		return nil, err
	}
	layout := hexg.NewLayout(lo, hexg.Point{X: 1, Y: 1}, hexg.Point{})

	g := &Grid{
		Cols:         cfg.Cols,
		Rows:         cfg.Rows,
		Orientation:  cfg.Orientation,
		OffsetLayout: cfg.OffsetLayout,
		WrapX:        cfg.WrapX,
		WrapY:        cfg.WrapY,
		Layout:       layout,
	}

	if cfg.WrapX && !cfg.WrapY {
		cyl, err := hexg.NewCylinder(layout, cfg.Cols, cfg.Rows)
		if err != nil {
			return nil, fmt.Errorf("cylindrical wrap: %w", err)
		}
		g.cylinder = &cyl
	}

	return g, nil
}

func (g *Grid) ContainsOffset(col, row int) bool {
	return col >= 0 && col < g.Cols && row >= 0 && row < g.Rows
}

func (g *Grid) OffsetToHex(col, row int) Hex {
	return g.Layout.OffsetToCube(OffsetCoord{Col: col, Row: row})
}

func (g *Grid) HexToOffset(h Hex) OffsetCoord {
	return g.Layout.CubeToOffset(h)
}

func (g *Grid) Contains(h Hex) bool {
	if g.cylinder != nil {
		return g.cylinder.Contains(h)
	}
	oc := g.HexToOffset(h)
	return g.ContainsOffset(oc.Col, oc.Row)
}

// Neighbor returns the neighbor of h in direction (0..5), respecting map bounds and wrapping.
func (g *Grid) Neighbor(h Hex, dir int) (Hex, bool) {
	if g.cylinder != nil {
		return g.cylinder.Neighbor(h, dir)
	}
	n := h.Neighbor(dir)
	oc := g.HexToOffset(n)
	if g.WrapX {
		oc.Col = ((oc.Col % g.Cols) + g.Cols) % g.Cols
	}
	if g.WrapY {
		oc.Row = ((oc.Row % g.Rows) + g.Rows) % g.Rows
	}
	if !g.ContainsOffset(oc.Col, oc.Row) {
		return Hex{}, false
	}
	return g.OffsetToHex(oc.Col, oc.Row), true
}

// Neighbors returns all in-bounds neighbors of h in direction order 0..5.
func (g *Grid) Neighbors(h Hex) []Hex {
	if g.cylinder != nil {
		return g.cylinder.Neighbors(h)
	}
	out := make([]Hex, 0, 6)
	for dir := range 6 {
		if n, ok := g.Neighbor(h, dir); ok {
			out = append(out, n)
		}
	}
	return out
}

// Edge returns the canonical undirected edge in direction (0..5), normalized for cylindrical maps.
func (g *Grid) Edge(h Hex, dir int) Edge {
	if g.cylinder != nil {
		return g.cylinder.Edge(h, dir)
	}
	return h.Edge(dir)
}

// Vertex returns the canonical vertex at corner (0..5), normalized for cylindrical maps.
func (g *Grid) Vertex(h Hex, corner int) Vertex {
	if g.cylinder != nil {
		return g.cylinder.Vertex(h, corner)
	}
	return h.Vertex(corner)
}
