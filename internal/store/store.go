// Package store persists the global shortcuts configured for each app.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// ErrUnknownApp is returned when an app has no stored shortcuts.
var ErrUnknownApp = errors.New("store: unknown app")

// ErrUnknownShortcut is returned when an app has no shortcut with the given ID.
var ErrUnknownShortcut = errors.New("store: unknown shortcut")

// Shortcut is one global shortcut an app registered.
type Shortcut struct {
	ID          string `json:"id"`
	Description string `json:"description,omitempty"`
	// Shortcuts are GNOME accelerators such as "<Control><Alt>m".
	Shortcuts []string `json:"shortcuts,omitempty"`
}

// App is an app and the shortcuts the user configured for it.
type App struct {
	ID        string     `json:"id"`
	Shortcuts []Shortcut `json:"shortcuts"`
}

type file struct {
	Apps []App `json:"apps"`
}

// Store keeps the shortcuts in memory and writes them to a JSON file.
type Store struct {
	mu   sync.Mutex
	path string
	apps []App
}

// New returns an empty store that writes to path.
func New(path string) *Store {
	return &Store{path: path}
}

// Open loads the store at path. A missing file is an empty store.
func Open(path string) (*Store, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Store{path: path}, nil
	}
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &Store{path: path, apps: cloneApps(f.Apps)}, nil
}

// DefaultPath returns the user's configuration file for the app.
func DefaultPath() (string, error) {
	if p := os.Getenv("GOGSP_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gogsp", "shortcuts.json"), nil
}

// Path returns the file the store writes to.
func (s *Store) Path() string { return s.path }

// Apps returns a copy of all apps and their shortcuts.
func (s *Store) Apps() []App {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneApps(s.apps)
}

// App returns a copy of the shortcuts stored for appID.
func (s *Store) App(appID string) (App, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.appIndexLocked(appID)
	if i < 0 {
		return App{}, false
	}
	return cloneApp(s.apps[i]), true
}

// SetShortcuts replaces the shortcuts stored for appID, adding the app when
// it is not known yet.
func (s *Store) SetShortcuts(appID string, shortcuts []Shortcut) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneApps(s.apps)
	i := appIndex(next, appID)
	entry := App{ID: appID, Shortcuts: cloneShortcuts(shortcuts)}
	if i < 0 {
		next = append(next, entry)
	} else {
		next[i] = entry
	}
	if err := s.saveLocked(next); err != nil {
		return err
	}
	s.apps = next
	return nil
}

// SetShortcut replaces the accelerators of one shortcut of appID.
func (s *Store) SetShortcut(appID, shortcutID string, accelerators []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneApps(s.apps)
	ai := appIndex(next, appID)
	if ai < 0 {
		return ErrUnknownApp
	}
	si := slices.IndexFunc(next[ai].Shortcuts, func(sc Shortcut) bool { return sc.ID == shortcutID })
	if si < 0 {
		return ErrUnknownShortcut
	}
	next[ai].Shortcuts[si].Shortcuts = slices.Clone(accelerators)
	if err := s.saveLocked(next); err != nil {
		return err
	}
	s.apps = next
	return nil
}

// DeleteApp removes appID and its shortcuts.
func (s *Store) DeleteApp(appID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneApps(s.apps)
	i := appIndex(next, appID)
	if i < 0 {
		return ErrUnknownApp
	}
	next = slices.Delete(next, i, i+1)
	if err := s.saveLocked(next); err != nil {
		return err
	}
	s.apps = next
	return nil
}

func (s *Store) saveLocked(apps []App) error {
	if apps == nil {
		apps = []App{}
	}
	data, err := json.MarshalIndent(file{Apps: apps}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".shortcuts-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
}

func (s *Store) appIndexLocked(appID string) int { return appIndex(s.apps, appID) }

func appIndex(apps []App, appID string) int {
	return slices.IndexFunc(apps, func(a App) bool { return a.ID == appID })
}

func cloneApps(apps []App) []App {
	if apps == nil {
		return nil
	}
	out := make([]App, len(apps))
	for i, a := range apps {
		out[i] = cloneApp(a)
	}
	return out
}

func cloneApp(a App) App {
	a.Shortcuts = cloneShortcuts(a.Shortcuts)
	return a
}

func cloneShortcuts(shortcuts []Shortcut) []Shortcut {
	if len(shortcuts) == 0 {
		return []Shortcut{}
	}
	out := make([]Shortcut, len(shortcuts))
	for i, sc := range shortcuts {
		sc.Shortcuts = slices.Clone(sc.Shortcuts)
		out[i] = sc
	}
	return out
}
