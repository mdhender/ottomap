package paths

import (
	"database/sql"
	"errors"
	"net/http"
	"os"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/pkg/document"
	"app/services"
)

type StorePath struct {
	Kind           string `json:"kind"`
	Name           string `json:"name"`
	LayerID        *int64 `json:"layer_id"`
	WaypointsJSON  string `json:"waypoints_json"`
	PropertiesJSON string `json:"properties_json"`
}

func (f *StorePath) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Kind, rule.In("", "road", "trade_route", "trail")),
		rule.Field(&f.Name, rule.Max(120)),
		rule.Field(&f.WaypointsJSON, rule.Required),
	)
}

type UpdatePath struct {
	Kind           *string `json:"kind"`
	Name           *string `json:"name"`
	WaypointsJSON  *string `json:"waypoints_json"`
	PropertiesJSON *string `json:"properties_json"`
}

func (f *UpdatePath) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(120)),
	)
}

func Index(r *web.Request) *web.Response {
	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	list, err := doc.Paths()
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(list)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StorePath]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	saved, err := doc.CreatePath(document.PathFeature{
		Kind:           form.Kind,
		Name:           form.Name,
		LayerID:        form.LayerID,
		WaypointsJSON:  form.WaypointsJSON,
		PropertiesJSON: form.PropertiesJSON,
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(saved).WithStatus(http.StatusCreated)
}

func Update(r *web.Request) *web.Response {
	pathID, err := r.PathInt("path")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdatePath]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	saved, err := doc.UpdatePath(pathID, form.Name, form.Kind, form.WaypointsJSON, form.PropertiesJSON)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}
	return web.JSON(saved)
}

func Destroy(r *web.Request) *web.Response {
	pathID, err := r.PathInt("path")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	if err := doc.DeletePath(pathID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}
	return web.JSON(map[string]bool{"deleted": true})
}

func openMap(r *web.Request) (*document.Document, *web.Response) {
	slug := r.PathValue("map")
	svc := services.From(r)
	path, err := svc.ResolveMapPath(r, slug)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, web.Abort(http.StatusNotFound)
		}
		return nil, web.Fail(err)
	}
	doc, err := document.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, web.Abort(http.StatusNotFound)
		}
		return nil, web.Fail(err)
	}
	return doc, nil
}
