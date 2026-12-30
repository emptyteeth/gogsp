package main

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"gogsp/internal/shortcuts"
	"gogsp/internal/store"
)

func waitPrompt(t *testing.T, p *prompt) promptResult {
	t.Helper()
	select {
	case res := <-p.result:
		return res
	default:
		t.Fatal("prompt did not finish")
		return promptResult{}
	}
}

func TestPromptBindAccept(t *testing.T) {
	p := newPrompt(promptBind, "com.example.App", []store.Shortcut{
		{ID: "talk", Description: "Push to talk", Shortcuts: []string{"<Control><Alt>m"}},
		{ID: "mute", Description: "Mute"},
	})
	tt := ui.NewTester(p.view, 560, float32(promptHeight(2)))
	if !tt.HasText("Push to talk") || !tt.HasText("Mute") || !tt.HasText("Add") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	if err := tt.Click("Add"); err != nil {
		t.Fatal(err)
	}
	res := waitPrompt(t, p)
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

func TestPromptBindRecord(t *testing.T) {
	p := newPrompt(promptBind, "com.example.App", []store.Shortcut{
		{ID: "mute", Description: "Mute", Shortcuts: []string{"<Control>m"}},
	})
	tt := ui.NewTester(p.view, 560, float32(promptHeight(1)))
	if err := tt.Click("Mute"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyK)
	if err := tt.Click("Add"); err != nil {
		t.Fatal(err)
	}
	res := waitPrompt(t, p)
	if res.err != nil {
		t.Fatal(res.err)
	}
	if got := res.shortcuts[0].Shortcuts; len(got) != 1 || got[0] != "<Control><Alt>k" {
		t.Errorf("recorded = %v, want [<Control><Alt>k]", got)
	}
}

func TestPromptCancel(t *testing.T) {
	p := newPrompt(promptBind, "com.example.App", []store.Shortcut{{ID: "mute", Description: "Mute"}})
	tt := ui.NewTester(p.view, 560, float32(promptHeight(1)))
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if res := waitPrompt(t, p); !errors.Is(res.err, shortcuts.ErrDenied) {
		t.Errorf("err = %v, want ErrDenied", res.err)
	}

	p = newPrompt(promptBind, "com.example.App", []store.Shortcut{{ID: "mute", Description: "Mute"}})
	tt = ui.NewTester(p.view, 560, float32(promptHeight(1)))
	tt.Key(0, ui.KeyEscape)
	if res := waitPrompt(t, p); !errors.Is(res.err, shortcuts.ErrDenied) {
		t.Errorf("escape err = %v, want ErrDenied", res.err)
	}
}

func TestPromptUnparseablePreserved(t *testing.T) {
	p := newPrompt(promptConfigure, "com.example.App", []store.Shortcut{
		{ID: "media", Description: "Media key", Shortcuts: []string{"XF86AudioPlay"}},
	})
	tt := ui.NewTester(p.view, 560, float32(promptHeight(1)))
	if !tt.HasText("Current: XF86AudioPlay") {
		t.Errorf("texts = %q", tt.Texts())
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	res := waitPrompt(t, p)
	if res.err != nil {
		t.Fatal(res.err)
	}
	if got := res.shortcuts[0].Shortcuts; len(got) != 1 || got[0] != "XF86AudioPlay" {
		t.Errorf("preserved = %v, want [XF86AudioPlay]", got)
	}
}
