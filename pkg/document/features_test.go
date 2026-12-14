package document

import (
	"path/filepath"
	"testing"

	"app/pkg/hex"
)

func TestCanonicalEdgesAndVertices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "features.ottomap")
	doc, err := Create(path, CreateOptions{
		Name:        "Hydrology Valley",
		Cols:        32,
		Rows:        32,
		Orientation: hex.OrientationFlat,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	defer doc.Close()

	// Adjacent hexes (5, 5) and its neighbor in direction 0 must share one canonical river edge.
	hA := doc.Grid().OffsetToHex(5, 5)
	hB, ok := doc.Grid().Neighbor(hA, 0)
	if !ok {
		t.Fatal("expected neighbor in direction 0")
	}

	e1, err := doc.UpsertEdge(Edge{
		Q:     hA.Q(),
		R:     hA.R(),
		Dir:   0,
		Kind:  "river",
		Name:  "Silverstream",
		Width: 2.0,
	})
	if err != nil {
		t.Fatalf("UpsertEdge A->B: %v", err)
	}

	// Upserting from the neighbor's opposite direction (3) must update the EXACT SAME canonical edge row.
	e2, err := doc.UpsertEdge(Edge{
		Q:     hB.Q(),
		R:     hB.R(),
		Dir:   3,
		Kind:  "river",
		Name:  "Great Silverstream",
		Width: 3.0,
	})
	if err != nil {
		t.Fatalf("UpsertEdge B->A: %v", err)
	}

	if e1.ID != e2.ID {
		t.Fatalf("expected adjacent hexes to share one canonical edge ID, got %d vs %d", e1.ID, e2.ID)
	}
	if e2.Dir < 0 || e2.Dir > 2 {
		t.Fatalf("canonical edge dir = %d, want 0..2", e2.Dir)
	}
	if e2.Name != "Great Silverstream" || e2.Width != 3.0 {
		t.Fatalf("unexpected updated edge: %+v", e2)
	}

	edges, err := doc.Edges()
	if err != nil {
		t.Fatalf("Edges: %v", err)
	}
	if len(edges) != 1 {
		t.Fatalf("expected 1 canonical edge, got %d", len(edges))
	}

	// Canonical vertices: a corner shared by hA, hA.Neighbor(0), and hA.Neighbor(1)
	// must deduplicate to a single canonical row with slot 0 or 1.
	v1, err := doc.UpsertVertex(Vertex{
		Q:      hA.Q(),
		R:      hA.R(),
		Corner: 0,
		Kind:   "junction",
		Name:   "Three Forks",
	}, true)
	if err != nil {
		t.Fatalf("UpsertVertex from hA: %v", err)
	}
	v2, err := doc.UpsertVertex(Vertex{
		Q:      hB.Q(),
		R:      hB.R(),
		Corner: 2,
		Kind:   "junction",
		Name:   "Three Forks Confluence",
	}, true)
	if err != nil {
		t.Fatalf("UpsertVertex from hB: %v", err)
	}
	if v1.ID != v2.ID {
		t.Fatalf("expected shared corner to resolve to one vertex ID, got %d vs %d", v1.ID, v2.ID)
	}
	if v2.Corner < 0 || v2.Corner > 1 {
		t.Fatalf("canonical vertex corner slot = %d, want 0..1", v2.Corner)
	}
}

func TestSymbolsPointsPathsAndViewsCRUD(t *testing.T) {
	path := filepath.Join(t.TempDir(), "world.ottomap")
	doc, err := Create(path, CreateOptions{
		Name: "Realm of Otto",
		Cols: 24,
		Rows: 24,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	defer doc.Close()

	symbols, err := doc.Symbols()
	if err != nil {
		t.Fatalf("Symbols: %v", err)
	}
	if len(symbols) < 10 {
		t.Fatalf("expected built-in SVG symbols, got %d", len(symbols))
	}

	customSym, err := doc.CreateSymbol(Symbol{
		Name:         "Dragon Lair",
		Category:     "landmark",
		SVGContent:   `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><circle cx="16" cy="16" r="10" fill="#dc2626"/></svg>`,
		DefaultScale: 1.2,
	})
	if err != nil {
		t.Fatalf("CreateSymbol: %v", err)
	}

	pt, err := doc.CreatePoint(PointFeature{
		Q:        4,
		R:        6,
		OffsetX:  0.15,
		OffsetY:  -0.2,
		Kind:     "settlement",
		Name:     "Highwatch",
		SymbolID: &customSym.ID,
	})
	if err != nil {
		t.Fatalf("CreatePoint: %v", err)
	}
	if pt.Name != "Highwatch" || pt.SymbolID == nil || *pt.SymbolID != customSym.ID {
		t.Fatalf("unexpected point: %+v", pt)
	}

	road, err := doc.CreatePath(PathFeature{
		Kind:          "road",
		Name:          "King's Highway",
		WaypointsJSON: `[{"q":4,"r":6,"offset_x":0,"offset_y":0},{"q":5,"r":6,"offset_x":0,"offset_y":0},{"q":6,"r":5,"offset_x":0,"offset_y":0}]`,
	})
	if err != nil {
		t.Fatalf("CreatePath: %v", err)
	}
	if road.Name != "King's Highway" {
		t.Fatalf("unexpected path: %+v", road)
	}

	view, err := doc.CreateView(CreateViewOptions{
		Name:       "Trade Routes",
		ConfigJSON: `{"visible":["terrain","roads","settlements","labels"],"opacity":{"terrain":70,"roads":100}}`,
	})
	if err != nil {
		t.Fatalf("CreateView: %v", err)
	}
	newName := "Imperial Trade"
	updatedView, err := doc.UpdateView(view.ID, UpdateViewOptions{Name: &newName})
	if err != nil {
		t.Fatalf("UpdateView: %v", err)
	}
	if updatedView.Name != "Imperial Trade" {
		t.Fatalf("unexpected updated view: %+v", updatedView)
	}
	if err := doc.DeleteView(view.ID); err != nil {
		t.Fatalf("DeleteView: %v", err)
	}
}
