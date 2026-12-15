package symbols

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

type StoreSymbol struct {
	Name         string  `json:"name"`
	Category     string  `json:"category"`
	SVGContent   string  `json:"svg_content"`
	DefaultScale float64 `json:"default_scale"`
	AnchorX      float64 `json:"anchor_x"`
	AnchorY      float64 `json:"anchor_y"`
}

func (f *StoreSymbol) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.Category, rule.In("", "settlement", "landmark", "resource", "decor")),
		rule.Field(&f.SVGContent, rule.Required),
	)
}

func Index(r *web.Request) *web.Response {
	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	if err := doc.EnsureDefaultSymbols(); err != nil {
		return web.Fail(err)
	}
	list, err := doc.Symbols()
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(list)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreSymbol]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	saved, err := doc.CreateSymbol(document.Symbol{
		Name:         form.Name,
		Category:     form.Category,
		SVGContent:   form.SVGContent,
		DefaultScale: form.DefaultScale,
		AnchorX:      form.AnchorX,
		AnchorY:      form.AnchorY,
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(saved).WithStatus(http.StatusCreated)
}

func Destroy(r *web.Request) *web.Response {
	symbolID, err := r.PathInt("symbol")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	if err := doc.DeleteSymbol(symbolID); err != nil {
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
