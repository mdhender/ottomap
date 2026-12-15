package compactions

import (
	"errors"
	"net/http"
	"os"

	"go.laravel.com/web"

	"app/actions"
	"app/pkg/document"
	"app/services"
)

func Store(r *web.Request) *web.Response {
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

	if err := doc.Compact(); err != nil {
		_ = doc.Close()
		return web.Fail(err)
	}
	_ = doc.Close()

	if _, err := actions.SyncCloudMap(r, slug); err != nil {
		return web.Fail(err)
	}

	var fileBytes int64
	if info, err := os.Stat(path); err == nil {
		fileBytes = info.Size()
	}

	return web.JSON(map[string]any{
		"compacted":  true,
		"file_bytes": fileBytes,
	})
}
