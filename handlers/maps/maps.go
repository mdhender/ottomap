package maps

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/pkg/document"
	"app/pkg/hex"
	"app/services"
)

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

type MapSummary struct {
	Slug          string           `json:"slug"`
	Name          string           `json:"name"`
	Cols          int              `json:"cols"`
	Rows          int              `json:"rows"`
	Orientation   hex.Orientation  `json:"orientation"`
	OffsetLayout  hex.OffsetLayout `json:"offset_layout"`
	ApothemMeters float64          `json:"apothem_meters"`
	WrapX         bool             `json:"wrap_x"`
	WrapY         bool             `json:"wrap_y"`
	FileBytes     int64            `json:"file_bytes"`
	UpdatedAt     string           `json:"updated_at"`
}

type LayerPayload struct {
	document.Layer
	Categories []document.Category `json:"categories"`
}

type StoreMap struct {
	Name             string  `json:"name"`
	Cols             int     `json:"cols"`
	Rows             int     `json:"rows"`
	Orientation      string  `json:"orientation"`
	OffsetLayout     string  `json:"offset_layout"`
	Origin           string  `json:"origin"`
	ApothemMeters    float64 `json:"apothem_meters"`
	WrapX            bool    `json:"wrap_x"`
	WrapY            bool    `json:"wrap_y"`
	DefaultTerrain   int     `json:"default_terrain"`
	DefaultElevation float64 `json:"default_elevation"`
}

func (f *StoreMap) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Cols, rule.Required, rule.Min(4), rule.Max(2000)),
		rule.Field(&f.Rows, rule.Required, rule.Min(4), rule.Max(2000)),
		rule.Field(&f.Orientation, rule.Required, rule.In("flat", "pointy")),
		rule.Field(&f.Origin, rule.In("", "upper-left", "lower-left")),
		rule.Field(&f.ApothemMeters, rule.Required, rule.Min(1)),
		rule.Field(&f.DefaultElevation, rule.Min(-12000), rule.Max(12000)),
	)
}

func Index(r *web.Request) *web.Response {
	svc := services.From(r)
	if err := svc.EnsureMapsDir(); err != nil {
		return web.Fail(err)
	}

	entries, err := os.ReadDir(svc.MapsDir)
	if err != nil {
		return web.Fail(err)
	}

	summaries := make([]MapSummary, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".ottomap") {
			continue
		}
		slug := strings.TrimSuffix(entry.Name(), ".ottomap")
		fullPath := filepath.Join(svc.MapsDir, entry.Name())

		doc, err := document.Open(fullPath)
		if err != nil {
			continue
		}
		meta := doc.Meta()
		_ = doc.Close()

		var fileBytes int64
		if info, err := entry.Info(); err == nil {
			fileBytes = info.Size()
		}

		summaries = append(summaries, MapSummary{
			Slug:          slug,
			Name:          meta.Name,
			Cols:          meta.Cols,
			Rows:          meta.Rows,
			Orientation:   meta.Orientation,
			OffsetLayout:  meta.OffsetLayout,
			ApothemMeters: meta.ApothemMeters,
			WrapX:         meta.WrapX,
			WrapY:         meta.WrapY,
			FileBytes:     fileBytes,
			UpdatedAt:     meta.UpdatedAt,
		})
	}

	sort.Slice(summaries, func(i, j int) bool {
		return summaries[i].UpdatedAt > summaries[j].UpdatedAt
	})

	return inertia.Render("Maps/Index", inertia.Props{
		"maps": summaries,
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreMap]()
	if err != nil {
		return web.Fail(err)
	}

	svc := services.From(r)
	if err := svc.EnsureMapsDir(); err != nil {
		return web.Fail(err)
	}

	orientation := hex.Orientation(form.Orientation)
	offsetLayout := hex.OffsetLayout(form.OffsetLayout)
	if offsetLayout == "" {
		offsetLayout = hex.DefaultOffsetLayout(orientation)
	}
	origin := hex.Origin(form.Origin)
	if origin == "" {
		origin = hex.OriginUpperLeft
	}

	slug, path, err := allocateSlug(svc, form.Name)
	if err != nil {
		return web.Fail(err)
	}

	doc, err := document.Create(path, document.CreateOptions{
		Name:             form.Name,
		Cols:             form.Cols,
		Rows:             form.Rows,
		Orientation:      orientation,
		OffsetLayout:     offsetLayout,
		Origin:           origin,
		ApothemMeters:    form.ApothemMeters,
		WrapX:            form.WrapX,
		WrapY:            form.WrapY,
		DefaultTerrain:   form.DefaultTerrain,
		DefaultElevation: form.DefaultElevation,
	})
	if err != nil {
		return web.Fail(err)
	}
	if err := doc.Close(); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("maps.show", "map", slug)
}

func Show(r *web.Request) *web.Response {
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

	layers, err := doc.Layers()
	if err != nil {
		return web.Fail(err)
	}

	layerPayloads := make([]LayerPayload, 0, len(layers))
	for _, layer := range layers {
		cats, err := doc.Categories(layer.ID)
		if err != nil {
			return web.Fail(err)
		}
		if cats == nil {
			cats = []document.Category{}
		}
		layerPayloads = append(layerPayloads, LayerPayload{
			Layer:      layer,
			Categories: cats,
		})
	}

	views, err := doc.Views()
	if err != nil {
		return web.Fail(err)
	}

	if err := doc.EnsureDefaultSymbols(); err != nil {
		return web.Fail(err)
	}
	symbols, err := doc.Symbols()
	if err != nil {
		return web.Fail(err)
	}
	edges, err := doc.Edges()
	if err != nil {
		return web.Fail(err)
	}
	vertices, err := doc.Vertices()
	if err != nil {
		return web.Fail(err)
	}
	points, err := doc.Points()
	if err != nil {
		return web.Fail(err)
	}
	paths, err := doc.Paths()
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Maps/Show", inertia.Props{
		"slug":     slug,
		"meta":     doc.Meta(),
		"layers":   layerPayloads,
		"views":    views,
		"symbols":  symbols,
		"edges":    edges,
		"vertices": vertices,
		"points":   points,
		"paths":    paths,
	})
}

func Destroy(r *web.Request) *web.Response {
	slug := r.PathValue("map")
	svc := services.From(r)

	path, err := svc.MapPath(slug)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	for _, candidate := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Remove(candidate); err != nil && !errors.Is(err, os.ErrNotExist) {
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("maps.index")
}

func allocateSlug(svc *services.Services, name string) (string, string, error) {
	base := strings.Trim(nonSlugChars.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "untitled-map"
	}
	if len(base) > 96 {
		base = strings.TrimRight(base[:96], "-")
	}

	for i := 1; i < 1000; i++ {
		slug := base
		if i > 1 {
			slug = fmt.Sprintf("%s-%d", base, i)
		}
		path, err := svc.MapPath(slug)
		if err != nil {
			return "", "", err
		}
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return slug, path, nil
		}
	}
	return "", "", errors.New("could not allocate unique map filename")
}
