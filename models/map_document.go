package models

import (
	"context"
	"time"

	"go.laravel.com/auth"
)

type MapDocument struct {
	ID            int64      `json:"id"`
	UserID        int64      `json:"user_id"`
	Slug          string     `json:"slug"`
	Name          string     `json:"name"`
	StorageDisk   string     `json:"storage_disk"`
	StorageKey    string     `json:"storage_key"`
	Cols          int        `json:"cols"`
	Rows          int        `json:"rows"`
	Orientation   string     `json:"orientation"`
	OffsetLayout  string     `json:"offset_layout"`
	ApothemMeters float64    `json:"apothem_meters"`
	WrapX         bool       `json:"wrap_x" db:",default"`
	WrapY         bool       `json:"wrap_y" db:",default"`
	FileBytes     int64      `json:"file_bytes" db:",default"`
	SyncedAt      *time.Time `json:"synced_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

func ViewMapDocument(doc *MapDocument) auth.Ability[User] {
	return func(_ context.Context, user *User) error {
		if user.ID != doc.UserID {
			return auth.DenyAsNotFound()
		}

		return nil
	}
}

func UpdateMapDocument(doc *MapDocument) auth.Ability[User] {
	return func(_ context.Context, user *User) error {
		if user.ID != doc.UserID {
			return auth.DenyAsNotFound()
		}

		return nil
	}
}

func DeleteMapDocument(doc *MapDocument) auth.Ability[User] {
	return func(_ context.Context, user *User) error {
		if user.ID != doc.UserID {
			return auth.DenyAsNotFound()
		}

		return nil
	}
}
