package mapimports

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/pkg/document"
	"app/services"
)

type uploadForm struct {
	File *web.Upload `json:"file"`
}

func Store(r *web.Request) *web.Response {
	var form uploadForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	if form.File == nil || form.File.Size == 0 {
		return web.Abortf(http.StatusUnprocessableEntity, "Choose an .ottomap file to upload.")
	}

	svc := services.From(r)
	if err := svc.EnsureMapsDir(); err != nil {
		return web.Fail(err)
	}

	src, err := form.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer src.Close()

	tmpFile, err := os.CreateTemp(svc.MapsDir, ".upload-*.ottomap")
	if err != nil {
		return web.Fail(err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := func() {
		for _, p := range []string{tmpPath, tmpPath + "-wal", tmpPath + "-shm"} {
			_ = os.Remove(p)
		}
	}
	defer cleanupTmp()

	if _, err := io.Copy(tmpFile, src); err != nil {
		_ = tmpFile.Close()
		return web.Fail(err)
	}
	if err := tmpFile.Close(); err != nil {
		return web.Fail(err)
	}

	doc, err := document.Open(tmpPath)
	if err != nil {
		return web.Abortf(http.StatusUnprocessableEntity, "Uploaded file is not a valid .ottomap document.")
	}

	fallbackName := strings.TrimSuffix(filepath.Base(form.File.Name), filepath.Ext(form.File.Name))
	if user := models.CurrentUser(r); user != nil {
		record, err := actions.ImportCloudMap(r, user, doc, fallbackName)
		_ = doc.Close()
		if err != nil {
			return web.Fail(err)
		}
		return web.RedirectRoute("maps.show", "map", record.Slug)
	}

	name := strings.TrimSpace(doc.Meta().Name)
	if name == "" {
		name = fallbackName
	}

	slug, destPath, err := svc.AllocateSlug(name)
	if err != nil {
		_ = doc.Close()
		return web.Fail(err)
	}

	if err := doc.ExportSnapshot(destPath); err != nil {
		_ = doc.Close()
		return web.Fail(err)
	}
	if err := doc.Close(); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("maps.show", "map", slug)
}
