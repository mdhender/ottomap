package factories

import (
	"fmt"

	"go.laravel.com/factory"

	"app/models"
)

var MapDocument = factory.New(func(fake *factory.Faker) models.MapDocument {
	slug := fake.Unique().Slug()
	now := fake.Now()

	return models.MapDocument{
		Slug:          slug,
		Name:          fake.Words(2),
		StorageDisk:   "local",
		StorageKey:    fmt.Sprintf("users/0/maps/%s.ottomap", slug),
		Cols:          32,
		Rows:          24,
		Orientation:   "flat",
		OffsetLayout:  "odd-q",
		ApothemMeters: 5000,
		FileBytes:     4096,
		SyncedAt:      &now,
	}
}).For("user", User)
