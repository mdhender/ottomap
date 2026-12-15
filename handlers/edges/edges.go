package edges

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

type StoreEdge struct {
	Q              int     `json:"q"`
	R              int     `json:"r"`
	Dir            int     `json:"dir"`
	Kind           string  `json:"kind"`
	Name           string  `json:"name"`
	Width          float64 `json:"width"`
	IsLocked       bool    `json:"is_locked"`
	PropertiesJSON string  `json:"properties_json"`
}

func (f *StoreEdge) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Dir, rule.Min(0), rule.Max(5)),
		rule.Field(&f.Kind, rule.In("", "river", "border", "wall", "cliff")),
		rule.Field(&f.Name, rule.Max(120)),
		rule.Field(&f.Width, rule.Min(0), rule.Max(20)),
	)
}

type UpdateEdge struct {
	Name           *string  `json:"name"`
	Width          *float64 `json:"width"`
	IsLocked       *bool    `json:"is_locked"`
	PropertiesJSON *string  `json:"properties_json"`
}

func (f *UpdateEdge) Rules() validation.Rules {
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

	list, err := doc.Edges()
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(list)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreEdge]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	saved, err := doc.UpsertEdge(document.Edge{
		Q:              form.Q,
		R:              form.R,
		Dir:            form.Dir,
		Kind:           form.Kind,
		Name:           form.Name,
		Width:          form.Width,
		IsLocked:       form.IsLocked,
		PropertiesJSON: form.PropertiesJSON,
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(saved).WithStatus(http.StatusCreated)
}

func Update(r *web.Request) *web.Response {
	edgeID, err := r.PathInt("edge")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdateEdge]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	saved, err := doc.UpdateEdge(edgeID, form.Name, form.Width, form.IsLocked, form.PropertiesJSON)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}
	return web.JSON(saved)
}

func Destroy(r *web.Request) *web.Response {
	edgeID, err := r.PathInt("edge")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	if err := doc.DeleteEdge(edgeID); err != nil {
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
