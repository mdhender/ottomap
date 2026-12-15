package feature_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/handlers/chunks"
	"app/models"
	"app/pkg/document"
	"app/pkg/hex"
	"app/services"
	"app/tests"
)

func TestAuthenticatedUserCloudLibraryLifecycleWithS3Disk(t *testing.T) {
	client := tests.New(t,
		laraveltest.Env(map[string]string{
			"OTTOMAP_HOSTED":   "true",
			"OTTOMAP_ACCOUNTS": "true",
			"FILESYSTEM_DISK":  "s3",
			"AWS_BUCKET":       "ottomap-cloud-test",
		}),
		laraveltest.FakeDisk("s3"),
	)

	alice := client.Create(factories.User)
	bob := client.Create(factories.User)

	// 1. Alice creates a map; it is persisted to map_documents and the S3 disk.
	client.ActingAs(&alice).Post("/maps", url.Values{
		"name":              {"Marajanda Cloud"},
		"cols":              {"16"},
		"rows":              {"12"},
		"orientation":       {"flat"},
		"apothem_meters":    {"5000"},
		"default_elevation": {"120"},
	}).AssertRedirect("/maps/marajanda-cloud")

	client.AssertDatabaseHas("map_documents", db.Values{
		"user_id":      alice.ID,
		"slug":         "marajanda-cloud",
		"storage_disk": "s3",
	})

	storageKey := fmt.Sprintf("users/%d/maps/marajanda-cloud.ottomap", alice.ID)
	client.Disk("s3").AssertExists(storageKey)

	// 2. Alice edits chunks; the updated snapshot is synced to S3.
	svc := services.From(client.Context())
	workPath, err := svc.CloudWorkingPath(alice.ID, "marajanda-cloud")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := document.Open(workPath)
	if err != nil {
		t.Fatal(err)
	}
	terrainLayer, err := doc.LayerBySlug("terrain")
	if err != nil {
		t.Fatal(err)
	}
	_ = doc.Close()

	rawTerrain := make([]byte, hex.ChunkArea*2)
	binary.LittleEndian.PutUint16(rawTerrain[0:2], 12)
	binary.LittleEndian.PutUint16(rawTerrain[2:4], 15)
	frame := chunks.EncodeFrame([]document.Chunk{{
		LayerID:  terrainLayer.ID,
		CX:       0,
		CY:       0,
		Encoding: document.EncodingRaw,
		Data:     rawTerrain,
	}})

	chunkURL := fmt.Sprintf("/api/maps/marajanda-cloud/layers/%d/chunks", terrainLayer.ID)
	req, err := http.NewRequest(http.MethodPut, chunkURL, bytes.NewReader(frame))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	client.ActingAs(&alice).Do(req).AssertOK()

	// 3. Evict the local working copy (simulating a fresh container/server restart).
	for _, candidate := range []string{workPath, workPath + "-wal", workPath + "-shm"} {
		_ = os.Remove(candidate)
	}
	if _, err := os.Stat(workPath); !os.IsNotExist(err) {
		t.Fatalf("expected working copy to be removed before re-hydration test")
	}

	// 4. Alice reopens the map and fetches chunks; Ottomap transparently hydrates from S3.
	client.ActingAs(&alice).Get("/maps/marajanda-cloud").AssertOK().AssertInertia("Maps/Show")

	res := client.ActingAs(&alice).Get(chunkURL).AssertOK()
	decoded, err := chunks.DecodeFrame(terrainLayer.ID, []byte(res.Body))
	if err != nil {
		t.Fatalf("decode re-hydrated chunks: %v", err)
	}
	if len(decoded) != 1 {
		t.Fatalf("expected 1 hydrated chunk, got %d", len(decoded))
	}
	if got := binary.LittleEndian.Uint16(decoded[0].Data[0:2]); got != 12 {
		t.Fatalf("expected hex 0 terrain=12 after S3 hydration, got %d", got)
	}
	if got := binary.LittleEndian.Uint16(decoded[0].Data[2:4]); got != 15 {
		t.Fatalf("expected hex 1 terrain=15 after S3 hydration, got %d", got)
	}

	// 5. Alice can download the map even after working copy eviction.
	_ = os.Remove(workPath)
	dl := client.ActingAs(&alice).Get("/maps/marajanda-cloud/download").AssertOK()
	if len(dl.Body) < 1024 {
		t.Fatalf("expected valid sqlite download bytes, got %d", len(dl.Body))
	}

	// 6. Explicit cloud sync endpoint works for owner and returns 404 for Bob.
	client.ActingAs(&alice).PostJSON("/api/maps/marajanda-cloud/cloud-sync", nil).AssertOK()
	client.ActingAs(&bob).PostJSON("/api/maps/marajanda-cloud/cloud-sync", nil).AssertStatus(http.StatusNotFound)

	// 7. Cross-tenant isolation: Bob gets 404 on Alice's cloud map everywhere.
	client.ActingAs(&bob).Get("/maps/marajanda-cloud").AssertStatus(http.StatusNotFound)
	client.ActingAs(&bob).Get("/maps/marajanda-cloud/download").AssertStatus(http.StatusNotFound)
	client.ActingAs(&bob).Get(chunkURL).AssertStatus(http.StatusNotFound)
	client.ActingAs(&bob).Delete("/maps/marajanda-cloud").AssertStatus(http.StatusNotFound)

	// Guest also cannot access Alice's cloud map.
	client.Get("/maps/marajanda-cloud").AssertStatus(http.StatusNotFound)
	client.Get(chunkURL).AssertStatus(http.StatusNotFound)

	// 8. Alice deletes her cloud map -> removed from DB and S3.
	client.ActingAs(&alice).Delete("/maps/marajanda-cloud").AssertRedirect("/")
	client.AssertDatabaseMissing("map_documents", db.Values{"slug": "marajanda-cloud"})
	client.Disk("s3").AssertMissing(storageKey)
}

func TestAuthenticatedUserCanImportCloudMapWhileGuestWorkflowStaysLocal(t *testing.T) {
	client := tests.New(t,
		laraveltest.Env(map[string]string{
			"FILESYSTEM_DISK": "s3",
			"AWS_BUCKET":      "ottomap-cloud-test",
		}),
		laraveltest.FakeDisk("s3"),
	)

	user := client.Create(factories.User)

	// Build a valid .ottomap file to upload.
	srcPath := filepath.Join(t.TempDir(), "upload-source.ottomap")
	srcDoc, err := document.Create(srcPath, document.CreateOptions{
		Name:             "Uploaded Atlas",
		Cols:             8,
		Rows:             8,
		Orientation:      hex.OrientationPointy,
		OffsetLayout:     hex.OffsetOddR,
		Origin:           hex.OriginUpperLeft,
		ApothemMeters:    2500,
		DefaultElevation: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srcDoc.Close(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatal(err)
	}

	// Authenticated upload goes to cloud storage + map_documents.
	client.ActingAs(&user).Upload("/map-imports", nil, webtest.File{
		Field:   "file",
		Name:    "uploaded-atlas.ottomap",
		Content: content,
	}).AssertRedirect("/maps/uploaded-atlas")

	client.AssertDatabaseHas("map_documents", db.Values{
		"user_id": user.ID,
		"slug":    "uploaded-atlas",
	})
	client.Disk("s3").AssertExists(fmt.Sprintf("users/%d/maps/uploaded-atlas.ottomap", user.ID))

	// Guest workflow still works locally with zero auth and zero map_documents rows added.
	client.Post("/maps", url.Values{
		"name":              {"Local Offline Map"},
		"cols":              {"10"},
		"rows":              {"10"},
		"orientation":       {"flat"},
		"apothem_meters":    {"5000"},
		"default_elevation": {"100"},
	}).AssertRedirect("/maps/local-offline-map")

	client.Get("/maps/local-offline-map").AssertOK().AssertInertia("Maps/Show")
	client.AssertDatabaseMissing("map_documents", db.Values{"slug": "local-offline-map"})

	count, err := model.Query[models.MapDocument]().Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected only 1 cloud map_documents row, got %d", count)
	}
}
