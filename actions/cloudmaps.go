package actions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/pkg/document"
	"app/services"
)

func AllocateCloudSlug(ctx context.Context, name string) (string, error) {
	base := services.Slugify(name)
	for i := 1; i < 1000; i++ {
		slug := base
		if i > 1 {
			slug = fmt.Sprintf("%s-%d", base, i)
		}
		exists, err := model.Query[models.MapDocument]().Where("slug", "=", slug).Exists(ctx)
		if err != nil {
			return "", fmt.Errorf("check slug %q: %w", slug, err)
		}
		if !exists {
			return slug, nil
		}
	}
	return "", errors.New("could not allocate unique cloud map slug")
}

func CreateCloudMap(ctx context.Context, user *models.User, opts document.CreateOptions) (*models.MapDocument, error) {
	svc := services.From(ctx)
	slug, err := AllocateCloudSlug(ctx, opts.Name)
	if err != nil {
		return nil, err
	}

	workPath, err := svc.CloudWorkingPath(user.ID, slug)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(workPath), 0o755); err != nil {
		return nil, fmt.Errorf("create cloud working dir: %w", err)
	}

	doc, err := document.Create(workPath, opts)
	if err != nil {
		return nil, fmt.Errorf("create map document: %w", err)
	}
	meta := doc.Meta()

	diskName := svc.DiskName(ctx)
	storageKey := fmt.Sprintf("users/%d/maps/%s.ottomap", user.ID, slug)

	size, err := uploadSnapshot(ctx, svc, doc, diskName, storageKey)
	if closeErr := doc.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		removeLocalCopy(workPath)
		return nil, err
	}

	now := date.Now(ctx)
	record := models.MapDocument{
		UserID:        user.ID,
		Slug:          slug,
		Name:          meta.Name,
		StorageDisk:   diskName,
		StorageKey:    storageKey,
		Cols:          meta.Cols,
		Rows:          meta.Rows,
		Orientation:   string(meta.Orientation),
		OffsetLayout:  string(meta.OffsetLayout),
		ApothemMeters: meta.ApothemMeters,
		WrapX:         meta.WrapX,
		WrapY:         meta.WrapY,
		FileBytes:     size,
		SyncedAt:      &now,
	}
	if err := model.Create(ctx, &record); err != nil {
		_ = svc.DiskByName(ctx, diskName).Delete(ctx, storageKey)
		removeLocalCopy(workPath)
		return nil, fmt.Errorf("save map document record: %w", err)
	}

	return &record, nil
}

func ImportCloudMap(ctx context.Context, user *models.User, doc *document.Document, fallbackName string) (*models.MapDocument, error) {
	svc := services.From(ctx)
	meta := doc.Meta()
	name := strings.TrimSpace(meta.Name)
	if name == "" {
		name = fallbackName
	}

	slug, err := AllocateCloudSlug(ctx, name)
	if err != nil {
		return nil, err
	}

	workPath, err := svc.CloudWorkingPath(user.ID, slug)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(workPath), 0o755); err != nil {
		return nil, fmt.Errorf("create cloud working dir: %w", err)
	}

	if err := doc.ExportSnapshot(workPath); err != nil {
		return nil, fmt.Errorf("export working copy: %w", err)
	}

	diskName := svc.DiskName(ctx)
	storageKey := fmt.Sprintf("users/%d/maps/%s.ottomap", user.ID, slug)

	size, err := uploadFileToDisk(ctx, svc, workPath, diskName, storageKey)
	if err != nil {
		removeLocalCopy(workPath)
		return nil, err
	}

	now := date.Now(ctx)
	record := models.MapDocument{
		UserID:        user.ID,
		Slug:          slug,
		Name:          name,
		StorageDisk:   diskName,
		StorageKey:    storageKey,
		Cols:          meta.Cols,
		Rows:          meta.Rows,
		Orientation:   string(meta.Orientation),
		OffsetLayout:  string(meta.OffsetLayout),
		ApothemMeters: meta.ApothemMeters,
		WrapX:         meta.WrapX,
		WrapY:         meta.WrapY,
		FileBytes:     size,
		SyncedAt:      &now,
	}
	if err := model.Create(ctx, &record); err != nil {
		_ = svc.DiskByName(ctx, diskName).Delete(ctx, storageKey)
		removeLocalCopy(workPath)
		return nil, fmt.Errorf("save imported map record: %w", err)
	}

	return &record, nil
}

// SyncCloudMap uploads a clean SQLite snapshot of slug to cloud storage if the
// current user owns a cloud MapDocument with that slug. For non-cloud maps it is a no-op.
func SyncCloudMap(ctx context.Context, slug string) (*models.MapDocument, error) {
	user := models.CurrentUser(ctx)
	if user == nil {
		return nil, nil
	}

	record, err := model.Query[models.MapDocument]().Where("slug", "=", slug).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lookup cloud map %q for sync: %w", slug, err)
	}

	if err := auth.Authorize(ctx, models.UpdateMapDocument(&record)); err != nil {
		return nil, err
	}

	svc := services.From(ctx)
	workPath, err := svc.CloudWorkingPath(record.UserID, record.Slug)
	if err != nil {
		return nil, err
	}

	doc, err := document.Open(workPath)
	if err != nil {
		return nil, fmt.Errorf("open working copy for sync: %w", err)
	}
	meta := doc.Meta()

	size, err := uploadSnapshot(ctx, svc, doc, record.StorageDisk, record.StorageKey)
	if closeErr := doc.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}

	now := date.Now(ctx)
	record.Name = meta.Name
	record.Cols = meta.Cols
	record.Rows = meta.Rows
	record.Orientation = string(meta.Orientation)
	record.OffsetLayout = string(meta.OffsetLayout)
	record.ApothemMeters = meta.ApothemMeters
	record.WrapX = meta.WrapX
	record.WrapY = meta.WrapY
	record.FileBytes = size
	record.SyncedAt = &now

	if err := model.Save(ctx, &record); err != nil {
		return nil, fmt.Errorf("update cloud map metadata: %w", err)
	}

	return &record, nil
}

func DeleteCloudMap(ctx context.Context, record *models.MapDocument) error {
	if err := auth.Authorize(ctx, models.DeleteMapDocument(record)); err != nil {
		return err
	}

	svc := services.From(ctx)
	if err := svc.DiskByName(ctx, record.StorageDisk).Delete(ctx, record.StorageKey); err != nil {
		return fmt.Errorf("delete cloud map from storage: %w", err)
	}

	if workPath, err := svc.CloudWorkingPath(record.UserID, record.Slug); err == nil {
		removeLocalCopy(workPath)
	}

	if err := model.Delete(ctx, record); err != nil {
		return fmt.Errorf("delete cloud map record: %w", err)
	}

	return nil
}

func uploadSnapshot(ctx context.Context, svc *services.Services, doc *document.Document, diskName, storageKey string) (int64, error) {
	tmpFile, err := os.CreateTemp("", "ottomap-cloud-sync-*.ottomap")
	if err != nil {
		return 0, fmt.Errorf("create sync snapshot temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer os.Remove(tmpPath)

	if err := doc.ExportSnapshot(tmpPath); err != nil {
		return 0, fmt.Errorf("export cloud snapshot: %w", err)
	}

	return uploadFileToDisk(ctx, svc, tmpPath, diskName, storageKey)
}

func uploadFileToDisk(ctx context.Context, svc *services.Services, localPath, diskName, storageKey string) (int64, error) {
	info, err := os.Stat(localPath)
	if err != nil {
		return 0, fmt.Errorf("stat snapshot: %w", err)
	}

	f, err := os.Open(localPath)
	if err != nil {
		return 0, fmt.Errorf("open snapshot: %w", err)
	}
	defer f.Close()

	if err := svc.DiskByName(ctx, diskName).WriteStream(ctx, storageKey, f); err != nil {
		return 0, fmt.Errorf("write snapshot to disk %q: %w", diskName, err)
	}

	return info.Size(), nil
}

func removeLocalCopy(path string) {
	for _, candidate := range []string{path, path + "-wal", path + "-shm"} {
		_ = os.Remove(candidate)
	}
}
