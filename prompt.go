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

type promptKind int

const (
	promptBind promptKind = iota
	promptConfigure
)

type promptRow struct {
	id          string
	description string
	raw         string
	unparseable bool
	value       *ui.Signal[ui.KeyShortcut]
	changed     *ui.Signal[bool]
}

type promptResult struct {
	shortcuts []store.Shortcut
	err       error
}

// prompt is a confirmation or configuration window waiting for the user.
type prompt struct {
	kind   promptKind
	appID  string
	rows   []*promptRow
	result chan promptResult
	once   sync.Once
	win    *mygo.Window
}

func newPrompt(kind promptKind, appID string, list []store.Shortcut) *prompt {
	p := &prompt{
		kind:   kind,
		appID:  appID,
		result: make(chan promptResult, 1),
	}
	for _, sc := range list {
		raw := ""
		if len(sc.Shortcuts) > 0 {
			raw = sc.Shortcuts[0]
		}
		initial := parseAccelerator(raw)
		row := &promptRow{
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

// Bind implements shortcuts.Prompter.
func (a *App) Bind(appID string, offered []store.Shortcut) ([]store.Shortcut, error) {
	return a.showPrompt(promptBind, appID, offered)
}

// Configure implements shortcuts.Prompter.
func (a *App) Configure(appID string, saved []store.Shortcut) ([]store.Shortcut, error) {
	return a.showPrompt(promptConfigure, appID, saved)
}

func (a *App) showPrompt(kind promptKind, appID string, list []store.Shortcut) ([]store.Shortcut, error) {
	p := newPrompt(kind, appID, list)
	title := "Confirm Shortcuts"
	if kind == promptConfigure {
		title = "Configure Shortcuts"
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     title,
		Width:     560,
		Height:    promptHeight(len(list)),
		MinWidth:  420,
		MinHeight: 220,
		Content:   ui.View(p.view),
	})
	p.win = win
	win.OnClosed(func() { p.finish(promptResult{err: shortcuts.ErrDenied}) })
	win.Focus()
	res := <-p.result
	return res.shortcuts, res.err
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

func (p *prompt) view() {
	ui.Shortcut(0, ui.KeyEscape, p.cancel)
	name := displayName(p.appID)
	subtitle := "wants to use these global shortcuts."
	if p.kind == promptConfigure {
		subtitle = "uses these global shortcuts. Record new keys or clear them."
	}
	action := "Add"
	if p.kind == promptConfigure {
		action = "Save"
	}
	ui.Column().Style(promptPage).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(name).Style(titleStyle)
			ui.Text(subtitle + " (" + p.appID + ")").Style(muted)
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
			ui.PrimaryButton(action).OnClick(p.accept)
		})
	})
}

func (p *prompt) rowView(row *promptRow) {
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

func (p *prompt) accept() {
	p.finish(promptResult{shortcuts: p.chosen()})
}

func (p *prompt) cancel() {
	p.finish(promptResult{err: shortcuts.ErrDenied})
}

func (p *prompt) finish(res promptResult) {
	p.once.Do(func() {
		p.result <- res
		if p.win != nil {
			p.win.Destroy()
		}
	})
}

func (p *prompt) chosen() []store.Shortcut {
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
