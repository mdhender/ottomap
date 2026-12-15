package cloudsyncs

import (
	"net/http"

	"go.laravel.com/web"

	"app/actions"
)

func Store(r *web.Request) *web.Response {
	slug := r.PathValue("map")
	record, err := actions.SyncCloudMap(r, slug)
	if err != nil {
		return web.Fail(err)
	}
	if record == nil {
		return web.Abort(http.StatusNotFound)
	}

	return web.JSON(map[string]any{
		"slug":         record.Slug,
		"storage_disk": record.StorageDisk,
		"file_bytes":   record.FileBytes,
		"synced_at":    record.SyncedAt,
	})
}
