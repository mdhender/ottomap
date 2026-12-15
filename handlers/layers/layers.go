package layers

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

type LayerPayload struct {
	document.Layer
	Categories []document.Category `json:"categories"`
}

type CategoryInput struct {
	Code     *int   `json:"code"`
	Domain   string `json:"domain"`
	Label    string `json:"label"`
	ColorHex string `json:"color_hex"`
	Pattern  string `json:"pattern"`
}

type StoreLayer struct {
	Name         string          `json:"name"`
	StorageType  string          `json:"storage_type"`
	Unit         string          `json:"unit"`
	ScaleFactor  float64         `json:"scale_factor"`
	DefaultValue float64         `json:"default_value"`
	Categories   []CategoryInput `json:"categories"`
}

func (f *StoreLayer) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.StorageType, rule.In("", "uint16", "uint8", "float32", "int16", "uint32")),
		rule.Field(&f.Unit, rule.Max(24)),
	)
}

type UpdateLayer struct {
	Name     *string `json:"name"`
	IsLocked *bool   `json:"is_locked"`
}

func (f *UpdateLayer) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(80)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreLayer]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	cats := make([]document.Category, 0, len(form.Categories))
	for i, c := range form.Categories {
		if c.Label == "" {
			continue
		}
		code := i
		if c.Code != nil {
			code = *c.Code
		}
		cats = append(cats, document.Category{
			Code:     code,
			Domain:   c.Domain,
			Label:    c.Label,
			ColorHex: c.ColorHex,
			Pattern:  c.Pattern,
		})
	}

	layer, createdCats, err := doc.CreateLayer(document.CreateLayerOptions{
		Name:         form.Name,
		Kind:         "data",
		StorageType:  form.StorageType,
		Unit:         form.Unit,
		ScaleFactor:  form.ScaleFactor,
		DefaultValue: form.DefaultValue,
		Categories:   cats,
	})
	if err != nil {
		return web.Fail(err)
	}
	if createdCats == nil {
		createdCats = []document.Category{}
	}

	return web.JSON(LayerPayload{
		Layer:      layer,
		Categories: createdCats,
	}).WithStatus(http.StatusCreated)
}

func Update(r *web.Request) *web.Response {
	layerID, err := r.PathInt("layer")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdateLayer]()
	if err != nil {
		return web.Fail(err)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	layer, err := doc.UpdateLayer(layerID, document.UpdateLayerOptions{
		Name:     form.Name,
		IsLocked: form.IsLocked,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	return web.JSON(layer)
}

func Destroy(r *web.Request) *web.Response {
	layerID, err := r.PathInt("layer")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	doc, resp := openMap(r)
	if resp != nil {
		return resp
	}
	defer doc.Close()

	if err := doc.DeleteLayer(layerID); err != nil {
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
