package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"gogsp/internal/store"
)

func newTestApp(t *testing.T, seed []store.App) (*App, *store.Store) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shortcuts.json")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, app := range seed {
		if err := st.SetShortcuts(app.ID, app.Shortcuts); err != nil {
			t.Fatal(err)
		}
	}
	a := newApp(st)
	a.onMain = func(fn func()) { fn() }
	return a, st
}

func TestConfigViewEmpty(t *testing.T) {
	a, _ := newTestApp(t, nil)
	tt := ui.NewTester(a.configView, 640, 560)
	if !tt.HasText("No apps have registered global shortcuts yet.") {
		t.Errorf("texts = %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestConfigViewRecordAndClear(t *testing.T) {
	a, st := newTestApp(t, []store.App{{
		ID: "com.example.App",
		Shortcuts: []store.Shortcut{
			{ID: "talk", Description: "Push to talk", Shortcuts: []string{"<Control><Alt>m"}},
		},
	}})
	tt := ui.NewTester(a.configView, 640, 560)
	if !tt.HasText("com.example.App") || !tt.HasText("Push to talk") {
		t.Fatalf("texts = %q", tt.Texts())
	}

	if err := tt.Click("Push to talk"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyK)
	saved, _ := st.App("com.example.App")
	if got := saved.Shortcuts[0].Shortcuts; len(got) != 1 || got[0] != "<Control><Alt>k" {
		t.Fatalf("after record: %v, want [<Control><Alt>k]", got)
	}

	if err := tt.Click("Push to talk"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyBackspace)
	saved, _ = st.App("com.example.App")
	if got := saved.Shortcuts[0].Shortcuts; len(got) != 0 {
		t.Fatalf("after clear: %v, want none", got)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestConfigViewRemove(t *testing.T) {
	a, st := newTestApp(t, []store.App{{
		ID:        "com.example.App",
		Shortcuts: []store.Shortcut{{ID: "talk", Description: "Push to talk"}},
	}})
	tt := ui.NewTester(a.configView, 640, 560)
	if err := tt.Click("Remove"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Remove shortcuts for “com.example.App”?") {
		t.Fatalf("alert not shown; texts = %q", tt.Texts())
	}
	if err := tt.Click("Remove"); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.App("com.example.App"); ok {
		t.Fatal("app still in store after removal")
	}
	if !tt.HasText("No apps have registered global shortcuts yet.") {
		t.Errorf("texts = %q after removal", tt.Texts())
	}
}

func TestConfigViewUnparseablePreservedUntilEdited(t *testing.T) {
	a, st := newTestApp(t, []store.App{{
		ID:        "com.example.App",
		Shortcuts: []store.Shortcut{{ID: "media", Description: "Media key", Shortcuts: []string{"XF86AudioPlay"}}},
	}})
	tt := ui.NewTester(a.configView, 640, 560)
	if !tt.HasText("Current: XF86AudioPlay") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	tt.Frame()
	saved, _ := st.App("com.example.App")
	if got := saved.Shortcuts[0].Shortcuts; len(got) != 1 || got[0] != "XF86AudioPlay" {
		t.Fatalf("unparseable shortcut was changed to %v", got)
	}
	if err := tt.Click("Media key"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyK)
	saved, _ = st.App("com.example.App")
	if got := saved.Shortcuts[0].Shortcuts; len(got) != 1 || got[0] != "<Control><Alt>k" {
		t.Fatalf("after record: %v, want [<Control><Alt>k]", got)
	}
}

func TestConfigViewRefusesConflictingShortcut(t *testing.T) {
	a, st := newTestApp(t, []store.App{
		{
			ID:        "com.example.App",
			Shortcuts: []store.Shortcut{{ID: "talk", Description: "Push to talk", Shortcuts: []string{"<Control><Alt>m"}}},
		},
		{
			ID:        "com.example.Other",
			Shortcuts: []store.Shortcut{{ID: "old", Description: "Old action", Shortcuts: []string{"<Control>k"}}},
		},
	})
	tt := ui.NewTester(a.configView, 640, 560)
	if err := tt.Click("Push to talk"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl, ui.KeyK)
	if saved, _ := st.App("com.example.App"); len(saved.Shortcuts[0].Shortcuts) != 1 || saved.Shortcuts[0].Shortcuts[0] != "<Control><Alt>m" {
		t.Fatalf("conflicting shortcut was saved: %+v", saved.Shortcuts[0])
	}
	if !tt.HasText("Used by com.example.Other — Old action") {
		t.Errorf("refusal not shown; texts = %q", tt.Texts())
	}
}
