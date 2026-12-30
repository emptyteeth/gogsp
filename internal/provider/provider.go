// Package provider exposes the org.gnome.Settings.GlobalShortcutsProvider
// D-Bus service that xdg-desktop-portal-gnome talks to, and calls the portal's
// rebind service when the user changes shortcuts.
package provider

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"

	"gogsp/internal/shortcuts"
	"gogsp/internal/store"
)

const (
	// BusName is the well-known name the GNOME portal backend looks for.
	BusName = "org.gnome.Settings.GlobalShortcutsProvider"
	// ObjectPath is where the provider interface is exported.
	ObjectPath = dbus.ObjectPath("/org/gnome/Settings/GlobalShortcutsProvider")
	// Interface is the provider interface name.
	Interface = "org.gnome.Settings.GlobalShortcutsProvider"

	portalBusName = "org.freedesktop.impl.portal.desktop.gnome"
	rebindPath    = dbus.ObjectPath("/org/gnome/globalshortcuts")
	rebindIface   = "org.gnome.GlobalShortcutsRebind"
	rebindMethod  = "org.gnome.GlobalShortcutsRebind.RebindShortcuts"
)

// Shortcut is a (sa{sv}) tuple exchanged with the portal.
type Shortcut struct {
	ID      string
	Options map[string]dbus.Variant
}

type provider struct {
	manager *shortcuts.Manager
}

// Service is the running provider exported on the session bus.
type Service struct {
	conn  *dbus.Conn
	owned bool
}

// Start exports the provider on conn and claims its well-known name. It fails
// when another GlobalShortcuts provider already owns the name.
func Start(conn *dbus.Conn, manager *shortcuts.Manager) (*Service, error) {
	reply, err := conn.RequestName(BusName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", BusName, err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner && reply != dbus.RequestNameReplyAlreadyOwner {
		return nil, fmt.Errorf("%s is already owned by another process", BusName)
	}
	svc := &Service{conn: conn, owned: true}

	if err := conn.Export(&provider{manager: manager}, ObjectPath, Interface); err != nil {
		svc.Close()
		return nil, fmt.Errorf("export %s: %w", Interface, err)
	}
	if err := conn.Export(introspect.NewIntrospectable(introspection()), ObjectPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		svc.Close()
		return nil, fmt.Errorf("export introspection: %w", err)
	}
	manager.SetRebind(func(appID string, list []store.Shortcut) {
		if err := Rebind(conn, appID, list); err != nil {
			log.Printf("provider: rebind shortcuts for %s: %v", appID, err)
		}
	})
	return svc, nil
}

// Close releases the bus name and removes the exported objects.
func (s *Service) Close() {
	if s == nil || s.conn == nil {
		return
	}
	_ = s.conn.Export(nil, ObjectPath, Interface)
	_ = s.conn.Export(nil, ObjectPath, "org.freedesktop.DBus.Introspectable")
	if s.owned {
		_, _ = s.conn.ReleaseName(BusName)
		s.owned = false
	}
}

// BindShortcuts shows the confirmation dialog for shortcuts an app requested
// and returns the shortcuts to bind.
func (p *provider) BindShortcuts(appID, _ string, requested []Shortcut) ([]Shortcut, *dbus.Error) {
	if appID == "" {
		return nil, dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{"app id required"})
	}
	results, err := p.manager.Bind(appID, requests(requested))
	if err != nil {
		return nil, toDBusError(err)
	}
	return shortcutsFromStore(results), nil
}

// ConfigureShortcuts shows the configuration dialog for an app's saved
// shortcuts and returns the updated shortcuts.
func (p *provider) ConfigureShortcuts(appID, _ string) ([]Shortcut, *dbus.Error) {
	if appID == "" {
		return nil, dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{"app id required"})
	}
	results, err := p.manager.Configure(appID)
	if err != nil {
		return nil, toDBusError(err)
	}
	return shortcutsFromStore(results), nil
}

// Rebind asks the GNOME portal backend to re-apply an app's shortcuts in its
// active sessions. It is called when the user edits shortcuts in the app's own
// configuration window.
func Rebind(conn *dbus.Conn, appID string, list []store.Shortcut) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	call := conn.Object(portalBusName, rebindPath).CallWithContext(
		ctx, rebindMethod, dbus.FlagNoAutoStart, appID, shortcutsFromStore(list),
	)
	return call.Err
}

func requests(requested []Shortcut) []shortcuts.Request {
	out := make([]shortcuts.Request, 0, len(requested))
	for _, item := range requested {
		req := shortcuts.Request{ID: item.ID}
		if v, ok := item.Options["description"]; ok {
			if s, ok := v.Value().(string); ok {
				req.Description = s
			}
		}
		if v, ok := item.Options["preferred_trigger"]; ok {
			switch trigger := v.Value().(type) {
			case string:
				req.Preferred = []string{trigger}
			case []string:
				req.Preferred = append(req.Preferred, trigger...)
			}
		}
		out = append(out, req)
	}
	return out
}

func shortcutsFromStore(list []store.Shortcut) []Shortcut {
	out := make([]Shortcut, 0, len(list))
	for _, sc := range list {
		opts := map[string]dbus.Variant{
			"shortcuts": dbus.MakeVariant(append([]string{}, sc.Shortcuts...)),
		}
		if sc.Description != "" {
			opts["description"] = dbus.MakeVariant(sc.Description)
		}
		out = append(out, Shortcut{ID: sc.ID, Options: opts})
	}
	return out
}

func toDBusError(err error) *dbus.Error {
	switch {
	case errors.Is(err, shortcuts.ErrDenied):
		return dbus.NewError("org.freedesktop.DBus.Error.AccessDenied", []any{"Access denied"})
	case errors.Is(err, store.ErrUnknownApp), errors.Is(err, store.ErrUnknownShortcut):
		return dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{err.Error()})
	default:
		return dbus.NewError("org.freedesktop.DBus.Error.Failed", []any{err.Error()})
	}
}

func introspection() *introspect.Node {
	return &introspect.Node{
		Name: string(ObjectPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			{
				Name: Interface,
				Methods: []introspect.Method{
					{
						Name: "BindShortcuts",
						Args: []introspect.Arg{
							{Name: "app_id", Type: "s", Direction: "in"},
							{Name: "parent_window", Type: "s", Direction: "in"},
							{Name: "shortcuts", Type: "a(sa{sv})", Direction: "in"},
							{Name: "results", Type: "a(sa{sv})", Direction: "out"},
						},
					},
					{
						Name: "ConfigureShortcuts",
						Args: []introspect.Arg{
							{Name: "app_id", Type: "s", Direction: "in"},
							{Name: "parent_window", Type: "s", Direction: "in"},
							{Name: "results", Type: "a(sa{sv})", Direction: "out"},
						},
					},
				},
			},
		},
	}
}
