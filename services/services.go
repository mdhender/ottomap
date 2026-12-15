package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/models"
)

var (
	validMapSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,127}$`)
	nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)
)

type Services struct {
	MapsDir    string
	Hosted     bool
	Accounts   bool
	CloudDisk  string
	SingleFile string
	SingleSlug string
}

func New(env *config.Env, app *laravel.App) Services {
	mapsDir := env.String("OTTOMAP_MAPS_DIR", "storage/maps")
	hosted := env.Bool("OTTOMAP_HOSTED", false)
	accounts := env.Bool("OTTOMAP_ACCOUNTS", hosted)
	cloudDisk := strings.TrimSpace(env.String("OTTOMAP_CLOUD_DISK", ""))
	singleFile := env.String("OTTOMAP_SINGLE_FILE", "")
	singleSlug := ""
	if singleFile != "" {
		base := strings.TrimSuffix(filepath.Base(singleFile), filepath.Ext(singleFile))
		singleSlug = Slugify(base)
	}
	return Services{
		MapsDir:    mapsDir,
		Hosted:     hosted,
		Accounts:   accounts,
		CloudDisk:  cloudDisk,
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

func (s *Services) DiskName(ctx context.Context) string {
	if s.CloudDisk != "" {
		return s.CloudDisk
	}
	if def := config.From(ctx).Filesystems.Default; def != "" {
		return def
	}
	return "local"
}

func (s *Services) Disk(ctx context.Context) *storage.Disk {
	return s.DiskByName(ctx, s.CloudDisk)
}

func (s *Services) DiskByName(ctx context.Context, name string) *storage.Disk {
	if name != "" {
		return storage.Use(name)
	}
	return storage.From(ctx)
}

func (s *Services) MapPath(slug string) (string, error) {
	if s.SingleFile != "" && slug == s.SingleSlug {
		return s.SingleFile, nil
	}
	if !validMapSlug.MatchString(slug) {
		return "", fmt.Errorf("invalid map slug %q: %w", slug, os.ErrNotExist)
	}
	return filepath.Join(s.MapsDir, slug+".ottomap"), nil
}

func (s *Services) CloudWorkingPath(userID int64, slug string) (string, error) {
	if !validMapSlug.MatchString(slug) {
		return "", fmt.Errorf("invalid map slug %q: %w", slug, os.ErrNotExist)
	}
	return filepath.Join(s.MapsDir, "cloud", fmt.Sprintf("u%d", userID), slug+".ottomap"), nil
}

// ResolveMapPath returns the local SQLite path for slug. For an authenticated user,
// it checks their cloud map library first and hydrates the working copy from cloud storage
// if it is not yet present on local disk.
func (s *Services) ResolveMapPath(ctx context.Context, slug string) (string, error) {
	if user := models.CurrentUser(ctx); user != nil {
		record, err := model.Query[models.MapDocument]().Where("slug", "=", slug).First(ctx)
		if err == nil {
			if err := auth.Authorize(ctx, models.ViewMapDocument(&record)); err != nil {
				return "", err
			}
			return s.EnsureCloudWorkingCopy(ctx, &record)
		}
		if !db.IsNotFound(err) {
			return "", fmt.Errorf("lookup cloud map %q: %w", slug, err)
		}
	}

	return s.MapPath(slug)
}

func (s *Services) EnsureCloudWorkingCopy(ctx context.Context, doc *models.MapDocument) (string, error) {
	workPath, err := s.CloudWorkingPath(doc.UserID, doc.Slug)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(workPath); err == nil {
		return workPath, nil
	}

	dir := filepath.Dir(workPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create cloud working dir: %w", err)
	}

	rc, err := s.DiskByName(ctx, doc.StorageDisk).ReadStream(ctx, doc.StorageKey)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", os.ErrNotExist
		}
		return "", fmt.Errorf("read cloud map %q from storage: %w", doc.Slug, err)
	}
	defer rc.Close()

	tmpFile, err := os.CreateTemp(dir, ".hydrate-*.ottomap")
	if err != nil {
		return "", fmt.Errorf("create hydrate temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmpFile, rc); err != nil {
		_ = tmpFile.Close()
		return "", fmt.Errorf("stream cloud map %q to disk: %w", doc.Slug, err)
	}
	if err := tmpFile.Close(); err != nil {
		return "", fmt.Errorf("close hydrated map %q: %w", doc.Slug, err)
	}

	if err := os.Rename(tmpPath, workPath); err != nil {
		return "", fmt.Errorf("move hydrated map %q into place: %w", doc.Slug, err)
	}
	cleanup = false

	return workPath, nil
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
