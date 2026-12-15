package mapdownloads

import (
	"errors"
	"net/http"
	"os"

	"go.laravel.com/web"

	"app/pkg/document"
	"app/services"
)

func Show(r *web.Request) *web.Response {
	slug := r.PathValue("map")
	svc := services.From(r)

	path, err := svc.ResolveMapPath(r, slug)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	doc, err := document.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	tmpFile, err := os.CreateTemp("", "ottomap-download-*.ottomap")
	if err != nil {
		_ = doc.Close()
		return web.Fail(err)
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()

	if err := doc.ExportSnapshot(tmpPath); err != nil {
		_ = doc.Close()
		_ = os.Remove(tmpPath)
		return web.Fail(err)
	}
	if err := doc.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return web.Fail(err)
	}

	r.OnFinish(func() {
		_ = os.Remove(tmpPath)
	})

	return web.Download(tmpPath, slug+".ottomap").
		WithHeader("Content-Type", "application/vnd.ottomap+sqlite3")
}
