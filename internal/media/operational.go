package media

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"
)

const storageProbeKey = ".storage-check"

func (s *Service) CheckStorage(ctx context.Context) error {
	for _, store := range s.stores {
		check, cancel := context.WithTimeout(ctx, 20*time.Second)
		err := checkStorage(check, store)
		cancel()
		if err != nil {
			return err
		}
	}
	return nil
}

func checkStorage(ctx context.Context, store objectStorage) (err error) {
	// The reserved key can be cleaned after a crash without touching user objects.
	const value = "cricidev storage check"
	if err := store.remove(ctx, storageProbeKey); err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		err = errors.Join(err, store.remove(cleanup, storageProbeKey))
	}()
	if err := store.put(ctx, storageProbeKey, strings.NewReader(value), int64(len(value))); err != nil {
		return err
	}
	reader, err := store.open(ctx, storageProbeKey)
	if err != nil {
		return err
	}
	read, err := io.ReadAll(io.LimitReader(reader, int64(len(value)+1)))
	if err := errors.Join(err, reader.Close()); err != nil {
		return err
	}
	if string(read) != value {
		return errors.New("os dados lidos do armazenamento divergem da verificação")
	}
	return nil
}
