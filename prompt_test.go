package main

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"gogsp/internal/shortcuts"
	"gogsp/internal/store"
)

func waitConfigure(t *testing.T, p *configurePrompt) configureResult {
	t.Helper()
	select {
	case res := <-p.result:
		return res
	default:
		t.Fatal("prompt did not finish")
		return configureResult{}
	}
}

func waitConflict(t *testing.T, p *conflictPrompt) error {
	t.Helper()
	select {
	case err := <-p.result:
		return err
	default:
		t.Fatal("prompt did not finish")
		return nil
	}
}

func TestConfigurePromptAccept(t *testing.T) {
	p := newConfigurePrompt("com.example.App", []store.Shortcut{
		{ID: "talk", Description: "Push to talk", Shortcuts: []string{"<Control><Alt>m"}},
		{ID: "mute", Description: "Mute"},
	})
	tt := ui.NewTester(p.view, 560, float32(promptHeight(2)))
	if !tt.HasText("Push to talk") || !tt.HasText("Mute") || !tt.HasText("Save") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	res := waitConfigure(t, p)
	if res.err != nil {
		t.Fatal(res.err)
	}
	if len(res.shortcuts) != 2 {
		t.Fatalf("shortcuts = %+v", res.shortcuts)
	}
	if res.shortcuts[0].ID != "talk" || res.shortcuts[0].Shortcuts[0] != "<Control><Alt>m" {
		t.Errorf("talk = %+v", res.shortcuts[0])
	}
	if len(res.shortcuts[1].Shortcuts) != 0 {
		t.Errorf("mute = %+v, want no keys", res.shortcuts[1])
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestConfigurePromptRecord(t *testing.T) {
	p := newConfigurePrompt("com.example.App", []store.Shortcut{
		{ID: "mute", Description: "Mute", Shortcuts: []string{"<Control>m"}},
	})
	tt := ui.NewTester(p.view, 560, float32(promptHeight(1)))
	if err := tt.Click("Mute"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyK)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	res := waitConfigure(t, p)
	if res.err != nil {
		t.Fatal(res.err)
	}
	if got := res.shortcuts[0].Shortcuts; len(got) != 1 || got[0] != "<Control><Alt>k" {
		t.Errorf("recorded = %v, want [<Control><Alt>k]", got)
	}
}

func TestConfigurePromptCancel(t *testing.T) {
	p := newConfigurePrompt("com.example.App", []store.Shortcut{{ID: "mute", Description: "Mute"}})
	tt := ui.NewTester(p.view, 560, float32(promptHeight(1)))
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if res := waitConfigure(t, p); !errors.Is(res.err, shortcuts.ErrDenied) {
		t.Errorf("err = %v, want ErrDenied", res.err)
	}

	p = newConfigurePrompt("com.example.App", []store.Shortcut{{ID: "mute", Description: "Mute"}})
	tt = ui.NewTester(p.view, 560, float32(promptHeight(1)))
	tt.Key(0, ui.KeyEscape)
	if res := waitConfigure(t, p); !errors.Is(res.err, shortcuts.ErrDenied) {
		t.Errorf("escape err = %v, want ErrDenied", res.err)
	}
}

func TestConfigurePromptUnparseablePreserved(t *testing.T) {
	p := newConfigurePrompt("com.example.App", []store.Shortcut{
		{ID: "media", Description: "Media key", Shortcuts: []string{"XF86AudioPlay"}},
	})
	tt := ui.NewTester(p.view, 560, float32(promptHeight(1)))
	if !tt.HasText("Current: XF86AudioPlay") {
		t.Errorf("texts = %q", tt.Texts())
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	res := waitConfigure(t, p)
	if res.err != nil {
		t.Fatal(res.err)
	}
	if got := res.shortcuts[0].Shortcuts; len(got) != 1 || got[0] != "XF86AudioPlay" {
		t.Errorf("preserved = %v, want [XF86AudioPlay]", got)
	}
}

func TestConflictPromptReplace(t *testing.T) {
	p := newConflictPrompt("com.example.App", []shortcuts.Conflict{{
		AppID: "com.example.App", ShortcutID: "talk", Description: "Push to talk",
		Accelerator: "<Control><Alt>m",
		OwnerAppID:  "com.example.Other", OwnerShortcutID: "old", OwnerDescription: "Old action",
	}})
	tt := ui.NewTester(p.view, 560, float32(promptHeight(1)))
	for _, want := range []string{"Ctrl+Alt+M", "Requested by com.example.App — Push to talk", "Currently used by com.example.Other — Old action", "Replace"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in texts %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Replace"); err != nil {
		t.Fatal(err)
	}
	if err := waitConflict(t, p); err != nil {
		t.Errorf("Replace returned %v, want nil", err)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestConflictPromptCancel(t *testing.T) {
	conflicts := []shortcuts.Conflict{{
		AppID: "app", ShortcutID: "talk", Accelerator: "<Control><Alt>m",
		OwnerAppID: "other", OwnerShortcutID: "old",
	}}
	p := newConflictPrompt("app", conflicts)
	tt := ui.NewTester(p.view, 560, float32(promptHeight(1)))
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if err := waitConflict(t, p); !errors.Is(err, shortcuts.ErrDenied) {
		t.Errorf("err = %v, want ErrDenied", err)
	}

	p = newConflictPrompt("app", conflicts)
	tt = ui.NewTester(p.view, 560, float32(promptHeight(1)))
	tt.Key(0, ui.KeyEscape)
	if err := waitConflict(t, p); !errors.Is(err, shortcuts.ErrDenied) {
		t.Errorf("escape err = %v, want ErrDenied", err)
	}
}
