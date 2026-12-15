package vertices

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

type StoreVertex struct {
	Q              int    `json:"q"`
	R              int    `json:"r"`
	Corner         int    `json:"corner"`
	Canonical      bool   `json:"canonical"`
	Kind           string `json:"kind"`
	Name           string `json:"name"`
	PropertiesJSON string `json:"properties_json"`
}

func (f *StoreVertex) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Corner, rule.Min(0), rule.Max(5)),
		rule.Field(&f.Kind, rule.In("", "junction", "outlet", "marker")),
		rule.Field(&f.Name, rule.Max(120)),
	)
}

func Index(r *web.Request) *web.Response {
	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	list, err := doc.Vertices()
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(list)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreVertex]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	saved, err := doc.UpsertVertex(document.Vertex{
		Q:              form.Q,
		R:              form.R,
		Corner:         form.Corner,
		Kind:           form.Kind,
		Name:           form.Name,
		PropertiesJSON: form.PropertiesJSON,
	}, !form.Canonical)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(saved).WithStatus(http.StatusCreated)
}

func Destroy(r *web.Request) *web.Response {
	vertexID, err := r.PathInt("vertex")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	if err := doc.DeleteVertex(vertexID); err != nil {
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
