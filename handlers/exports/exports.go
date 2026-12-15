package exports

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"os"

	"go.laravel.com/web"

	"app/pkg/document"
	"app/pkg/export"
	"app/services"
)

func Store(r *web.Request) *web.Response {
	opts, err := r.Bind[export.Options]()
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusBadRequest)
	}

	opts, err = export.NormalizeOptions(opts)
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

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

	data, plan, err := export.Export(doc, opts)
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	filename := fmt.Sprintf("%s.%s", slug, export.FileExtension(opts.Format))
	if opts.Format != export.FormatPDF && opts.Format != export.FormatJSON && plan.TotalPages > 1 {
		tc, tr := 0, 0
		if opts.TileCol != nil {
			tc = max(0, min(plan.TileCols-1, *opts.TileCol))
		}
		if opts.TileRow != nil {
			tr = max(0, min(plan.TileRows-1, *opts.TileRow))
		}
		filename = fmt.Sprintf("%s-r%d-c%d.%s", slug, tr+1, tc+1, export.FileExtension(opts.Format))
	}

	return web.Attachment(filename, bytes.NewReader(data)).
		WithHeader("Content-Type", export.ContentType(opts.Format)).
		WithHeader("X-Ottomap-Pages", fmt.Sprintf("%d", plan.TotalPages)).
		WithHeader("X-Ottomap-Hex-MM", fmt.Sprintf("%.2f", plan.EffectiveHexMM))
}
