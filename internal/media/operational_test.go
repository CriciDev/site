package media

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckStorageCleansProbe(t *testing.T) {
	dir := t.TempDir()
	svc, err := New(t.Context(), nil, Config{LocalDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, storageProbeKey), []byte("probe anterior"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := svc.CheckStorage(t.Context()); err != nil {
		t.Fatal(err)
	}
	items, err := os.ReadDir(dir)
	if err != nil || len(items) != 0 {
		t.Fatalf("a verificação deixou arquivos: %v, %v", items, err)
	}
	if err := os.Rename(dir, filepath.Join(t.TempDir(), "offline")); err != nil {
		t.Fatal(err)
	}
	if err := svc.CheckStorage(t.Context()); err == nil {
		t.Fatal("o volume ausente deveria ser sinalizado")
	}
}
