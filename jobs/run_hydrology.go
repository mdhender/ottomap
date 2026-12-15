package jobs

import (
	"context"
	"time"

	"go.laravel.com/queue"

	"app/pkg/document"
	"app/pkg/hydrology"
	"app/services"
)

type RunHydrology struct {
	JobID   string
	MapSlug string
	Options hydrology.Options
}

func (RunHydrology) JobName() string { return "maps.hydrology" }

func (RunHydrology) JobOptions() queue.Options {
	return queue.Options{
		Tries:   1,
		Timeout: 5 * time.Minute,
	}
}

func (j RunHydrology) Handle(ctx context.Context) error {
	st, ok, _ := LoadSimulationStatus(ctx, j.JobID)
	if !ok {
		st = SimulationStatus{
			ID:        j.JobID,
			MapSlug:   j.MapSlug,
			Kind:      "hydrology",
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

	res, err := hydrology.Compute(doc, j.Options)
	if err != nil {
		st.Status = "failed"
		st.Error = err.Error()
		st.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		_ = SaveSimulationStatus(ctx, st)
		return err
	}

	st.Status = "completed"
	st.Hydrology = &res
	st.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	_ = SaveSimulationStatus(ctx, st)
	return nil
}
