package shortcuts

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"gogsp/internal/store"
)

type fakePrompter struct {
	bindCalls      int
	configureCalls int
	bindResult     []store.Shortcut
	bindErr        error
	configureErr   error
	lastOffered    []store.Shortcut
	lastSaved      []store.Shortcut
	lastApp        string
	edit           func([]store.Shortcut) []store.Shortcut
}

func (p *fakePrompter) Bind(appID string, offered []store.Shortcut) ([]store.Shortcut, error) {
	p.bindCalls++
	p.lastApp = appID
	p.lastOffered = offered
	if p.bindErr != nil {
		return nil, p.bindErr
	}
	if p.bindResult != nil {
		return p.bindResult, nil
	}
	if p.edit != nil {
		return p.edit(offered), nil
	}
	return offered, nil
}

func (p *fakePrompter) Configure(appID string, saved []store.Shortcut) ([]store.Shortcut, error) {
	p.configureCalls++
	p.lastApp = appID
	p.lastSaved = saved
	if p.configureErr != nil {
		return nil, p.configureErr
	}
	if p.edit != nil {
		return p.edit(saved), nil
	}
	return saved, nil
}

func newTestManager(t *testing.T) (*Manager, *store.Store, *fakePrompter) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "shortcuts.json"))
	if err != nil {
		t.Fatal(err)
	}
	m := New(st)
	p := &fakePrompter{}
	m.SetPrompter(p)
	return m, st, p
}

func TestBindNewPromptsAndSaves(t *testing.T) {
	m, st, p := newTestManager(t)
	got, err := m.Bind("app", []Request{
		{ID: "talk", Description: "Push to talk", Preferred: []string{"<ctrl><alt>m"}},
		{ID: "show", Description: "Show window", Preferred: []string{"CTRL+SHIFT+k"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.bindCalls != 1 || p.lastApp != "app" {
		t.Fatalf("prompter calls = %d for %q, want 1 for app", p.bindCalls, p.lastApp)
	}
	want := []store.Shortcut{
		{ID: "talk", Description: "Push to talk", Shortcuts: []string{"<Control><Alt>m"}},
		{ID: "show", Description: "Show window", Shortcuts: []string{"<Control><Shift>k"}},
	}
	if !reflect.DeepEqual(p.lastOffered, want) {
		t.Errorf("offered = %+v, want %+v", p.lastOffered, want)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Bind() = %+v, want %+v", got, want)
	}
	saved, _ := st.App("app")
	if !reflect.DeepEqual(saved.Shortcuts, want) {
		t.Errorf("saved = %+v, want %+v", saved.Shortcuts, want)
	}
}

func TestBindExistingSkipsPrompt(t *testing.T) {
	m, st, p := newTestManager(t)
	if err := st.SetShortcuts("app", []store.Shortcut{
		{ID: "talk", Description: "Old", Shortcuts: []string{"<Control>m"}},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := m.Bind("app", []Request{
		{ID: "talk", Description: "New description", Preferred: []string{"<Alt>x"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.bindCalls != 0 {
		t.Errorf("prompter called %d times, want 0", p.bindCalls)
	}
	want := []store.Shortcut{{ID: "talk", Description: "New description", Shortcuts: []string{"<Control>m"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Bind() = %+v, want %+v", got, want)
	}
	saved, _ := st.App("app")
	if !reflect.DeepEqual(saved.Shortcuts, want) {
		t.Errorf("saved = %+v, want %+v", saved.Shortcuts, want)
	}
}

func TestBindExistingAndNewOffersBoth(t *testing.T) {
	m, st, p := newTestManager(t)
	if err := st.SetShortcuts("app", []store.Shortcut{
		{ID: "talk", Description: "Talk", Shortcuts: []string{"<Control>m"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Bind("app", []Request{
		{ID: "talk", Description: "Talk"},
		{ID: "mute", Description: "Mute", Preferred: []string{"<Super>space"}},
	}); err != nil {
		t.Fatal(err)
	}
	if p.bindCalls != 1 {
		t.Fatalf("prompter called %d times, want 1", p.bindCalls)
	}
	want := []store.Shortcut{
		{ID: "talk", Description: "Talk", Shortcuts: []string{"<Control>m"}},
		{ID: "mute", Description: "Mute", Shortcuts: []string{"<Super>space"}},
	}
	if !reflect.DeepEqual(p.lastOffered, want) {
		t.Errorf("offered = %+v, want %+v", p.lastOffered, want)
	}
}

func TestBindDeniedKeepsStore(t *testing.T) {
	m, st, p := newTestManager(t)
	p.bindErr = ErrDenied
	_, err := m.Bind("app", []Request{{ID: "talk", Description: "Talk"}})
	if !errors.Is(err, ErrDenied) {
		t.Fatalf("Bind() error = %v, want ErrDenied", err)
	}
	if _, ok := st.App("app"); ok {
		t.Error("denied bind stored shortcuts")
	}
}

func TestBindIgnoresInvalidPreferredAndDuplicates(t *testing.T) {
	m, _, p := newTestManager(t)
	if _, err := m.Bind("app", []Request{
		{ID: "one", Description: "One", Preferred: []string{"<Mod2>x", "<fake>a", "CTRL+k"}},
		{ID: "one", Description: "Duplicate"},
		{ID: "", Description: "Empty ID"},
	}); err != nil {
		t.Fatal(err)
	}
	want := []store.Shortcut{{ID: "one", Description: "One", Shortcuts: []string{"<Control>k"}}}
	if !reflect.DeepEqual(p.lastOffered, want) {
		t.Errorf("offered = %+v, want %+v", p.lastOffered, want)
	}
}

func TestConfigure(t *testing.T) {
	m, st, p := newTestManager(t)
	got, err := m.Configure("app")
	if err != nil || len(got) != 0 || p.configureCalls != 0 {
		t.Fatalf("Configure(unknown) = %v, %v, calls %d", got, err, p.configureCalls)
	}

	saved := []store.Shortcut{{ID: "talk", Description: "Talk", Shortcuts: []string{"<Control>m"}}}
	if err := st.SetShortcuts("app", saved); err != nil {
		t.Fatal(err)
	}
	p.edit = func(ss []store.Shortcut) []store.Shortcut {
		ss[0].Shortcuts = []string{"<Alt>t"}
		return ss
	}
	got, err = m.Configure("app")
	if err != nil {
		t.Fatal(err)
	}
	if p.configureCalls != 1 {
		t.Errorf("Configure calls = %d, want 1", p.configureCalls)
	}
	want := []store.Shortcut{{ID: "talk", Description: "Talk", Shortcuts: []string{"<Alt>t"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Configure() = %+v, want %+v", got, want)
	}
	after, _ := st.App("app")
	if !reflect.DeepEqual(after.Shortcuts, want) {
		t.Errorf("saved = %+v, want %+v", after.Shortcuts, want)
	}

	p.configureErr = ErrDenied
	if _, err := m.Configure("app"); !errors.Is(err, ErrDenied) {
		t.Errorf("Configure() error = %v, want ErrDenied", err)
	}
}

func TestSetShortcutRebinds(t *testing.T) {
	m, st, _ := newTestManager(t)
	if err := st.SetShortcuts("app", []store.Shortcut{
		{ID: "one", Description: "One", Shortcuts: []string{"<Control>1"}},
		{ID: "two", Description: "Two"},
	}); err != nil {
		t.Fatal(err)
	}
	var reboundApp string
	var rebound []store.Shortcut
	rebinds := 0
	m.SetRebind(func(appID string, shortcuts []store.Shortcut) {
		rebinds++
		reboundApp = appID
		rebound = shortcuts
	})
	changes := 0
	m.SetOnChange(func() { changes++ })

	if err := m.SetShortcut("app", "one", "Alt+T"); err != nil {
		t.Fatal(err)
	}
	if rebinds != 1 || reboundApp != "app" {
		t.Fatalf("rebind calls = %d for %q, want 1 for app", rebinds, reboundApp)
	}
	want := []store.Shortcut{
		{ID: "one", Description: "One", Shortcuts: []string{"<Alt>t"}},
		{ID: "two", Description: "Two"},
	}
	if !reflect.DeepEqual(rebound, want) {
		t.Errorf("rebound = %+v, want %+v", rebound, want)
	}
	if changes != 0 {
		t.Errorf("onChange called %d times by SetShortcut, want 0", changes)
	}

	if err := m.SetShortcut("app", "one", ""); err != nil {
		t.Fatal(err)
	}
	if len(rebound[0].Shortcuts) != 0 {
		t.Errorf("cleared shortcut = %v, want empty", rebound[0].Shortcuts)
	}

	if err := m.SetShortcut("app", "one", "<bad"); err == nil {
		t.Error("SetShortcut accepted an invalid accelerator")
	}
	if err := m.SetShortcut("app", "missing", "Alt+X"); !errors.Is(err, store.ErrUnknownShortcut) {
		t.Errorf("SetShortcut(unknown shortcut) = %v", err)
	}
}

func TestDeleteApp(t *testing.T) {
	m, st, _ := newTestManager(t)
	if err := st.SetShortcuts("app", []store.Shortcut{{ID: "one"}}); err != nil {
		t.Fatal(err)
	}
	rebinds := 0
	var rebound []store.Shortcut
	m.SetRebind(func(appID string, shortcuts []store.Shortcut) {
		rebinds++
		rebound = shortcuts
	})
	changes := 0
	m.SetOnChange(func() { changes++ })

	if err := m.DeleteApp("app"); err != nil {
		t.Fatal(err)
	}
	if rebinds != 1 || len(rebound) != 0 {
		t.Errorf("rebind calls = %d, shortcuts = %+v, want 1 and empty", rebinds, rebound)
	}
	if changes != 1 {
		t.Errorf("onChange calls = %d, want 1", changes)
	}
	if _, ok := st.App("app"); ok {
		t.Error("app still in store")
	}
}
