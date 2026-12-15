package points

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

type StorePoint struct {
	Q              int     `json:"q"`
	R              int     `json:"r"`
	OffsetX        float64 `json:"offset_x"`
	OffsetY        float64 `json:"offset_y"`
	Kind           string  `json:"kind"`
	Name           string  `json:"name"`
	SymbolID       *int64  `json:"symbol_id"`
	LayerID        *int64  `json:"layer_id"`
	PropertiesJSON string  `json:"properties_json"`
}

func (f *StorePoint) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Kind, rule.Max(40)),
		rule.Field(&f.OffsetX, rule.Min(-1), rule.Max(1)),
		rule.Field(&f.OffsetY, rule.Min(-1), rule.Max(1)),
	)
}

type UpdatePoint struct {
	OffsetX        float64 `json:"offset_x"`
	OffsetY        float64 `json:"offset_y"`
	Kind           string  `json:"kind"`
	Name           string  `json:"name"`
	SymbolID       *int64  `json:"symbol_id"`
	PropertiesJSON string  `json:"properties_json"`
}

func (f *UpdatePoint) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(120)),
		rule.Field(&f.Kind, rule.Max(40)),
		rule.Field(&f.OffsetX, rule.Min(-1), rule.Max(1)),
		rule.Field(&f.OffsetY, rule.Min(-1), rule.Max(1)),
	)
}

func Index(r *web.Request) *web.Response {
	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	list, err := doc.Points()
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(list)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StorePoint]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	saved, err := doc.CreatePoint(document.PointFeature{
		Q:              form.Q,
		R:              form.R,
		OffsetX:        form.OffsetX,
		OffsetY:        form.OffsetY,
		Kind:           form.Kind,
		Name:           form.Name,
		SymbolID:       form.SymbolID,
		LayerID:        form.LayerID,
		PropertiesJSON: form.PropertiesJSON,
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(saved).WithStatus(http.StatusCreated)
}

func Update(r *web.Request) *web.Response {
	pointID, err := r.PathInt("point")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdatePoint]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	saved, err := doc.UpdatePoint(pointID, document.PointFeature{
		OffsetX:        form.OffsetX,
		OffsetY:        form.OffsetY,
		Kind:           form.Kind,
		Name:           form.Name,
		SymbolID:       form.SymbolID,
		PropertiesJSON: form.PropertiesJSON,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}
	return web.JSON(saved)
}

func Destroy(r *web.Request) *web.Response {
	pointID, err := r.PathInt("point")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	if err := doc.DeletePoint(pointID); err != nil {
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
