package maps

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/pkg/document"
	"app/pkg/hex"
	"app/services"
)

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
	StorageDisk   string           `json:"storage_disk,omitzero"`
	SyncedAt      string           `json:"synced_at,omitzero"`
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
	if user := models.CurrentUser(r); user != nil {
		docs, err := model.Query[models.MapDocument]().
			Where("user_id", "=", user.ID).
			OrderByDesc("updated_at").
			OrderByDesc("id").
			Get(r)
		if err != nil {
			return web.Fail(err)
		}

		summaries := make([]MapSummary, 0, len(docs))
		for _, d := range docs {
			syncedAt := ""
			if d.SyncedAt != nil {
				syncedAt = d.SyncedAt.UTC().Format(time.RFC3339)
			}
			summaries = append(summaries, MapSummary{
				Slug:          d.Slug,
				Name:          d.Name,
				Cols:          d.Cols,
				Rows:          d.Rows,
				Orientation:   hex.Orientation(d.Orientation),
				OffsetLayout:  hex.OffsetLayout(d.OffsetLayout),
				ApothemMeters: d.ApothemMeters,
				WrapX:         d.WrapX,
				WrapY:         d.WrapY,
				FileBytes:     d.FileBytes,
				UpdatedAt:     d.UpdatedAt.UTC().Format(time.RFC3339),
				StorageDisk:   d.StorageDisk,
				SyncedAt:      syncedAt,
			})
		}

		return inertia.Render("Maps/Index", inertia.Props{
			"maps": summaries,
		})
	}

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

	orientation := hex.Orientation(form.Orientation)
	offsetLayout := hex.OffsetLayout(form.OffsetLayout)
	if offsetLayout == "" {
		offsetLayout = hex.DefaultOffsetLayout(orientation)
	}
	origin := hex.Origin(form.Origin)
	if origin == "" {
		origin = hex.OriginUpperLeft
	}

	opts := document.CreateOptions{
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
	}

	if user := models.CurrentUser(r); user != nil {
		record, err := actions.CreateCloudMap(r, user, opts)
		if err != nil {
			return web.Fail(err)
		}
		return web.RedirectRoute("maps.show", "map", record.Slug)
	}

	svc := services.From(r)
	if err := svc.EnsureMapsDir(); err != nil {
		return web.Fail(err)
	}

	slug, path, err := svc.AllocateSlug(form.Name)
	if err != nil {
		return web.Fail(err)
	}

	doc, err := document.Create(path, opts)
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

	if user := models.CurrentUser(r); user != nil {
		record, err := model.Query[models.MapDocument]().Where("slug", "=", slug).First(r)
		if err == nil {
			if err := actions.DeleteCloudMap(r, &record); err != nil {
				return web.Fail(err)
			}
			return web.RedirectRoute("maps.index")
		}
		if !db.IsNotFound(err) {
			return web.Fail(err)
		}
	}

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
