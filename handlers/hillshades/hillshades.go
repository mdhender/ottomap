package hillshades

import (
	"errors"
	"net/http"
	"os"

	"go.laravel.com/web"

	"app/actions"
	"app/pkg/document"
	"app/pkg/elevation"
	"app/services"
)

// Store recomputes derived elevation layers (local_relief, slope, hillshade) from the map's
// current elevation layer while preserving per-hex locked values.
func Store(r *web.Request) *web.Response {
	opts, err := r.Bind[elevation.DeriveOptions]()
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusBadRequest)
	}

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
	defer doc.Close()

	res, err := elevation.Derive(doc, opts)
	if err != nil {
		return web.Fail(err)
	}
	_ = doc.Close()

	if _, err := actions.SyncCloudMap(r, slug); err != nil {
		return web.Fail(err)
	}

	return web.JSON(res)
}
