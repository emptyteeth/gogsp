package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestOpenMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "shortcuts.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Apps(); len(got) != 0 {
		t.Fatalf("Apps() = %v, want empty", got)
	}
}

func TestOpenInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shortcuts.json")
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("Open() succeeded on invalid JSON")
	}
}

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "shortcuts.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []Shortcut{
		{ID: "push-to-talk", Description: "Push to talk", Shortcuts: []string{"<Control><Alt>m"}},
		{ID: "toggle", Description: "Toggle window", Shortcuts: []string{"<Super>space"}},
	}
	if err := s.SetShortcuts("com.example.App", want); err != nil {
		t.Fatal(err)
	}
	if err := s.SetShortcuts("com.example.Other", nil); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reopened.App("com.example.App")
	if !ok {
		t.Fatal("App() did not find the saved app")
	}
	if !reflect.DeepEqual(got.Shortcuts, want) {
		t.Errorf("shortcuts = %+v, want %+v", got.Shortcuts, want)
	}
	if apps := reopened.Apps(); len(apps) != 2 {
		t.Errorf("Apps() has %d entries, want 2", len(apps))
	}
}

func TestSetShortcut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shortcuts.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetShortcut("missing", "id", nil); !errors.Is(err, ErrUnknownApp) {
		t.Errorf("SetShortcut(unknown app) = %v, want ErrUnknownApp", err)
	}
	if err := s.SetShortcuts("app", []Shortcut{{ID: "one"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetShortcut("app", "missing", nil); !errors.Is(err, ErrUnknownShortcut) {
		t.Errorf("SetShortcut(unknown shortcut) = %v, want ErrUnknownShortcut", err)
	}
	if err := s.SetShortcut("app", "one", []string{"<Control>k"}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.App("app")
	if !reflect.DeepEqual(got.Shortcuts[0].Shortcuts, []string{"<Control>k"}) {
		t.Errorf("shortcuts = %v, want [<Control>k]", got.Shortcuts[0].Shortcuts)
	}
}

func TestDeleteApp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shortcuts.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetShortcuts("app", []Shortcut{{ID: "one"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteApp("missing"); !errors.Is(err, ErrUnknownApp) {
		t.Errorf("DeleteApp(unknown) = %v, want ErrUnknownApp", err)
	}
	if err := s.DeleteApp("app"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.App("app"); ok {
		t.Error("app is still present after DeleteApp")
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reopened.App("app"); ok {
		t.Error("deleted app came back after reopening")
	}
}

func TestCopiesAreIsolated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shortcuts.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetShortcuts("app", []Shortcut{{ID: "one", Shortcuts: []string{"<Control>k"}}}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.App("app")
	got.Shortcuts[0].Shortcuts[0] = "mutated"
	apps := s.Apps()
	apps[0].ID = "mutated"
	again, _ := s.App("app")
	if again.ID != "app" || again.Shortcuts[0].Shortcuts[0] != "<Control>k" {
		t.Errorf("store was mutated through a copy: %+v", again)
	}
}

func TestDefaultPath(t *testing.T) {
	t.Setenv("GOGSP_CONFIG", "/tmp/custom.json")
	if p, err := DefaultPath(); err != nil || p != "/tmp/custom.json" {
		t.Errorf("DefaultPath() = %q, %v", p, err)
	}
	t.Setenv("GOGSP_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg")
	if p, err := DefaultPath(); err != nil || p != filepath.Join("/tmp/xdg", "gogsp", "shortcuts.json") {
		t.Errorf("DefaultPath() = %q, %v", p, err)
	}
}
