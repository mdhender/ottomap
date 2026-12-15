package hydrologies

import (
	"errors"
	"net/http"
	"os"
	"time"

	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
	"app/pkg/document"
	"app/pkg/hydrology"
	"app/services"
)

// Store validates options and dispatches an async hydrology simulation job
// (ocean connectivity, coastal proximity, pit filling, D6 drainage, flow accumulation,
// drainage basins, and canonical river edge extraction).
func Store(r *web.Request) *web.Response {
	opts, err := r.Bind[hydrology.Options]()
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusBadRequest)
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
	meta := doc.Meta()
	_ = doc.Close()

	opts, err = hydrology.NormalizeOptions(opts, meta.Cols, meta.Rows)
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	jobID := jobs.NewJobID()
	initial := jobs.SimulationStatus{
		ID:        jobID,
		MapSlug:   slug,
		Kind:      "hydrology",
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

	if _, err := queue.Dispatch(r, jobs.RunHydrology{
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
