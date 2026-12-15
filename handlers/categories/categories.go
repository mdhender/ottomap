package categories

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

type StoreCategory struct {
	Code     *int   `json:"code"`
	Domain   string `json:"domain"`
	Label    string `json:"label"`
	ColorHex string `json:"color_hex"`
	Pattern  string `json:"pattern"`
}

func (f *StoreCategory) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Label, rule.Required, rule.Max(80)),
		rule.Field(&f.Domain, rule.In("", "terrestrial", "marine", "inland_water", "any")),
		rule.Field(&f.ColorHex, rule.Max(16)),
	)
}

type UpdateCategory struct {
	Domain   string `json:"domain"`
	Label    string `json:"label"`
	ColorHex string `json:"color_hex"`
	Pattern  string `json:"pattern"`
}

func (f *UpdateCategory) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Label, rule.Required, rule.Max(80)),
		rule.Field(&f.Domain, rule.In("", "terrestrial", "marine", "inland_water", "any")),
		rule.Field(&f.ColorHex, rule.Max(16)),
	)
}

func Store(r *web.Request) *web.Response {
	layerID, err := r.PathInt("layer")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[StoreCategory]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	code := -1
	if form.Code != nil {
		code = *form.Code
	}

	cat, err := doc.CreateCategory(layerID, document.Category{
		Code:     code,
		Domain:   form.Domain,
		Label:    form.Label,
		ColorHex: form.ColorHex,
		Pattern:  form.Pattern,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	return web.JSON(cat).WithStatus(http.StatusCreated)
}

func Update(r *web.Request) *web.Response {
	layerID, err := r.PathInt("layer")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	code, err := r.PathInt("code")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdateCategory]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	cat, err := doc.UpdateCategory(layerID, int(code), document.Category{
		Domain:   form.Domain,
		Label:    form.Label,
		ColorHex: form.ColorHex,
		Pattern:  form.Pattern,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	return web.JSON(cat)
}

func Destroy(r *web.Request) *web.Response {
	layerID, err := r.PathInt("layer")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	code, err := r.PathInt("code")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	if err := doc.DeleteCategory(layerID, int(code)); err != nil {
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
