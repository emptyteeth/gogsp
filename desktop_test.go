package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDisplayName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", home)
	t.Setenv("XDG_DATA_DIRS", filepath.Join(home, "system"))
	dir := filepath.Join(home, "applications")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := "[Desktop Entry]\nType=Application\nName[de]=Beispiel\nName=Example App\nExec=example\n"
	if err := os.WriteFile(filepath.Join(dir, "com.example.App.desktop"), []byte(entry), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := displayName("com.example.App"); got != "Example App" {
		t.Errorf("displayName() = %q, want Example App", got)
	}
	if got := displayName("com.example.Unknown"); got != "com.example.Unknown" {
		t.Errorf("displayName(unknown) = %q, want app id", got)
	}
	if got := displayName(""); got != "" {
		t.Errorf("displayName(\"\") = %q, want empty", got)
	}
}
