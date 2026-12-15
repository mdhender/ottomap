package jobs

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
	"app/pkg/climate"
	"app/pkg/document"
	"app/services"
)

type RunClimate struct {
	JobID   string
	MapSlug string
	UserID  int64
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

	fail := func(err error) error {
		st.Status = "failed"
		st.Error = err.Error()
		st.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		_ = SaveSimulationStatus(ctx, st)
		return err
	}

	var path string
	var err error
	if j.UserID != 0 {
		user, uErr := model.Find[models.User](ctx, j.UserID)
		if uErr != nil {
			return fail(uErr)
		}
		ctx = auth.WithUser(ctx, &user)
		path, err = services.From(ctx).ResolveMapPath(ctx, j.MapSlug)
	} else {
		path, err = services.From(ctx).MapPath(j.MapSlug)
	}
	if err != nil {
		return fail(err)
	}

	doc, err := document.Open(path)
	if err != nil {
		return fail(err)
	}

	res, err := climate.Compute(doc, j.Options)
	_ = doc.Close()
	if err != nil {
		return fail(err)
	}

	if j.UserID != 0 {
		if _, err := actions.SyncCloudMap(ctx, j.MapSlug); err != nil {
			return fail(err)
		}
	}

	st.Status = "completed"
	st.Climate = &res
	st.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	_ = SaveSimulationStatus(ctx, st)
	return nil
}
