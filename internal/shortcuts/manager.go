// Package shortcuts holds the logic behind the Global Shortcuts provider:
// merging app requests with saved shortcuts, resolving conflicts with existing
// bindings, persisting the result, and telling the portal about changes.
package shortcuts

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"gogsp/internal/accel"
	"gogsp/internal/store"
)

// ErrDenied is returned when the user declined a conflict or configuration
// dialog.
var ErrDenied = errors.New("shortcuts: denied by user")

// Request is one shortcut an app asked to bind.
type Request struct {
	ID          string
	Description string
	// Preferred are accelerators the app suggested, in GNOME or portal form.
	Preferred []string
}

// Conflict describes a requested accelerator that is already assigned to
// another saved shortcut.
type Conflict struct {
	AppID            string // app requesting the shortcut
	ShortcutID       string // requesting shortcut ID
	Description      string // requesting shortcut description
	Accelerator      string // normalized GNOME accelerator
	OwnerAppID       string
	OwnerShortcutID  string
	OwnerDescription string
}

// Prompter shows the user configuration and conflict dialogs.
type Prompter interface {
	// Configure lets the user edit shortcuts saved for an app.
	Configure(appID string, saved []store.Shortcut) ([]store.Shortcut, error)
	// ConfirmReplace asks the user whether to replace existing shortcuts that
	// conflict with requested ones. It returns nil to replace, or ErrDenied
	// when the user cancels.
	ConfirmReplace(appID string, conflicts []Conflict) error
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

// SetPrompter sets the Prompter used for conflict and configuration dialogs.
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

// Bind handles a BindShortcuts request. Known shortcuts keep their saved keys,
// and new ones are accepted silently using the app's preferred trigger. When a
// new accelerator conflicts with an existing saved shortcut, the user is asked
// whether to replace the existing binding or cancel the request.
func (m *Manager) Bind(appID string, requests []Request) ([]store.Shortcut, error) {
	saved, _ := m.store.App(appID)

	offer := make([]store.Shortcut, 0, len(requests))
	var newIndices []int
	seen := make(map[string]bool, len(requests))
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

		sc := store.Shortcut{ID: req.ID, Description: req.Description}
		if trigger, ok := firstPreferred(req.Preferred); ok {
			sc.Shortcuts = []string{trigger}
		}
		newIndices = append(newIndices, len(offer))
		offer = append(offer, sc)
	}

	if len(offer) == 0 {
		return []store.Shortcut{}, nil
	}
	if len(newIndices) == 0 {
		if err := m.saveIfChanged(appID, saved.Shortcuts, offer); err != nil {
			return nil, err
		}
		return cloneShortcuts(offer), nil
	}

	conflicts := m.bindConflicts(appID, offer, newIndices)
	cleared := make(map[string][]store.Shortcut) // other apps with conflicting keys cleared
	if len(conflicts) > 0 {
		m.mu.Lock()
		prompter := m.prompter
		m.mu.Unlock()
		if prompter == nil {
			return nil, errors.New("shortcuts: no user interface available to resolve shortcut conflicts")
		}
		if err := prompter.ConfirmReplace(appID, conflicts); err != nil {
			return nil, err
		}

		// Clear conflicting accelerators of other apps and of the same app's
		// kept shortcuts.
		otherClears := map[string]map[string]map[string]bool{} // appID -> shortcutID -> accel
		for _, c := range conflicts {
			if c.OwnerAppID == appID {
				clearAccel(&offer, c.OwnerShortcutID, c.Accelerator)
				continue
			}
			if otherClears[c.OwnerAppID] == nil {
				otherClears[c.OwnerAppID] = map[string]map[string]bool{}
			}
			if otherClears[c.OwnerAppID][c.OwnerShortcutID] == nil {
				otherClears[c.OwnerAppID][c.OwnerShortcutID] = map[string]bool{}
			}
			otherClears[c.OwnerAppID][c.OwnerShortcutID][c.Accelerator] = true
		}
		for ownerAppID, byShortcut := range otherClears {
			app, ok := m.store.App(ownerAppID)
			if !ok {
				continue
			}
			changed := false
			for i := range app.Shortcuts {
				clear := byShortcut[app.Shortcuts[i].ID]
				if len(clear) == 0 {
					continue
				}
				kept := app.Shortcuts[i].Shortcuts[:0]
				for _, a := range app.Shortcuts[i].Shortcuts {
					if clear[normalizeAccel(a)] {
						changed = true
						continue
					}
					kept = append(kept, a)
				}
				app.Shortcuts[i].Shortcuts = slices.Clone(kept)
			}
			if !changed {
				continue
			}
			if err := m.store.SetShortcuts(ownerAppID, app.Shortcuts); err != nil {
				return nil, err
			}
			cleared[ownerAppID] = app.Shortcuts
		}
	}

	if err := m.store.SetShortcuts(appID, offer); err != nil {
		return nil, err
	}
	for ownerAppID, shortcuts := range cleared {
		m.notifyRebind(ownerAppID, shortcuts)
	}
	m.notifyChange()
	return cloneShortcuts(offer), nil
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

// ConflictFor reports the saved shortcut that already uses accelerator,
// ignoring shortcutID of appID itself. It returns nil when there is none.
func (m *Manager) ConflictFor(appID, shortcutID, accelerator string) *Conflict {
	norm, ok := accel.Normalize(accelerator)
	if !ok {
		return nil
	}
	for _, app := range m.store.Apps() {
		for _, sc := range app.Shortcuts {
			if app.ID == appID && sc.ID == shortcutID {
				continue
			}
			for _, a := range sc.Shortcuts {
				if normalizeAccel(a) == norm {
					return &Conflict{
						AppID:            appID,
						ShortcutID:       shortcutID,
						Accelerator:      norm,
						OwnerAppID:       app.ID,
						OwnerShortcutID:  sc.ID,
						OwnerDescription: sc.Description,
					}
				}
			}
		}
	}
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

// bindConflicts finds accelerators of new offer entries that are already used
// by saved shortcuts: other apps' shortcuts, and this app's kept shortcuts.
// New entries do not conflict with each other.
func (m *Manager) bindConflicts(appID string, offer []store.Shortcut, newIndices []int) []Conflict {
	isNew := make(map[int]bool, len(newIndices))
	for _, i := range newIndices {
		isNew[i] = true
	}

	type owner struct {
		appID string
		sc    store.Shortcut
	}
	var owners []owner
	for _, app := range m.store.Apps() {
		if app.ID == appID {
			for i, sc := range offer {
				if !isNew[i] {
					owners = append(owners, owner{appID: appID, sc: sc})
				}
			}
			continue
		}
		for _, sc := range app.Shortcuts {
			owners = append(owners, owner{appID: app.ID, sc: sc})
		}
	}

	var conflicts []Conflict
	for _, i := range newIndices {
		sc := offer[i]
		for _, a := range sc.Shortcuts {
			norm := normalizeAccel(a)
			for _, o := range owners {
				if o.appID == appID && o.sc.ID == sc.ID {
					continue
				}
				if slices.ContainsFunc(o.sc.Shortcuts, func(existing string) bool {
					return normalizeAccel(existing) == norm
				}) {
					conflicts = append(conflicts, Conflict{
						AppID:            appID,
						ShortcutID:       sc.ID,
						Description:      sc.Description,
						Accelerator:      norm,
						OwnerAppID:       o.appID,
						OwnerShortcutID:  o.sc.ID,
						OwnerDescription: o.sc.Description,
					})
				}
			}
		}
	}
	return conflicts
}

func clearAccel(offer *[]store.Shortcut, shortcutID, accelerator string) {
	for i := range *offer {
		if (*offer)[i].ID != shortcutID {
			continue
		}
		var kept []string
		for _, a := range (*offer)[i].Shortcuts {
			if normalizeAccel(a) == accelerator {
				continue
			}
			kept = append(kept, a)
		}
		(*offer)[i].Shortcuts = kept
		return
	}
}

func normalizeAccel(s string) string {
	if normalized, ok := accel.Normalize(s); ok {
		return normalized
	}
	return s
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
