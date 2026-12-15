package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createMapDocumentsTable(ctx context.Context) error {
	return schema.Create(ctx, "map_documents", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("slug").Unique()
		table.String("name")
		table.String("storage_disk")
		table.String("storage_key").Unique()
		table.Integer("cols")
		table.Integer("rows")
		table.String("orientation")
		table.String("offset_layout")
		table.Float("apothem_meters")
		table.Boolean("wrap_x").Default(false)
		table.Boolean("wrap_y").Default(false)
		table.BigInteger("file_bytes").Default(0)
		table.Timestamp("synced_at").Nullable()
		table.Timestamps()

		table.Index("user_id", "updated_at")
	})
}
