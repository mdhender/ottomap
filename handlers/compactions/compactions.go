package compactions

import (
	"errors"
	"net/http"
	"os"

	"go.laravel.com/web"

	"app/pkg/document"
	"app/services"
)

func Store(r *web.Request) *web.Response {
	slug := r.PathValue("map")
	svc := services.From(r)
	path, err := svc.MapPath(slug)
	if err != nil {
		return web.Abort(http.StatusNotFound)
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

	var fileBytes int64
	if info, err := os.Stat(path); err == nil {
		fileBytes = info.Size()
	}

	return web.JSON(map[string]any{
		"compacted":  true,
		"file_bytes": fileBytes,
	})
}
