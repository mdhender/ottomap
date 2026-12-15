package elevations

import (
	"errors"
	"net/http"
	"os"

	"go.laravel.com/web"

	"app/pkg/document"
	"app/pkg/elevation"
	"app/services"
)

// Store runs bulk elevation generation/sculpting (noise, mountain ranges, valley carving, smooth)
// and optionally recomputes derived relief, slope, and hillshade layers while respecting per-hex locks.
func Store(r *web.Request) *web.Response {
	opts, err := r.Bind[elevation.GenerateOptions]()
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusBadRequest)
	}

	opts, err = elevation.NormalizeGenerateOptions(opts)
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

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
	defer doc.Close()

	res, err := elevation.Generate(doc, opts)
	if err != nil {
		if errors.Is(err, elevation.ErrLayerLocked) {
			return web.JSON(map[string]string{"error": "Elevation layer is locked."}).WithStatus(http.StatusConflict)
		}
		return web.Fail(err)
	}

	return web.JSON(res)
}
