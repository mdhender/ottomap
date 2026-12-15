package feature_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/webtest"

	"app/bootstrap"
	"app/pkg/document"
	"app/pkg/hex"
	"app/public"
	"app/services"
	"app/tests"
)

func createFixtureOttomap(t *testing.T, name string) (string, []byte) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.ottomap")
	doc, err := document.Create(path, document.CreateOptions{
		Name:          name,
		Cols:          12,
		Rows:          10,
		Orientation:   hex.OrientationFlat,
		OffsetLayout:  hex.OffsetOddQ,
		Origin:        hex.OriginUpperLeft,
		ApothemMeters: 5000,
	})
	if err != nil {
		t.Fatalf("create fixture map: %v", err)
	}
	snapPath := filepath.Join(dir, "snapshot.ottomap")
	if err := doc.ExportSnapshot(snapPath); err != nil {
		_ = doc.Close()
		t.Fatalf("export snapshot: %v", err)
	}
	if err := doc.Close(); err != nil {
		t.Fatalf("close fixture map: %v", err)
	}

	raw, err := os.ReadFile(snapPath)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	return snapPath, raw
}

func TestUploadValidOttomapFileAndDownloadSnapshot(t *testing.T) {
	client := tests.New(t)
	_, raw := createFixtureOttomap(t, "Emerald Isles")

	client.Upload("/map-imports", nil, webtest.File{
		Field:   "file",
		Name:    "emerald.ottomap",
		Content: raw,
	}).AssertRedirect("/maps/emerald-isles")

	dl := client.Get("/maps/emerald-isles/download").AssertOK()
	disp := dl.Header.Get("Content-Disposition")
	if !strings.Contains(disp, "attachment") || !strings.Contains(disp, "emerald-isles.ottomap") {
		t.Fatalf("unexpected Content-Disposition: %q", disp)
	}

	outPath := filepath.Join(t.TempDir(), "downloaded.ottomap")
	if err := os.WriteFile(outPath, []byte(dl.Body), 0o644); err != nil {
		t.Fatalf("write downloaded bytes: %v", err)
	}

	doc, err := document.Open(outPath)
	if err != nil {
		t.Fatalf("open downloaded ottomap: %v", err)
	}
	defer doc.Close()

	if doc.Meta().Name != "Emerald Isles" {
		t.Errorf("downloaded meta name = %q, want %q", doc.Meta().Name, "Emerald Isles")
	}
	if doc.Meta().Cols != 12 || doc.Meta().Rows != 10 {
		t.Errorf("downloaded dims = %dx%d, want 12x10", doc.Meta().Cols, doc.Meta().Rows)
	}
}

func TestUploadRejectsInvalidAndMissingOttomapFiles(t *testing.T) {
	client := tests.New(t)

	client.Upload("/map-imports", nil, webtest.File{
		Field:   "file",
		Name:    "not-a-map.ottomap",
		Content: []byte("plain text is not a sqlite ottomap"),
	}).AssertStatus(http.StatusUnprocessableEntity)

	client.Post("/map-imports", nil).AssertStatus(http.StatusUnprocessableEntity)

	entries, err := os.ReadDir(services.From(client.Context()).MapsDir)
	if err != nil {
		t.Fatalf("readdir maps dir: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("expected no files left in maps dir after failed uploads, found %d", len(entries))
	}
}

func TestDownloadMissingMapReturns404(t *testing.T) {
	client := tests.New(t)
	client.Get("/maps/does-not-exist/download").AssertNotFound()
}

func TestMapInfoAndGenerateCommands(t *testing.T) {
	client := tests.New(t)
	mapPath, _ := createFixtureOttomap(t, "CLI World")

	client.Command("info " + mapPath).
		AssertSuccessful().
		AssertOutputContains("CLI World").
		AssertOutputContains("12 x 10")

	client.Command("generate --stage=elevation --seed=7 " + mapPath).
		AssertSuccessful().
		AssertErrorOutputContains("Elevation: updated")
}

func TestEmbeddedPublicAssetsExtract(t *testing.T) {
	if !public.HasBuild() {
		t.Skip("public/build/manifest.json not built")
	}

	dest := t.TempDir()
	if err := public.ExtractTo(dest); err != nil {
		t.Fatalf("ExtractTo: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dest, "build", "manifest.json")); err != nil {
		t.Errorf("expected extracted build/manifest.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "favicon.ico")); err != nil {
		t.Errorf("expected extracted favicon.ico: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "hot")); !os.IsNotExist(err) {
		t.Errorf("hot file must not be embedded in production assets")
	}
}

func TestParseLaunchArgs(t *testing.T) {
	mode, err := bootstrap.ParseLaunchArgs(nil, false)
	if err != nil {
		t.Fatalf("ParseLaunchArgs(nil, false): %v", err)
	}
	if !mode.Standalone || mode.Port != bootstrap.DefaultStandalonePort {
		t.Errorf("expected standalone mode on default port, got %+v", mode)
	}

	mode, err = bootstrap.ParseLaunchArgs(nil, true)
	if err != nil {
		t.Fatalf("ParseLaunchArgs(nil, true): %v", err)
	}
	if mode.Standalone {
		t.Errorf("expected non-standalone mode when .env is present, got %+v", mode)
	}

	mode, err = bootstrap.ParseLaunchArgs([]string{"--no-open", "--port=9090", "world.ottomap"}, true)
	if err != nil {
		t.Fatalf("ParseLaunchArgs(flags+map): %v", err)
	}
	if !mode.Standalone || !mode.NoOpen || mode.Port != 9090 || mode.MapFile != "world.ottomap" {
		t.Errorf("unexpected parsed mode: %+v", mode)
	}

	mode, err = bootstrap.ParseLaunchArgs([]string{"info", "world.ottomap"}, false)
	if err != nil {
		t.Fatalf("ParseLaunchArgs(subcommand): %v", err)
	}
	if mode.Standalone {
		t.Errorf("expected CLI subcommand to delegate to laravel, got %+v", mode)
	}
}
