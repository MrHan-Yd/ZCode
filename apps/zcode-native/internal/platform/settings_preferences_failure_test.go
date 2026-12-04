package platform

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"zcode-native/internal/contracts"
)

func TestSettingsPreferencesRejectCorruptAndCleanupFailedRename(t *testing.T) {
	root := t.TempDir()
	store, _ := NewFileClientPreferenceStore(root)
	if err := os.MkdirAll(filepath.Dir(store.path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.path, []byte(`{"notificationEnabled":null}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(context.Background()); err == nil {
		t.Fatal("corrupt preference silently accepted")
	}
	if err := os.Remove(store.path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(store.path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), contracts.DefaultClientPreferences()); err == nil {
		t.Fatal("rename over directory accepted")
	}
	entries, err := os.ReadDir(filepath.Dir(store.path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != filepath.Base(store.path) {
			t.Fatal("failed save leaked temp", entry.Name())
		}
	}
}
