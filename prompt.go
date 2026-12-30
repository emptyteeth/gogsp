package main

import (
	"log"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gogsp/internal/accel"
	"gogsp/internal/shortcuts"
	"gogsp/internal/store"
)

type configureRow struct {
	id          string
	description string
	raw         string
	unparseable bool
	value       *ui.Signal[ui.KeyShortcut]
	changed     *ui.Signal[bool]
}

type configureResult struct {
	shortcuts []store.Shortcut
	err       error
}

// configurePrompt is a configuration window waiting for the user. It is shown
// for ConfigureShortcuts requests from the portal.
type configurePrompt struct {
	appID  string
	rows   []*configureRow
	result chan configureResult
	once   sync.Once
	win    *mygo.Window
}

func newConfigurePrompt(appID string, list []store.Shortcut) *configurePrompt {
	p := &configurePrompt{
		appID:  appID,
		result: make(chan configureResult, 1),
	}
	for _, sc := range list {
		raw := ""
		if len(sc.Shortcuts) > 0 {
			raw = sc.Shortcuts[0]
		}
		initial := parseAccelerator(raw)
		row := &configureRow{
			id:          sc.ID,
			description: sc.Description,
			raw:         raw,
			unparseable: raw != "" && initial.IsZero(),
			value:       ui.NewSignal(initial),
			changed:     ui.NewSignal(false),
		}
		p.rows = append(p.rows, row)
	}
	return p
}

// Configure implements shortcuts.Prompter.
func (a *App) Configure(appID string, saved []store.Shortcut) ([]store.Shortcut, error) {
	p := newConfigurePrompt(appID, saved)
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     "Configure Shortcuts",
		Width:     560,
		Height:    promptHeight(len(saved)),
		MinWidth:  420,
		MinHeight: 220,
		Content:   ui.View(p.view),
	})
	p.win = win
	win.OnClosed(func() { p.finish(configureResult{err: shortcuts.ErrDenied}) })
	win.Focus()
	res := <-p.result
	return res.shortcuts, res.err
}

// conflictPrompt asks the user whether to replace existing shortcuts that
// conflict with shortcuts an app requested.
type conflictPrompt struct {
	appID     string
	conflicts []shortcuts.Conflict
	result    chan error
	once      sync.Once
	win       *mygo.Window
}

func newConflictPrompt(appID string, conflicts []shortcuts.Conflict) *conflictPrompt {
	return &conflictPrompt{
		appID:     appID,
		conflicts: conflicts,
		result:    make(chan error, 1),
	}
}

// ConfirmReplace implements shortcuts.Prompter.
func (a *App) ConfirmReplace(appID string, conflicts []shortcuts.Conflict) error {
	p := newConflictPrompt(appID, conflicts)
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     "Shortcut Conflict",
		Width:     560,
		Height:    promptHeight(len(conflicts)),
		MinWidth:  420,
		MinHeight: 220,
		Content:   ui.View(p.view),
	})
	p.win = win
	win.OnClosed(func() { p.finish(shortcuts.ErrDenied) })
	win.Focus()
	return <-p.result
}

func promptHeight(rows int) int {
	h := 190 + rows*66
	if h < 240 {
		h = 240
	}
	if h > 640 {
		h = 640
	}
	return h
}

func (p *configurePrompt) view() {
	ui.Shortcut(0, ui.KeyEscape, p.cancel)
	name := displayName(p.appID)
	ui.Column().Style(promptPage).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(name).Style(titleStyle)
			ui.Text("uses these global shortcuts. Record new keys or clear them. (" + p.appID + ")").Style(muted)
		})
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				for _, row := range p.rows {
					p.rowView(row)
				}
			})
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Cancel").OnClick(p.cancel)
			ui.PrimaryButton("Save").OnClick(p.accept)
		})
	})
}

func (p *configurePrompt) rowView(row *configureRow) {
	label := row.description
	if label == "" {
		label = row.id
	}
	ui.Row().Style(rowStyle).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(label)
			if row.unparseable {
				ui.Text("Current: " + row.raw).Style(mutedSmall)
			}
		})
		rec := ui.ShortcutRecorder(row.value)
		rec.Style(s.Width(190))
		rec.Label(label)
		if row.unparseable {
			rec.Placeholder(row.raw)
		}
		started := false
		ui.Watch(row.value.Get, func(v, _ ui.KeyShortcut) {
			if !started {
				started = true
				return
			}
			row.changed.Set(true)
		})
	})
}

func (p *configurePrompt) accept() {
	p.finish(configureResult{shortcuts: p.chosen()})
}

func (p *configurePrompt) cancel() {
	p.finish(configureResult{err: shortcuts.ErrDenied})
}

func (p *configurePrompt) finish(res configureResult) {
	p.once.Do(func() {
		p.result <- res
		if p.win != nil {
			p.win.Destroy()
		}
	})
}

func (p *configurePrompt) chosen() []store.Shortcut {
	out := make([]store.Shortcut, 0, len(p.rows))
	for _, row := range p.rows {
		var accelerators []string
		if row.changed.Peek() {
			acc, ok := formatAccelerator(row.value.Peek())
			if !ok {
				log.Printf("gogsp: cannot express shortcut %q for %s", row.value.Peek().Accelerator(), row.id)
			} else if acc != "" {
				accelerators = []string{acc}
			}
		} else if row.raw != "" {
			accelerators = []string{row.raw}
		}
		out = append(out, store.Shortcut{
			ID:          row.id,
			Description: row.description,
			Shortcuts:   accelerators,
		})
	}
	return out
}

func (p *conflictPrompt) view() {
	ui.Shortcut(0, ui.KeyEscape, p.cancel)
	name := displayName(p.appID)
	ui.Column().Style(promptPage).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(name).Style(titleStyle)
			ui.Text("wants shortcuts that are already in use. Replace the existing shortcuts with the new ones, or cancel. (" + p.appID + ")").Style(muted)
		})
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Gap(10)).Children(func() {
				for _, c := range p.conflicts {
					p.conflictView(c)
				}
			})
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Cancel").OnClick(p.cancel)
			ui.PrimaryButton("Replace").OnClick(p.accept)
		})
	})
}

func (p *conflictPrompt) conflictView(c shortcuts.Conflict) {
	newLabel := c.Description
	if newLabel == "" {
		newLabel = c.ShortcutID
	}
	ownerLabel := c.OwnerDescription
	if ownerLabel == "" {
		ownerLabel = c.OwnerShortcutID
	}
	ui.Column().Style(s.Of(card, s.Gap(4))).Children(func() {
		ui.Text(displayShortcut(c.Accelerator)).Style(s.FontWeight(s.Semibold))
		ui.Text("Requested by " + displayName(c.AppID) + " — " + newLabel).Style(muted)
		ui.Text("Currently used by " + displayName(c.OwnerAppID) + " — " + ownerLabel).Style(mutedSmall)
	})
}

func (p *conflictPrompt) accept() {
	p.finish(nil)
}

func (p *conflictPrompt) cancel() {
	p.finish(shortcuts.ErrDenied)
}

func (p *conflictPrompt) finish(err error) {
	p.once.Do(func() {
		p.result <- err
		if p.win != nil {
			p.win.Destroy()
		}
	})
}

// parseAccelerator converts a GNOME accelerator to a UI shortcut. It returns
// the zero shortcut when the accelerator cannot be represented.
func parseAccelerator(gnome string) ui.KeyShortcut {
	if gnome == "" {
		return ui.KeyShortcut{}
	}
	canonical, ok := accel.ToCanonical(gnome)
	if !ok {
		return ui.KeyShortcut{}
	}
	ks, err := ui.ParseKeyShortcut(canonical)
	if err != nil {
		return ui.KeyShortcut{}
	}
	return ks
}

// formatAccelerator converts a UI shortcut to a GNOME accelerator. The zero
// shortcut becomes "", meaning no shortcut.
func formatAccelerator(ks ui.KeyShortcut) (string, bool) {
	if ks.IsZero() {
		return "", true
	}
	return accel.FromCanonical(ks.Accelerator())
}

func displayShortcut(gnome string) string {
	if ks := parseAccelerator(gnome); !ks.IsZero() {
		return ks.String()
	}
	return gnome
}
