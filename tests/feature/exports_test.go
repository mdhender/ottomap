package feature_test

import (
	"bytes"
	"encoding/json"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"app/pkg/export"
	"app/tests"
)

func TestMilestone7ExportPlanAndDownloads(t *testing.T) {
	client := tests.New(t)

	client.From("/").Post("/maps", url.Values{
		"name":              {"Print Test Atlas"},
		"cols":              {"16"},
		"rows":              {"12"},
		"orientation":       {"flat"},
		"apothem_meters":    {"5000"},
		"default_terrain":   {"0"},
		"default_elevation": {"100"},
	}).AssertRedirect("/maps/print-test-atlas")

	// 1. Export Plan endpoint for fixed 1-inch (25.4 mm) hexes on US Letter landscape.
	planResp := client.PostJSON("/api/maps/print-test-atlas/exports/plan", map[string]any{
		"format":      "pdf",
		"paper_size":  "letter",
		"orientation": "landscape",
		"scale_mode":  "fixed",
		"hex_size_mm": 25.4,
		"overlap_mm":  10,
	}).AssertOK()

	var plan export.Plan
	if err := json.Unmarshal([]byte(planResp.Body), &plan); err != nil {
		t.Fatalf("unmarshal plan: %v", err)
	}
	if plan.TotalPages < 2 {
		t.Fatalf("expected multipage tiling for 16x12 at 1-inch hexes, got %d pages", plan.TotalPages)
	}
	if plan.EffectiveHexMM < 25.39 || plan.EffectiveHexMM > 25.41 {
		t.Fatalf("EffectiveHexMM = %.4f, want 25.4", plan.EffectiveHexMM)
	}

	// 2. Vector PDF download.
	pdfResp := client.PostJSON("/api/maps/print-test-atlas/exports", map[string]any{
		"format":      "pdf",
		"paper_size":  "letter",
		"orientation": "landscape",
		"scale_mode":  "fixed",
		"hex_size_mm": 25.4,
		"overlap_mm":  10,
	}).AssertOK()
	if ct := pdfResp.Header.Get("Content-Type"); !strings.Contains(ct, "application/pdf") {
		t.Fatalf("PDF Content-Type = %q, want application/pdf", ct)
	}
	if !strings.HasPrefix(pdfResp.Body, "%PDF-1.4\n") {
		t.Fatalf("response body is not a valid PDF")
	}

	// 3. Vector SVG download.
	svgResp := client.PostJSON("/api/maps/print-test-atlas/exports", map[string]any{
		"format":      "svg",
		"paper_size":  "a4",
		"orientation": "landscape",
		"scale_mode":  "fit",
	}).AssertOK()
	if ct := svgResp.Header.Get("Content-Type"); !strings.Contains(ct, "image/svg+xml") {
		t.Fatalf("SVG Content-Type = %q, want image/svg+xml", ct)
	}
	if !strings.Contains(svgResp.Body, "<svg") || !strings.Contains(svgResp.Body, `width="297.000mm"`) {
		t.Fatalf("unexpected SVG body")
	}

	// 4. High-DPI PNG download.
	pngResp := client.PostJSON("/api/maps/print-test-atlas/exports", map[string]any{
		"format":      "png",
		"paper_size":  "letter",
		"orientation": "portrait",
		"scale_mode":  "fit",
		"dpi":         72,
	}).AssertOK()
	if ct := pngResp.Header.Get("Content-Type"); !strings.Contains(ct, "image/png") {
		t.Fatalf("PNG Content-Type = %q, want image/png", ct)
	}
	if _, err := png.Decode(bytes.NewReader([]byte(pngResp.Body))); err != nil {
		t.Fatalf("invalid PNG response: %v", err)
	}

	// 5. Game Data JSON download.
	jsonResp := client.PostJSON("/api/maps/print-test-atlas/exports", map[string]any{
		"format": "json",
	}).AssertOK()
	if !strings.Contains(jsonResp.Body, "Print Test Atlas") {
		t.Fatalf("JSON export missing map name")
	}

	// 6. Validation errors & 404 boundaries.
	client.PostJSON("/api/maps/print-test-atlas/exports", map[string]any{
		"format": "bmp",
	}).AssertStatus(http.StatusUnprocessableEntity)

	client.PostJSON("/api/maps/nonexistent-map/exports", map[string]any{
		"format": "pdf",
	}).AssertStatus(http.StatusNotFound)
}
