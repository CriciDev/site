package analytics

import (
	"context"

	migrations "cricidev/site/db"
)

func (s *Store) Migrate(ctx context.Context) error {
	return migrations.ApplyLegacy(ctx, s.db)
}
