package backup

import (
	"context"
	"database/sql"
	"io"

	"cricidev/site/internal/media"
)

func MediaStorage(service *media.Service) Storage {
	return Storage{
		Inventory: func(ctx context.Context, db *sql.DB) ([]Object, error) {
			objects, err := media.Inventory(ctx, db)
			result := make([]Object, len(objects))
			for i, object := range objects {
				result[i] = Object(object)
			}
			return result, err
		},
		Lock:    service.LockSnapshot,
		Isolate: service.CheckRestoreIsolation,
		Open: func(ctx context.Context, object Object) (io.ReadCloser, error) {
			return service.OpenObject(ctx, media.Object(object))
		},
		Put: func(ctx context.Context, object Object, input io.Reader) error {
			return service.PutObject(ctx, media.Object(object), input)
		},
		Delete: func(ctx context.Context, object Object) error {
			return service.DeleteObject(ctx, media.Object(object))
		},
		Rebind: service.RebindRestoredDB,
	}
}
