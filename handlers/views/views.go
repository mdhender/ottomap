package views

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

type StoreView struct {
	Name       string `json:"name"`
	IsDefault  bool   `json:"is_default"`
	ConfigJSON string `json:"config_json"`
}

func (f *StoreView) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
	)
}

type UpdateView struct {
	Name       *string `json:"name"`
	IsDefault  *bool   `json:"is_default"`
	ConfigJSON *string `json:"config_json"`
}

func (f *UpdateView) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(80)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreView]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	view, err := doc.CreateView(document.CreateViewOptions{
		Name:       form.Name,
		IsDefault:  form.IsDefault,
		ConfigJSON: form.ConfigJSON,
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(view).WithStatus(http.StatusCreated)
}

func Update(r *web.Request) *web.Response {
	viewID, err := r.PathInt("view")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdateView]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	view, err := doc.UpdateView(viewID, document.UpdateViewOptions{
		Name:       form.Name,
		IsDefault:  form.IsDefault,
		ConfigJSON: form.ConfigJSON,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	return web.JSON(view)
}

func Destroy(r *web.Request) *web.Response {
	viewID, err := r.PathInt("view")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	if err := doc.DeleteView(viewID); err != nil {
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
