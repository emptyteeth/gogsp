// Package shortcuts holds the logic behind the Global Shortcuts provider:
// merging app requests with saved shortcuts, asking the user to confirm or
// configure them, persisting the result, and telling the portal about changes.
package shortcuts

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"gogsp/internal/accel"
	"gogsp/internal/store"
)

// ErrDenied is returned when the user declined a confirmation or configuration
// dialog.
var ErrDenied = errors.New("shortcuts: denied by user")

// Request is one shortcut an app asked to bind.
type Request struct {
	ID          string
	Description string
	// Preferred are accelerators the app suggested, in GNOME or portal form.
	Preferred []string
}

// Prompter shows the user a confirmation or configuration dialog.
type Prompter interface {
	// Bind asks the user to confirm shortcuts an app requested. It returns
	// the shortcuts to store, or ErrDenied when the user cancels.
	Bind(appID string, offered []store.Shortcut) ([]store.Shortcut, error)
	// Configure lets the user edit shortcuts saved for an app.
	Configure(appID string, saved []store.Shortcut) ([]store.Shortcut, error)
}

// Manager coordinates the store, the user prompts and the portal.
type Manager struct {
	mu       sync.Mutex
	store    *store.Store
	prompter Prompter
	rebind   func(appID string, shortcuts []store.Shortcut)
	onChange func()
}

// New returns a Manager backed by st.
func New(st *store.Store) *Manager {
	return &Manager{store: st}
}

// SetPrompter sets the Prompter used for confirmation and configuration.
func (m *Manager) SetPrompter(p Prompter) {
	m.mu.Lock()
	m.prompter = p
	m.mu.Unlock()
}

// SetRebind sets the function called when the user changes shortcuts in the
// app's own interface, so the portal can update running apps.
func (m *Manager) SetRebind(fn func(appID string, shortcuts []store.Shortcut)) {
	m.mu.Lock()
	m.rebind = fn
	m.mu.Unlock()
}

// SetOnChange sets the function called after apps or their shortcuts change
// through Bind, Configure or DeleteApp.
func (m *Manager) SetOnChange(fn func()) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

// Apps returns all stored apps and shortcuts.
func (m *Manager) Apps() []store.App {
	return m.store.Apps()
}

// Bind handles a BindShortcuts request. Known shortcuts keep their saved keys;
// new ones use the app's preferred trigger until the user confirms them.
func (m *Manager) Bind(appID string, requests []Request) ([]store.Shortcut, error) {
	saved, _ := m.store.App(appID)

	offer := make([]store.Shortcut, 0, len(requests))
	seen := make(map[string]bool, len(requests))
	hasNew := false
	for _, req := range requests {
		if req.ID == "" || seen[req.ID] {
			continue
		}
		seen[req.ID] = true

		if i := slices.IndexFunc(saved.Shortcuts, func(sc store.Shortcut) bool { return sc.ID == req.ID }); i >= 0 {
			sc := cloneShortcut(saved.Shortcuts[i])
			if req.Description != "" {
				sc.Description = req.Description
			}
			offer = append(offer, sc)
			continue
		}

		hasNew = true
		sc := store.Shortcut{ID: req.ID, Description: req.Description}
		if trigger, ok := firstPreferred(req.Preferred); ok {
			sc.Shortcuts = []string{trigger}
		}
		offer = append(offer, sc)
	}

	if len(offer) == 0 {
		return []store.Shortcut{}, nil
	}
	if !hasNew {
		if err := m.saveIfChanged(appID, saved.Shortcuts, offer); err != nil {
			return nil, err
		}
		return cloneShortcuts(offer), nil
	}

	m.mu.Lock()
	prompter := m.prompter
	m.mu.Unlock()
	if prompter == nil {
		return nil, errors.New("shortcuts: no user interface available to confirm shortcuts")
	}

	result, err := prompter.Bind(appID, cloneShortcuts(offer))
	if err != nil {
		return nil, err
	}
	result = cloneShortcuts(result)
	if err := m.store.SetShortcuts(appID, result); err != nil {
		return nil, err
	}
	m.notifyChange()
	return cloneShortcuts(result), nil
}

// Configure handles a ConfigureShortcuts request for appID.
func (m *Manager) Configure(appID string) ([]store.Shortcut, error) {
	saved, ok := m.store.App(appID)
	if !ok || len(saved.Shortcuts) == 0 {
		return []store.Shortcut{}, nil
	}

	m.mu.Lock()
	prompter := m.prompter
	m.mu.Unlock()
	if prompter == nil {
		return nil, errors.New("shortcuts: no user interface available to configure shortcuts")
	}

	result, err := prompter.Configure(appID, cloneShortcuts(saved.Shortcuts))
	if err != nil {
		return nil, err
	}
	result = cloneShortcuts(result)
	if err := m.store.SetShortcuts(appID, result); err != nil {
		return nil, err
	}
	m.notifyChange()
	return cloneShortcuts(result), nil
}

// SetShortcut changes the accelerator of one saved shortcut, as the app's own
// configuration window does, and asks the portal to rebind the app's shortcuts.
// An empty accelerator clears the shortcut.
func (m *Manager) SetShortcut(appID, shortcutID, accelerator string) error {
	var accelerators []string
	if accelerator != "" {
		normalized, ok := accel.Normalize(accelerator)
		if !ok {
			return fmt.Errorf("shortcuts: invalid accelerator %q", accelerator)
		}
		accelerators = []string{normalized}
	}
	if err := m.store.SetShortcut(appID, shortcutID, accelerators); err != nil {
		return err
	}
	app, _ := m.store.App(appID)
	m.notifyRebind(appID, app.Shortcuts)
	return nil
}

// DeleteApp forgets an app and asks the portal to unbind its shortcuts.
func (m *Manager) DeleteApp(appID string) error {
	if err := m.store.DeleteApp(appID); err != nil {
		return err
	}
	m.notifyRebind(appID, nil)
	m.notifyChange()
	return nil
}

func (m *Manager) saveIfChanged(appID string, old, next []store.Shortcut) error {
	if sameShortcuts(old, next) {
		return nil
	}
	return m.store.SetShortcuts(appID, next)
}

func (m *Manager) notifyRebind(appID string, shortcuts []store.Shortcut) {
	m.mu.Lock()
	rebind := m.rebind
	m.mu.Unlock()
	if rebind == nil {
		return
	}
	rebind(appID, cloneShortcuts(shortcuts))
}

func (m *Manager) notifyChange() {
	m.mu.Lock()
	onChange := m.onChange
	m.mu.Unlock()
	if onChange != nil {
		onChange()
	}
}

func firstPreferred(preferred []string) (string, bool) {
	for _, p := range preferred {
		if normalized, ok := accel.Normalize(p); ok {
			return normalized, true
		}
	}
	return "", false
}

func sameShortcuts(a, b []store.Shortcut) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Description != b[i].Description || !slices.Equal(a[i].Shortcuts, b[i].Shortcuts) {
			return false
		}
	}
	return true
}

func cloneShortcut(sc store.Shortcut) store.Shortcut {
	sc.Shortcuts = slices.Clone(sc.Shortcuts)
	return sc
}

func cloneShortcuts(shortcuts []store.Shortcut) []store.Shortcut {
	out := make([]store.Shortcut, len(shortcuts))
	for i, sc := range shortcuts {
		out[i] = cloneShortcut(sc)
	}
	return out
}
