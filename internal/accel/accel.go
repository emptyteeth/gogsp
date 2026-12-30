// Package accel converts between the keyboard shortcut formats used by the
// Global Shortcuts portal, GNOME, and MyGo.
//
// The GNOME portal backend (xdg-desktop-portal-gnome) and the compositor
// exchange GTK-style accelerators such as "<Control><Alt>m". Portal clients
// send portal triggers such as "CTRL+ALT+m". MyGo's UI uses canonical
// accelerators such as "Ctrl+Alt+M".
package accel

import (
	"fmt"
	"strings"
)

type modifiers uint8

const (
	modCtrl modifiers = 1 << iota
	modAlt
	modShift
	modSuper
)

// Normalize converts a GNOME accelerator or a portal trigger to the
// canonical GNOME accelerator form, e.g. "<Control><Alt>m". It returns
// false when the input has an unknown modifier or no key.
func Normalize(s string) (string, bool) {
	m, key, ok := parse(s)
	if !ok {
		return "", false
	}
	return formatGNOME(m, key), true
}

// ToCanonical converts a GNOME accelerator or a portal trigger to a MyGo
// canonical accelerator, e.g. "Ctrl+Alt+M". It returns false when the input
// is malformed or uses a key that MyGo cannot represent.
func ToCanonical(s string) (string, bool) {
	m, key, ok := parse(s)
	if !ok {
		return "", false
	}
	k, ok := keysymToMygo(key)
	if !ok {
		return "", false
	}
	return formatMygo(m, k), true
}

// FromCanonical converts a MyGo canonical accelerator, e.g. "Ctrl+Alt+M", to
// a GNOME accelerator, e.g. "<Control><Alt>m". It returns false when the
// input is malformed or uses a key that cannot be expressed as a keysym.
func FromCanonical(s string) (string, bool) {
	m, key, ok := parseMygo(s)
	if !ok {
		return "", false
	}
	k, ok := mygoToKeysym(key)
	if !ok {
		return "", false
	}
	return formatGNOME(m, k), true
}

// parse reads either a GNOME accelerator ("<Control><Alt>m") or a portal
// trigger ("CTRL+ALT+m").
func parse(s string) (modifiers, string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, "", false
	}
	if strings.Contains(s, "<") {
		return parseGNOME(s)
	}
	return parsePortal(s)
}

func parseGNOME(s string) (modifiers, string, bool) {
	var m modifiers
	rest := s
	for strings.HasPrefix(rest, "<") {
		end := strings.IndexByte(rest, '>')
		if end < 0 {
			return 0, "", false
		}
		tok := strings.ToLower(rest[1:end])
		mod, ok := gnomeModifier(tok)
		if !ok {
			return 0, "", false
		}
		m |= mod
		rest = rest[end+1:]
	}
	if rest == "" || strings.ContainsAny(rest, "<>") {
		return 0, "", false
	}
	return m, normalizeKeysymKey(rest), true
}

func parsePortal(s string) (modifiers, string, bool) {
	parts := strings.Split(s, "+")
	if len(parts) == 0 {
		return 0, "", false
	}
	var m modifiers
	for _, p := range parts[:len(parts)-1] {
		mod, ok := portalModifier(strings.ToLower(strings.TrimSpace(p)))
		if !ok {
			return 0, "", false
		}
		m |= mod
	}
	key := strings.TrimSpace(parts[len(parts)-1])
	if key == "" {
		return 0, "", false
	}
	return m, normalizeKeysymKey(key), true
}

func gnomeModifier(tok string) (modifiers, bool) {
	switch tok {
	case "control", "ctrl", "ctl", "primary":
		return modCtrl, true
	case "alt", "mod1":
		return modAlt, true
	case "shift", "shft":
		return modShift, true
	case "super", "mod4", "logo", "meta", "win":
		return modSuper, true
	}
	return 0, false
}

func portalModifier(tok string) (modifiers, bool) {
	switch tok {
	case "ctrl", "control", "ctl", "primary":
		return modCtrl, true
	case "alt", "mod1":
		return modAlt, true
	case "shift":
		return modShift, true
	case "super", "logo", "meta", "win", "mod4":
		return modSuper, true
	}
	return 0, false
}

func normalizeKeysymKey(key string) string {
	if len(key) == 1 {
		r := key[0]
		if r >= 'A' && r <= 'Z' {
			return strings.ToLower(key)
		}
	}
	return key
}

func formatGNOME(m modifiers, key string) string {
	var b strings.Builder
	for _, p := range []struct {
		mod modifiers
		tag string
	}{
		{modCtrl, "<Control>"},
		{modAlt, "<Alt>"},
		{modShift, "<Shift>"},
		{modSuper, "<Super>"},
	} {
		if m&p.mod != 0 {
			b.WriteString(p.tag)
		}
	}
	b.WriteString(key)
	return b.String()
}

func formatMygo(m modifiers, key string) string {
	var parts []string
	for _, p := range []struct {
		mod  modifiers
		name string
	}{
		{modSuper, "Super"},
		{modCtrl, "Ctrl"},
		{modAlt, "Alt"},
		{modShift, "Shift"},
	} {
		if m&p.mod != 0 {
			parts = append(parts, p.name)
		}
	}
	return strings.Join(append(parts, key), "+")
}

// parseMygo parses a canonical MyGo accelerator such as "Ctrl+Alt+M" or
// "Super+Shift+Space".
func parseMygo(s string) (modifiers, string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, "", false
	}
	parts := strings.Split(s, "+")
	if strings.HasSuffix(s, "++") {
		parts = append(parts[:len(parts)-2], "+")
	} else if s == "+" {
		parts = []string{"+"}
	}
	if len(parts) == 0 {
		return 0, "", false
	}
	var m modifiers
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "super", "meta", "win", "cmd", "command":
			m |= modSuper
		case "ctrl", "control", "cmdorctrl", "commandorcontrol":
			m |= modCtrl
		case "alt", "option", "altgr":
			m |= modAlt
		case "shift":
			m |= modShift
		default:
			return 0, "", false
		}
	}
	key := strings.TrimSpace(parts[len(parts)-1])
	if key == "" {
		return 0, "", false
	}
	return m, key, true
}

var mygoKeys = map[string]string{
	"enter":       "Return",
	"return":      "Return",
	"space":       "space",
	"backspace":   "BackSpace",
	"tab":         "Tab",
	"escape":      "Escape",
	"esc":         "Escape",
	"delete":      "Delete",
	"del":         "Delete",
	"insert":      "Insert",
	"ins":         "Insert",
	"home":        "Home",
	"end":         "End",
	"pageup":      "Page_Up",
	"pagedown":    "Page_Down",
	"left":        "Left",
	"right":       "Right",
	"up":          "Up",
	"down":        "Down",
	"capslock":    "Caps_Lock",
	"numlock":     "Num_Lock",
	"scrolllock":  "Scroll_Lock",
	"printscreen": "Print",
	"-":           "minus",
	"=":           "equal",
	",":           "comma",
	".":           "period",
	"/":           "slash",
	";":           "semicolon",
	"'":           "apostrophe",
	"[":           "bracketleft",
	"]":           "bracketright",
	`\`:           "backslash",
	"`":           "grave",
	"+":           "plus",
	"plus":        "plus",
}

var keysymKeys = map[string]string{
	"return":       "Enter",
	"enter":        "Enter",
	"space":        "Space",
	"backspace":    "Backspace",
	"tab":          "Tab",
	"escape":       "Escape",
	"esc":          "Escape",
	"delete":       "Delete",
	"del":          "Delete",
	"insert":       "Insert",
	"ins":          "Insert",
	"home":         "Home",
	"end":          "End",
	"page_up":      "PageUp",
	"pageup":       "PageUp",
	"prior":        "PageUp",
	"page_down":    "PageDown",
	"pagedown":     "PageDown",
	"next":         "PageDown",
	"left":         "Left",
	"right":        "Right",
	"up":           "Up",
	"down":         "Down",
	"caps_lock":    "CapsLock",
	"capslock":     "CapsLock",
	"num_lock":     "NumLock",
	"numlock":      "NumLock",
	"scroll_lock":  "ScrollLock",
	"scrolllock":   "ScrollLock",
	"print":        "PrintScreen",
	"minus":        "-",
	"equal":        "=",
	"comma":        ",",
	"period":       ".",
	"slash":        "/",
	"semicolon":    ";",
	"apostrophe":   "'",
	"bracketleft":  "[",
	"bracketright": "]",
	"backslash":    `\`,
	"grave":        "`",
}

func mygoToKeysym(key string) (string, bool) {
	if len(key) == 1 {
		r := key[0]
		switch {
		case r >= 'A' && r <= 'Z':
			return strings.ToLower(key), true
		case r >= 'a' && r <= 'z':
			return key, true
		case r >= '0' && r <= '9':
			return key, true
		}
		if k, ok := mygoKeys[strings.ToLower(key)]; ok {
			return k, true
		}
		return "", false
	}
	lower := strings.ToLower(key)
	if k, ok := mygoKeys[lower]; ok {
		return k, true
	}
	if isFunctionKey(lower) {
		return strings.ToUpper(key), true
	}
	if strings.HasPrefix(lower, "num") && len(lower) == 4 && lower[3] >= '0' && lower[3] <= '9' {
		return fmt.Sprintf("KP_%c", lower[3]), true
	}
	return "", false
}

func keysymToMygo(key string) (string, bool) {
	if len(key) == 1 {
		r := key[0]
		switch {
		case r >= 'a' && r <= 'z':
			return strings.ToUpper(key), true
		case r >= 'A' && r <= 'Z':
			return key, true
		case r >= '0' && r <= '9':
			return key, true
		}
		if k, ok := keysymKeys[strings.ToLower(key)]; ok {
			return k, true
		}
		return "", false
	}
	lower := strings.ToLower(key)
	if k, ok := keysymKeys[lower]; ok {
		return k, true
	}
	if isFunctionKey(lower) {
		return strings.ToUpper(key), true
	}
	return "", false
}

func isFunctionKey(lower string) bool {
	if len(lower) < 2 || len(lower) > 3 || lower[0] != 'f' {
		return false
	}
	n := 0
	for _, r := range lower[1:] {
		if r < '0' || r > '9' {
			return false
		}
		n = n*10 + int(r-'0')
	}
	return n >= 1 && n <= 24
}
