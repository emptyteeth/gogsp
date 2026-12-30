package shortcuts

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"gogsp/internal/store"
)

type fakePrompter struct {
	configureCalls int
	confirmCalls   int
	confirmErr     error
	lastConflicts  []Conflict
	lastApp        string
	lastSaved      []store.Shortcut
	edit           func([]store.Shortcut) []store.Shortcut
}

func (p *fakePrompter) ConfirmReplace(appID string, conflicts []Conflict) error {
	p.confirmCalls++
	p.lastApp = appID
	p.lastConflicts = conflicts
	return p.confirmErr
}

func (p *fakePrompter) Configure(appID string, saved []store.Shortcut) ([]store.Shortcut, error) {
	p.configureCalls++
	p.lastApp = appID
	p.lastSaved = saved
	if p.confirmErr != nil {
		return nil, p.confirmErr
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

func TestBindNewAutoAccepts(t *testing.T) {
	m, st, p := newTestManager(t)
	got, err := m.Bind("app", []Request{
		{ID: "talk", Description: "Push to talk", Preferred: []string{"<ctrl><alt>m"}},
		{ID: "show", Description: "Show window", Preferred: []string{"CTRL+SHIFT+k"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.confirmCalls != 0 || p.configureCalls != 0 {
		t.Fatalf("prompter called: confirm %d, configure %d; want none", p.confirmCalls, p.configureCalls)
	}
	want := []store.Shortcut{
		{ID: "talk", Description: "Push to talk", Shortcuts: []string{"<Control><Alt>m"}},
		{ID: "show", Description: "Show window", Shortcuts: []string{"<Control><Shift>k"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Bind() = %+v, want %+v", got, want)
	}
	saved, _ := st.App("app")
	if !reflect.DeepEqual(saved.Shortcuts, want) {
		t.Errorf("saved = %+v, want %+v", saved.Shortcuts, want)
	}
}

func TestBindNewWithoutPreferredAutoAccepts(t *testing.T) {
	m, st, p := newTestManager(t)
	got, err := m.Bind("app", []Request{{ID: "talk", Description: "Talk"}})
	if err != nil {
		t.Fatal(err)
	}
	if p.confirmCalls != 0 {
		t.Errorf("prompter called %d times, want 0", p.confirmCalls)
	}
	want := []store.Shortcut{{ID: "talk", Description: "Talk"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Bind() = %+v, want %+v", got, want)
	}
	if saved, _ := st.App("app"); !reflect.DeepEqual(saved.Shortcuts, want) {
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
	if p.confirmCalls != 0 {
		t.Errorf("prompter called %d times, want 0", p.confirmCalls)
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

func TestBindExistingAndNewKeepsSavedKeys(t *testing.T) {
	m, st, p := newTestManager(t)
	if err := st.SetShortcuts("app", []store.Shortcut{
		{ID: "talk", Description: "Talk", Shortcuts: []string{"<Control>m"}},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := m.Bind("app", []Request{
		{ID: "talk", Description: "Talk", Preferred: []string{"<Alt>x"}},
		{ID: "mute", Description: "Mute", Preferred: []string{"<Super>space"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.confirmCalls != 0 {
		t.Fatalf("prompter called %d times, want 0", p.confirmCalls)
	}
	want := []store.Shortcut{
		{ID: "talk", Description: "Talk", Shortcuts: []string{"<Control>m"}},
		{ID: "mute", Description: "Mute", Shortcuts: []string{"<Super>space"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Bind() = %+v, want %+v", got, want)
	}
}

func TestBindConflictReplace(t *testing.T) {
	m, st, p := newTestManager(t)
	if err := st.SetShortcuts("other", []store.Shortcut{
		{ID: "old", Description: "Old", Shortcuts: []string{"<ctrl><alt>m", "<Alt>o"}},
	}); err != nil {
		t.Fatal(err)
	}
	rebound := map[string][]store.Shortcut{}
	m.SetRebind(func(appID string, shortcuts []store.Shortcut) {
		rebound[appID] = shortcuts
	})
	changes := 0
	m.SetOnChange(func() { changes++ })

	got, err := m.Bind("app", []Request{
		{ID: "talk", Description: "Push to talk", Preferred: []string{"CTRL+ALT+m"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.confirmCalls != 1 || p.lastApp != "app" {
		t.Fatalf("confirm calls = %d for %q, want 1 for app", p.confirmCalls, p.lastApp)
	}
	wantConflicts := []Conflict{{
		AppID: "app", ShortcutID: "talk", Description: "Push to talk",
		Accelerator: "<Control><Alt>m",
		OwnerAppID:  "other", OwnerShortcutID: "old", OwnerDescription: "Old",
	}}
	if !reflect.DeepEqual(p.lastConflicts, wantConflicts) {
		t.Errorf("conflicts = %+v, want %+v", p.lastConflicts, wantConflicts)
	}

	wantNew := []store.Shortcut{{ID: "talk", Description: "Push to talk", Shortcuts: []string{"<Control><Alt>m"}}}
	if !reflect.DeepEqual(got, wantNew) {
		t.Errorf("Bind() = %+v, want %+v", got, wantNew)
	}
	if saved, _ := st.App("app"); !reflect.DeepEqual(saved.Shortcuts, wantNew) {
		t.Errorf("app saved = %+v, want %+v", saved.Shortcuts, wantNew)
	}
	wantOther := []store.Shortcut{{ID: "old", Description: "Old", Shortcuts: []string{"<Alt>o"}}}
	if saved, _ := st.App("other"); !reflect.DeepEqual(saved.Shortcuts, wantOther) {
		t.Errorf("other saved = %+v, want %+v", saved.Shortcuts, wantOther)
	}
	if !reflect.DeepEqual(rebound["other"], wantOther) {
		t.Errorf("rebound[other] = %+v, want %+v", rebound["other"], wantOther)
	}
	if _, ok := rebound["app"]; ok {
		t.Error("Bind rebounded the requesting app; the portal handles it")
	}
	if changes != 1 {
		t.Errorf("onChange calls = %d, want 1", changes)
	}
}

func TestBindConflictDeniedKeepsStore(t *testing.T) {
	m, st, p := newTestManager(t)
	if err := st.SetShortcuts("other", []store.Shortcut{
		{ID: "old", Description: "Old", Shortcuts: []string{"<Control><Alt>m"}},
	}); err != nil {
		t.Fatal(err)
	}
	p.confirmErr = ErrDenied
	rebinds := 0
	m.SetRebind(func(string, []store.Shortcut) { rebinds++ })

	if _, err := m.Bind("app", []Request{
		{ID: "talk", Description: "Talk", Preferred: []string{"<Control><Alt>m"}},
	}); !errors.Is(err, ErrDenied) {
		t.Fatalf("Bind() error = %v, want ErrDenied", err)
	}
	if _, ok := st.App("app"); ok {
		t.Error("denied bind stored shortcuts")
	}
	saved, _ := st.App("other")
	if len(saved.Shortcuts[0].Shortcuts) != 1 {
		t.Errorf("owner shortcut changed after denial: %+v", saved)
	}
	if rebinds != 0 {
		t.Errorf("rebind calls = %d, want 0", rebinds)
	}
}

func TestBindConflictWithSameAppShortcut(t *testing.T) {
	m, st, p := newTestManager(t)
	if err := st.SetShortcuts("app", []store.Shortcut{
		{ID: "old", Description: "Old", Shortcuts: []string{"<Control>k"}},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := m.Bind("app", []Request{
		{ID: "old", Description: "Old"},
		{ID: "new", Description: "New", Preferred: []string{"CTRL+k"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.confirmCalls != 1 || len(p.lastConflicts) != 1 || p.lastConflicts[0].OwnerAppID != "app" || p.lastConflicts[0].OwnerShortcutID != "old" {
		t.Fatalf("conflicts = %+v, calls = %d", p.lastConflicts, p.confirmCalls)
	}
	want := []store.Shortcut{
		{ID: "old", Description: "Old"},
		{ID: "new", Description: "New", Shortcuts: []string{"<Control>k"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Bind() = %+v, want %+v", got, want)
	}
	if saved, _ := st.App("app"); !reflect.DeepEqual(saved.Shortcuts, want) {
		t.Errorf("saved = %+v, want %+v", saved.Shortcuts, want)
	}
}

func TestBindIgnoresInvalidPreferredAndDuplicates(t *testing.T) {
	m, _, p := newTestManager(t)
	got, err := m.Bind("app", []Request{
		{ID: "one", Description: "One", Preferred: []string{"<Mod2>x", "<fake>a", "CTRL+k"}},
		{ID: "one", Description: "Duplicate"},
		{ID: "", Description: "Empty ID"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.confirmCalls != 0 {
		t.Errorf("confirm calls = %d, want 0", p.confirmCalls)
	}
	want := []store.Shortcut{{ID: "one", Description: "One", Shortcuts: []string{"<Control>k"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Bind() = %+v, want %+v", got, want)
	}
}

func TestConflictFor(t *testing.T) {
	m, st, _ := newTestManager(t)
	if err := st.SetShortcuts("app", []store.Shortcut{
		{ID: "one", Description: "One", Shortcuts: []string{"<Control>1"}},
		{ID: "two", Description: "Two", Shortcuts: []string{"<Alt>2"}},
	}); err != nil {
		t.Fatal(err)
	}
	if c := m.ConflictFor("app", "one", "Ctrl+1"); c != nil {
		t.Errorf("ConflictFor(self) = %+v, want nil", c)
	}
	c := m.ConflictFor("app", "two", "Ctrl+1")
	if c == nil || c.OwnerShortcutID != "one" || c.OwnerAppID != "app" || c.Accelerator != "<Control>1" {
		t.Errorf("ConflictFor = %+v", c)
	}
	if c := m.ConflictFor("app", "one", "Ctrl+9"); c != nil {
		t.Errorf("ConflictFor(free key) = %+v, want nil", c)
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

	p.confirmErr = ErrDenied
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
