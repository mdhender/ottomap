package exportplans

import (
	"errors"
	"net/http"
	"os"

	"go.laravel.com/web"

	"app/pkg/document"
	"app/pkg/export"
	"app/services"
)

func Store(r *web.Request) *web.Response {
	opts, err := r.Bind[export.Options]()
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

	plan, err := export.ComputePlan(doc.Meta(), opts)
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(plan)
}
