package climates

import (
	"errors"
	"net/http"
	"os"
	"time"

	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
	"app/pkg/climate"
	"app/pkg/document"
	"app/services"
)

// Store validates options and dispatches an async climate & biome simulation job
// (temperature, orographic precipitation, biome classification, and optional natural land cover).
func Store(r *web.Request) *web.Response {
	opts, err := r.Bind[climate.Options]()
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusBadRequest)
	}

	opts, err = climate.NormalizeOptions(opts)
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	slug := r.PathValue("map")
	path, err := services.From(r).ResolveMapPath(r, slug)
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
	_ = doc.Close()

	jobID := jobs.NewJobID()
	initial := jobs.SimulationStatus{
		ID:        jobID,
		MapSlug:   slug,
		Kind:      "climate",
		Status:    "queued",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := jobs.SaveSimulationStatus(r, initial); err != nil {
		return web.Fail(err)
	}

	var userID int64
	if user := models.CurrentUser(r); user != nil {
		userID = user.ID
	}

	if _, err := queue.Dispatch(r, jobs.RunClimate{
		JobID:   jobID,
		MapSlug: slug,
		UserID:  userID,
		Options: opts,
	}); err != nil {
		return web.Fail(err)
	}

	latest, ok, err := jobs.LoadSimulationStatus(r, jobID)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		latest = initial
	}

	status := http.StatusAccepted
	if latest.Status == "completed" {
		status = http.StatusOK
	} else if latest.Status == "failed" {
		status = http.StatusInternalServerError
	}
	return web.JSON(latest).WithStatus(status)
}
