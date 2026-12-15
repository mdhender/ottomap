package simulations

import (
	"net/http"

	"go.laravel.com/web"

	"app/jobs"
)

// Show returns the current status and result of an async hydrology or climate simulation job.
func Show(r *web.Request) *web.Response {
	slug := r.PathValue("map")
	jobID := r.PathValue("simulation")

	st, ok, err := jobs.LoadSimulationStatus(r, jobID)
	if err != nil {
		return web.Fail(err)
	}
	if !ok || st.MapSlug != slug {
		return web.Abort(http.StatusNotFound)
	}

	return web.JSON(st)
}
