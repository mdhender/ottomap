package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

var (
	validMapSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,127}$`)
	nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)
)

type Services struct {
	MapsDir    string
	Hosted     bool
	SingleFile string
	SingleSlug string
}

func New(env *config.Env, app *laravel.App) Services {
	mapsDir := env.String("OTTOMAP_MAPS_DIR", "storage/maps")
	hosted := env.Bool("OTTOMAP_HOSTED", false)
	singleFile := env.String("OTTOMAP_SINGLE_FILE", "")
	singleSlug := ""
	if singleFile != "" {
		base := strings.TrimSuffix(filepath.Base(singleFile), filepath.Ext(singleFile))
		singleSlug = Slugify(base)
	}
	return Services{
		MapsDir:    mapsDir,
		Hosted:     hosted,
		SingleFile: singleFile,
		SingleSlug: singleSlug,
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

func (s *Services) EnsureMapsDir() error {
	return os.MkdirAll(s.MapsDir, 0o755)
}

func (s *Services) MapPath(slug string) (string, error) {
	if s.SingleFile != "" && slug == s.SingleSlug {
		return s.SingleFile, nil
	}
	if !validMapSlug.MatchString(slug) {
		return "", fmt.Errorf("invalid map slug %q", slug)
	}
	return filepath.Join(s.MapsDir, slug+".ottomap"), nil
}

func Slugify(name string) string {
	base := strings.Trim(nonSlugChars.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		return "untitled-map"
	}
	if len(base) > 96 {
		base = strings.TrimRight(base[:96], "-")
	}
	if base == "" {
		return "untitled-map"
	}
	return base
}

func (s *Services) AllocateSlug(name string) (string, string, error) {
	base := Slugify(name)
	for i := 1; i < 1000; i++ {
		slug := base
		if i > 1 {
			slug = fmt.Sprintf("%s-%d", base, i)
		}
		path, err := s.MapPath(slug)
		if err != nil {
			return "", "", err
		}
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return slug, path, nil
		}
	}
	return "", "", errors.New("could not allocate unique map filename")
}
