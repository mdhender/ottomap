package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

var validMapSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,127}$`)

type Services struct {
	MapsDir string
}

func New(env *config.Env, app *laravel.App) Services {
	mapsDir := env.String("OTTOMAP_MAPS_DIR", "storage/maps")
	return Services{
		MapsDir: mapsDir,
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

func (s *Services) EnsureMapsDir() error {
	return os.MkdirAll(s.MapsDir, 0o755)
}

func (s *Services) MapPath(slug string) (string, error) {
	if !validMapSlug.MatchString(slug) {
		return "", fmt.Errorf("invalid map slug %q", slug)
	}
	return filepath.Join(s.MapsDir, slug+".ottomap"), nil
}
