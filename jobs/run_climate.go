package jobs

import (
	"context"
	"time"

	"go.laravel.com/queue"

	"app/pkg/climate"
	"app/pkg/document"
	"app/services"
)

type RunClimate struct {
	JobID   string
	MapSlug string
	Options climate.Options
}

func (RunClimate) JobName() string { return "maps.climate" }

func (RunClimate) JobOptions() queue.Options {
	return queue.Options{
		Tries:   1,
		Timeout: 5 * time.Minute,
	}
}

func (j RunClimate) Handle(ctx context.Context) error {
	st, ok, _ := LoadSimulationStatus(ctx, j.JobID)
	if !ok {
		st = SimulationStatus{
			ID:        j.JobID,
			MapSlug:   j.MapSlug,
			Kind:      "climate",
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}
	}
	st.Status = "running"
	_ = SaveSimulationStatus(ctx, st)

	path, err := services.From(ctx).MapPath(j.MapSlug)
	if err != nil {
		st.Status = "failed"
		st.Error = err.Error()
		st.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		_ = SaveSimulationStatus(ctx, st)
		return err
	}

	doc, err := document.Open(path)
	if err != nil {
		st.Status = "failed"
		st.Error = err.Error()
		st.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		_ = SaveSimulationStatus(ctx, st)
		return err
	}
	defer doc.Close()

	res, err := climate.Compute(doc, j.Options)
	if err != nil {
		st.Status = "failed"
		st.Error = err.Error()
		st.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		_ = SaveSimulationStatus(ctx, st)
		return err
	}

	st.Status = "completed"
	st.Climate = &res
	st.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	_ = SaveSimulationStatus(ctx, st)
	return nil
}
