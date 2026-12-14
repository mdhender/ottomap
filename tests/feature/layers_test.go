package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"app/handlers/layers"
	"app/pkg/document"
	"app/tests"
)

func TestCustomLayersCategoriesAndCompactAPI(t *testing.T) {
	client := tests.New(t)

	client.From("/").Post("/maps", url.Values{
		"name":              {"Layer Lab"},
		"cols":              {"64"},
		"rows":              {"64"},
		"orientation":       {"flat"},
		"apothem_meters":    {"5000"},
		"default_terrain":   {"0"},
		"default_elevation": {"100"},
	}).AssertRedirect("/maps/layer-lab")

	// Validation error on missing name.
	client.PostJSON("/api/maps/layer-lab/layers", map[string]any{
		"name":         "",
		"storage_type": "uint16",
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Create custom categorical layer.
	createResp := client.PostJSON("/api/maps/layer-lab/layers", map[string]any{
		"name":         "Political Control",
		"storage_type": "uint16",
		"categories": []map[string]any{
			{"code": 0, "domain": "any", "label": "Unclaimed", "color_hex": "#3f3f46"},
			{"code": 1, "domain": "any", "label": "Kingdom of Marajanda", "color_hex": "#2563eb"},
		},
	}).AssertStatus(http.StatusCreated)

	var created layers.LayerPayload
	if err := json.Unmarshal([]byte(createResp.Body), &created); err != nil {
		t.Fatalf("unmarshal layer: %v", err)
	}
	if created.Slug != "political_control" || len(created.Categories) != 2 {
		t.Fatalf("unexpected created layer: %+v", created)
	}

	// Add a new category.
	catResp := client.PostJSON(
		fmt.Sprintf("/api/maps/layer-lab/layers/%d/categories", created.ID),
		map[string]any{
			"domain":    "terrestrial",
			"label":     "Free Cities",
			"color_hex": "#f59e0b",
		},
	).AssertStatus(http.StatusCreated)

	var addedCat document.Category
	if err := json.Unmarshal([]byte(catResp.Body), &addedCat); err != nil {
		t.Fatalf("unmarshal category: %v", err)
	}
	if addedCat.Code != 2 || addedCat.Label != "Free Cities" {
		t.Fatalf("unexpected added category: %+v", addedCat)
	}

	// Update category.
	updCatResp := client.PatchJSON(
		fmt.Sprintf("/api/maps/layer-lab/layers/%d/categories/%d", created.ID, addedCat.Code),
		map[string]any{
			"domain":    "any",
			"label":     "League of Free Cities",
			"color_hex": "#eab308",
		},
	).AssertOK()
	var updatedCat document.Category
	if err := json.Unmarshal([]byte(updCatResp.Body), &updatedCat); err != nil {
		t.Fatalf("unmarshal updated category: %v", err)
	}
	if updatedCat.Label != "League of Free Cities" {
		t.Fatalf("unexpected updated category: %+v", updatedCat)
	}

	// Lock & rename layer.
	updLayerResp := client.PatchJSON(
		fmt.Sprintf("/api/maps/layer-lab/layers/%d", created.ID),
		map[string]any{
			"name":      "Realms",
			"is_locked": true,
		},
	).AssertOK()
	var updatedLayer document.Layer
	if err := json.Unmarshal([]byte(updLayerResp.Body), &updatedLayer); err != nil {
		t.Fatalf("unmarshal updated layer: %v", err)
	}
	if updatedLayer.Name != "Realms" || !updatedLayer.IsLocked {
		t.Fatalf("unexpected updated layer: %+v", updatedLayer)
	}

	// Delete category.
	client.DeleteJSON(
		fmt.Sprintf("/api/maps/layer-lab/layers/%d/categories/%d", created.ID, addedCat.Code),
	).AssertOK()

	// Compact .ottomap file.
	client.PostJSON("/api/maps/layer-lab/compact", map[string]any{}).AssertOK()

	// Delete custom layer.
	client.DeleteJSON(fmt.Sprintf("/api/maps/layer-lab/layers/%d", created.ID)).AssertOK()
	client.DeleteJSON(fmt.Sprintf("/api/maps/layer-lab/layers/%d", created.ID)).AssertStatus(http.StatusNotFound)
}
