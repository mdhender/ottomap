package feature_test

import (
	"net/url"
	"testing"

	"app/tests"
)

func TestMapsIndexCreateShowAndDelete(t *testing.T) {
	client := tests.New(t)

	// Empty library initially.
	client.Get("/").AssertOK().AssertInertia("Maps/Index")

	// Validation rejects bad dimensions and missing name.
	client.From("/").Post("/maps", url.Values{
		"name":           {""},
		"cols":           {"2"},
		"rows":           {"2"},
		"orientation":    {"invalid"},
		"apothem_meters": {"0"},
	}).AssertRedirectBackWithErrors("name", "cols", "rows", "orientation", "apothem_meters")

	// Creating a map writes a .ottomap SQLite file and redirects to the editor.
	client.From("/").Post("/maps", url.Values{
		"name":              {"Kingdom of Marajanda"},
		"cols":              {"200"},
		"rows":              {"150"},
		"orientation":       {"flat"},
		"origin":            {"upper-left"},
		"apothem_meters":    {"5000"},
		"wrap_x":            {"false"},
		"wrap_y":            {"false"},
		"default_terrain":   {"0"},
		"default_elevation": {"100"},
	}).AssertRedirect("/maps/kingdom-of-marajanda")

	// Editor page loads map metadata, layers, and named views.
	client.Get("/maps/kingdom-of-marajanda").
		AssertOK().
		AssertInertia("Maps/Show").
		AssertProp("slug", "kingdom-of-marajanda")

	// Deleting removes the .ottomap file and redirects back to index.
	client.Delete("/maps/kingdom-of-marajanda").AssertRedirect("/")
	client.Get("/maps/kingdom-of-marajanda").AssertNotFound()
}
