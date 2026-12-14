package hex

import "testing"

func TestChunkCoordAndBounds(t *testing.T) {
	cx, cy, idx := ChunkCoord(0, 0)
	if cx != 0 || cy != 0 || idx != 0 {
		t.Fatalf("ChunkCoord(0,0) = (%d,%d,%d), want (0,0,0)", cx, cy, idx)
	}

	cx, cy, idx = ChunkCoord(65, 130)
	if cx != 1 || cy != 2 || idx != (2*64+1) {
		t.Fatalf("ChunkCoord(65,130) = (%d,%d,%d), want (1,2,%d)", cx, cy, idx, 2*64+1)
	}

	cxc, cyc := ChunkCount(1000, 1000)
	if cxc != 16 || cyc != 16 {
		t.Fatalf("ChunkCount(1000,1000) = (%d,%d), want (16,16)", cxc, cyc)
	}

	c0, r0, c1, r1 := ChunkBounds(15, 15, 1000, 1000)
	if c0 != 960 || r0 != 960 || c1 != 1000 || r1 != 1000 {
		t.Fatalf("ChunkBounds(15,15,1000,1000) = (%d,%d,%d,%d), want (960,960,1000,1000)", c0, r0, c1, r1)
	}
}

func TestPlanarGridAndCanonicalEdges(t *testing.T) {
	g, err := NewGrid(GridConfig{
		Cols:        20,
		Rows:        15,
		Orientation: OrientationFlat,
	})
	if err != nil {
		t.Fatalf("NewGrid: %v", err)
	}

	center := g.OffsetToHex(10, 7)
	neighbors := g.Neighbors(center)
	if len(neighbors) != 6 {
		t.Fatalf("center neighbors = %d, want 6", len(neighbors))
	}

	// Adjacent hexes must share the exact same canonical edge.
	n0, ok := g.Neighbor(center, 0)
	if !ok {
		t.Fatal("expected neighbor in direction 0")
	}
	if g.Edge(center, 0) != g.Edge(n0, 3) {
		t.Fatalf("edges did not match across shared border: %v vs %v", g.Edge(center, 0), g.Edge(n0, 3))
	}

	// Corner hex (0,0) has fewer than 6 in-bounds neighbors.
	corner := g.OffsetToHex(0, 0)
	if n := len(g.Neighbors(corner)); n >= 6 {
		t.Fatalf("corner (0,0) neighbors = %d, want < 6", n)
	}
}

func TestCylindricalGridWrapping(t *testing.T) {
	g, err := NewGrid(GridConfig{
		Cols:         20,
		Rows:         10,
		Orientation:  OrientationFlat,
		OffsetLayout: OffsetOddQ,
		WrapX:        true,
	})
	if err != nil {
		t.Fatalf("NewGrid cylinder: %v", err)
	}

	west := g.OffsetToHex(0, 5)
	east := g.OffsetToHex(19, 5)

	foundEast := false
	for _, n := range g.Neighbors(west) {
		if n == east {
			foundEast = true
			break
		}
	}
	if !foundEast {
		t.Fatalf("expected east seam neighbor %v from west %v", east, west)
	}
}
