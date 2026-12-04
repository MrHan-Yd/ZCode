package platform

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"zcode-native/internal/contracts"
)

func TestSettingsPreferencesAtomicRoundtripAndCancellation(t *testing.T) {
	root := t.TempDir()
	s, err := NewFileClientPreferenceStore(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p, err := s.Load(ctx)
	if err != nil || p != contracts.DefaultClientPreferences() {
		t.Fatal(p, err)
	}
	p.NotificationEnabled = false
	p.Theme = "zai-light"
	if err = s.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	s2, _ := NewFileClientPreferenceStore(root)
	got, err := s2.Load(ctx)
	if err != nil || got != p {
		t.Fatal(got, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if s.Save(canceled, contracts.DefaultClientPreferences()) == nil {
		t.Fatal("canceled save accepted")
	}
	got, _ = s.Load(ctx)
	if got != p {
		t.Fatal("cancel overwrote preferences")
	}
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) != ".json" {
			t.Errorf("temporary file leaked: %s", path)
		}
		return err
	})
	if _, err := NewFileClientPreferenceStore(""); err == nil {
		t.Fatal("empty root accepted")
	}
}
