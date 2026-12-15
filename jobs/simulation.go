package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"go.laravel.com/cache"

	"app/pkg/climate"
	"app/pkg/hydrology"
)

const simulationCacheTTL = time.Hour

// SimulationStatus tracks an asynchronous hydrology or climate job in cache.
type SimulationStatus struct {
	ID         string            `json:"id"`
	MapSlug    string            `json:"map_slug"`
	Kind       string            `json:"kind"`
	Status     string            `json:"status"`
	Error      string            `json:"error,omitempty"`
	Hydrology  *hydrology.Result `json:"hydrology,omitempty"`
	Climate    *climate.Result   `json:"climate,omitempty"`
	CreatedAt  string            `json:"created_at"`
	FinishedAt string            `json:"finished_at,omitempty"`
}

func NewJobID() string {
	var buf [12]byte
	_, _ = rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}

func simulationCacheKey(id string) string {
	return fmt.Sprintf("ottomap:simulation:%s", id)
}

func SaveSimulationStatus(ctx context.Context, st SimulationStatus) error {
	return cache.Put(ctx, simulationCacheKey(st.ID), st, simulationCacheTTL)
}

func LoadSimulationStatus(ctx context.Context, id string) (SimulationStatus, bool, error) {
	return cache.Get[SimulationStatus](ctx, simulationCacheKey(id))
}
