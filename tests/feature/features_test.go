package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"app/pkg/document"
	"app/tests"
)

func TestMilestone6ViewsAndFeaturesAPI(t *testing.T) {
	client := tests.New(t)

	client.From("/").Post("/maps", url.Values{
		"name":              {"Marajanda Atlas"},
		"cols":              {"40"},
		"rows":              {"30"},
		"orientation":       {"flat"},
		"apothem_meters":    {"5000"},
		"default_terrain":   {"0"},
		"default_elevation": {"100"},
	}).AssertRedirect("/maps/marajanda-atlas")

	// Show page includes symbols, edges, vertices, points, paths, and views props.
	client.Get("/maps/marajanda-atlas").
		AssertOK().
		AssertInertia("Maps/Show").
		AssertProp("slug", "marajanda-atlas")

	// Built-in SVG symbols are seeded.
	symListResp := client.GetJSON("/api/maps/marajanda-atlas/symbols").AssertOK()
	var symbols []document.Symbol
	if err := json.Unmarshal([]byte(symListResp.Body), &symbols); err != nil {
		t.Fatalf("unmarshal symbols: %v", err)
	}
	if len(symbols) < 10 {
		t.Fatalf("expected seeded SVG symbols, got %d", len(symbols))
	}

	// Create custom SVG symbol.
	customSymResp := client.PostJSON("/api/maps/marajanda-atlas/symbols", map[string]any{
		"name":        "Obelisk",
		"category":    "landmark",
		"svg_content": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><polygon points="16,4 21,28 11,28" fill="#a855f7"/></svg>`,
	}).AssertStatus(http.StatusCreated)
	var customSym document.Symbol
	if err := json.Unmarshal([]byte(customSymResp.Body), &customSym); err != nil {
		t.Fatalf("unmarshal custom symbol: %v", err)
	}

	// Canonical edge deduplication: (5, 5, dir=0) and neighbor (6, 5, dir=3) share ONE river edge.
	e1Resp := client.PostJSON("/api/maps/marajanda-atlas/edges", map[string]any{
		"q":     5,
		"r":     5,
		"dir":   0,
		"kind":  "river",
		"name":  "Bluewater",
		"width": 2.0,
	}).AssertStatus(http.StatusCreated)
	var e1 document.Edge
	if err := json.Unmarshal([]byte(e1Resp.Body), &e1); err != nil {
		t.Fatalf("unmarshal edge 1: %v", err)
	}

	e2Resp := client.PostJSON("/api/maps/marajanda-atlas/edges", map[string]any{
		"q":     6,
		"r":     5,
		"dir":   3,
		"kind":  "river",
		"name":  "Bluewater River",
		"width": 2.5,
	}).AssertStatus(http.StatusCreated)
	var e2 document.Edge
	if err := json.Unmarshal([]byte(e2Resp.Body), &e2); err != nil {
		t.Fatalf("unmarshal edge 2: %v", err)
	}
	if e1.ID != e2.ID {
		t.Fatalf("adjacent hexes should share one canonical river edge, got IDs %d and %d", e1.ID, e2.ID)
	}

	// Canonical vertex upsert & delete.
	vResp := client.PostJSON("/api/maps/marajanda-atlas/vertices", map[string]any{
		"q":      5,
		"r":      5,
		"corner": 0,
		"kind":   "junction",
		"name":   "Confluence",
	}).AssertStatus(http.StatusCreated)
	var v document.Vertex
	if err := json.Unmarshal([]byte(vResp.Body), &v); err != nil {
		t.Fatalf("unmarshal vertex: %v", err)
	}
	if v.Corner < 0 || v.Corner > 1 {
		t.Fatalf("canonical vertex corner = %d, want 0..1", v.Corner)
	}

	// Point (settlement) CRUD with symbol reference.
	client.PostJSON("/api/maps/marajanda-atlas/points", map[string]any{
		"q": 5, "r": 5, "name": "",
	}).AssertStatus(http.StatusUnprocessableEntity)

	ptResp := client.PostJSON("/api/maps/marajanda-atlas/points", map[string]any{
		"q":         5,
		"r":         5,
		"offset_x":  0.1,
		"offset_y":  -0.1,
		"kind":      "settlement",
		"name":      "Oakhaven",
		"symbol_id": customSym.ID,
	}).AssertStatus(http.StatusCreated)
	var pt document.PointFeature
	if err := json.Unmarshal([]byte(ptResp.Body), &pt); err != nil {
		t.Fatalf("unmarshal point: %v", err)
	}

	client.PatchJSON(fmt.Sprintf("/api/maps/marajanda-atlas/points/%d", pt.ID), map[string]any{
		"name":      "Port Oakhaven",
		"kind":      "settlement",
		"symbol_id": customSym.ID,
	}).AssertOK()

	// Path (road) CRUD.
	pathResp := client.PostJSON("/api/maps/marajanda-atlas/paths", map[string]any{
		"kind":           "road",
		"name":           "North Road",
		"waypoints_json": `[{"q":5,"r":5,"offset_x":0,"offset_y":0},{"q":6,"r":5,"offset_x":0,"offset_y":0}]`,
	}).AssertStatus(http.StatusCreated)
	var road document.PathFeature
	if err := json.Unmarshal([]byte(pathResp.Body), &road); err != nil {
		t.Fatalf("unmarshal path: %v", err)
	}

	// Named View create, update, and delete.
	viewResp := client.PostJSON("/api/maps/marajanda-atlas/views", map[string]any{
		"name":        "Campaign",
		"config_json": `{"visible":["terrain","rivers","roads","settlements","labels"],"opacity":{"terrain":80,"rivers":100}}`,
	}).AssertStatus(http.StatusCreated)
	var view document.View
	if err := json.Unmarshal([]byte(viewResp.Body), &view); err != nil {
		t.Fatalf("unmarshal view: %v", err)
	}

	client.PatchJSON(fmt.Sprintf("/api/maps/marajanda-atlas/views/%d", view.ID), map[string]any{
		"name":        "Campaign Handout",
		"config_json": `{"visible":["land_cover","rivers","settlements","labels"],"opacity":{"land_cover":95}}`,
	}).AssertOK()

	// Clean up deletes.
	client.DeleteJSON(fmt.Sprintf("/api/maps/marajanda-atlas/views/%d", view.ID)).AssertOK()
	client.DeleteJSON(fmt.Sprintf("/api/maps/marajanda-atlas/paths/%d", road.ID)).AssertOK()
	client.DeleteJSON(fmt.Sprintf("/api/maps/marajanda-atlas/points/%d", pt.ID)).AssertOK()
	client.DeleteJSON(fmt.Sprintf("/api/maps/marajanda-atlas/vertices/%d", v.ID)).AssertOK()
	client.DeleteJSON(fmt.Sprintf("/api/maps/marajanda-atlas/edges/%d", e1.ID)).AssertOK()
	client.DeleteJSON(fmt.Sprintf("/api/maps/marajanda-atlas/symbols/%d", customSym.ID)).AssertOK()
}
