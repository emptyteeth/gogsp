package main

import (
	"errors"
	"fmt"
	"log"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gogsp/internal/shortcuts"
	"gogsp/internal/store"
)

// configView is the main window: all apps with global shortcuts, each shortcut
// editable in place.
func (a *App) configView() {
	apps := a.apps
	ui.Column().Style(configPage).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text("Global Shortcuts").Style(titleStyle)
			ui.Text("Keyboard shortcuts that apps registered through the Global Shortcuts portal. Changes apply to running apps right away.").Style(muted)
		})
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				ui.Show(func() bool { return len(apps.Get()) == 0 }, func() {
					ui.Column().Style(s.Padding(16), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center)).Children(func() {
						ui.Text("No apps have registered global shortcuts yet.").Style(muted)
					})
				}, func() {
					ui.For(apps, func(app store.App) string { return app.ID }, func(app store.App) {
						a.appCard(app)
					})
				})
			})
		})
		ui.Text("Closing this window keeps the service running in the background. Run gogsp again to reopen it.").Style(hint)
	})
}

func (a *App) appCard(app store.App) {
	asking := ui.NewSignal(false)
	name := displayName(app.ID)
	ui.Column().Style(card).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(name).Style(sectionTitle)
				if name != app.ID {
					ui.Text(app.ID).Style(mutedSmall)
				}
			})
			ui.Button("Remove").OnClick(func() { asking.Set(true) })
		})
		if len(app.Shortcuts) == 0 {
			ui.Text("No shortcuts.").Style(mutedSmall)
		}
		for _, sc := range app.Shortcuts {
			a.shortcutRow(app.ID, sc)
		}
		ui.AlertDialog(asking, "Remove shortcuts for “"+name+"”?",
			"The app will ask for confirmation the next time it registers them.",
			ui.AlertButton{Label: "Cancel"},
			ui.AlertButton{Label: "Remove", Destructive: true, OnClick: func() {
				logError("remove "+app.ID, a.manager.DeleteApp(app.ID))
			}},
		)
	})
}

func (a *App) shortcutRow(appID string, sc store.Shortcut) {
	raw := ""
	if len(sc.Shortcuts) > 0 {
		raw = sc.Shortcuts[0]
	}
	initial := parseAccelerator(raw)
	unparseable := raw != "" && initial.IsZero()
	label := sc.Description
	if label == "" {
		label = sc.ID
	}
	value := ui.NewSignal(initial)
	ui.Row().Style(rowStyle).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(label)
			if unparseable {
				ui.Text("Current: " + raw).Style(mutedSmall)
			}
		})
		rec := ui.ShortcutRecorder(value)
		rec.Style(s.Width(190))
		rec.Label(label)
		rec.Validate(func(k ui.KeyShortcut) error {
			acc, ok := formatAccelerator(k)
			if !ok {
				return errors.New("This shortcut cannot be used")
			}
			if c := a.manager.ConflictFor(appID, sc.ID, acc); c != nil {
				return fmt.Errorf("Used by %s", ownerLabel(c))
			}
			return nil
		})
		if unparseable {
			rec.Placeholder(raw)
		}
		started := false
		ui.Watch(value.Get, func(v, _ ui.KeyShortcut) {
			if !started {
				started = true
				return
			}
			acc, ok := formatAccelerator(v)
			if !ok {
				log.Printf("gogsp: cannot express shortcut %q for %s/%s", v.Accelerator(), appID, sc.ID)
				return
			}
			logError("update shortcut", a.manager.SetShortcut(appID, sc.ID, acc))
		})
	})
}

func ownerLabel(c *shortcuts.Conflict) string {
	desc := c.OwnerDescription
	if desc == "" {
		desc = c.OwnerShortcutID
	}
	return displayName(c.OwnerAppID) + " — " + desc
}
