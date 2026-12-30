package main

import (
	"fmt"
	"log"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/godbus/dbus/v5"

	"gogsp/internal/provider"
	"gogsp/internal/shortcuts"
	"gogsp/internal/store"
)

// App is the running application: the shortcut manager, the windows and the
// D-Bus provider.
type App struct {
	manager *shortcuts.Manager
	apps    *ui.Signal[[]store.App]
	// onMain runs fn on the main thread. Tests replace it with a direct call.
	onMain func(func())

	configWin *mygo.Window // main thread only
	service   *provider.Service
}

func newApp(st *store.Store) *App {
	m := shortcuts.New(st)
	a := &App{
		manager: m,
		apps:    ui.NewSignalFunc(st.Apps(), equalApps),
		onMain:  mygo.RunOnMain,
	}
	m.SetPrompter(a)
	m.SetOnChange(a.refreshApps)
	return a
}

func (a *App) startService() error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("connect to session bus: %w", err)
	}
	svc, err := provider.Start(conn, a.manager)
	if err != nil {
		return err
	}
	a.service = svc
	return nil
}

func (a *App) close() {
	if a.service != nil {
		a.service.Close()
		a.service = nil
	}
}

// refreshApps updates the configuration view from the store.
func (a *App) refreshApps() {
	apps := a.manager.Apps()
	a.onMain(func() { a.apps.Set(apps) })
}

// showConfigWindow opens the configuration window, or brings it to the front
// when it is already open. Call it on the main thread.
func (a *App) showConfigWindow() {
	if a.configWin != nil {
		a.configWin.Restore()
		a.configWin.Show()
		a.configWin.Focus()
		return
	}
	a.apps.Set(a.manager.Apps())
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     "Global Shortcuts",
		Width:     640,
		Height:    560,
		MinWidth:  480,
		MinHeight: 360,
		StateKey:  "config",
		Content:   ui.View(a.configView),
	})
	a.configWin = win
	win.OnClosed(func() { a.configWin = nil })
	win.Focus()
}

func equalApps(a, b []store.App) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || len(a[i].Shortcuts) != len(b[i].Shortcuts) {
			return false
		}
		for j := range a[i].Shortcuts {
			x, y := a[i].Shortcuts[j], b[i].Shortcuts[j]
			if x.ID != y.ID || x.Description != y.Description || !slices.Equal(x.Shortcuts, y.Shortcuts) {
				return false
			}
		}
	}
	return true
}

func logError(what string, err error) {
	if err != nil {
		log.Printf("gogsp: %s: %v", what, err)
	}
}
