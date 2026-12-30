package accel

import "testing"

func TestNormalize(t *testing.T) {
	tests := map[string]string{
		"<Control><Alt>m":         "<Control><Alt>m",
		"<ctrl><shift>k":          "<Control><Shift>k",
		"<Control><Shift>K":       "<Control><Shift>k",
		"<Super>space":            "<Super>space",
		"<Mod4><Mod1>Return":      "<Alt><Super>Return",
		"<Primary>a":              "<Control>a",
		"CTRL+ALT+m":              "<Control><Alt>m",
		"CTRL+SHIFT+k":            "<Control><Shift>k",
		"LOGO+space":              "<Super>space",
		"ALT+SHIFT+Return":        "<Alt><Shift>Return",
		"SHIFT+CTRL+ALT+LOGO+F12": "<Control><Alt><Shift><Super>F12",
		"XF86AudioPlay":           "XF86AudioPlay",
		"CTRL+KP_7":               "<Control>KP_7",
	}
	for in, want := range tests {
		got, ok := Normalize(in)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q, true", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "<Control>", "<Mod2>a", "<Fake>a", "CTRL+", "<Control", "CTRL+NOPE+NOPE"} {
		if got, ok := Normalize(in); ok {
			t.Errorf("Normalize(%q) = %q, true; want failure", in, got)
		}
	}
}

func TestToCanonical(t *testing.T) {
	tests := map[string]string{
		"<Control><Alt>m":     "Ctrl+Alt+M",
		"<ctrl><shift>k":      "Ctrl+Shift+K",
		"<Super>space":        "Super+Space",
		"<Primary>Return":     "Ctrl+Enter",
		"<Mod1>Page_Up":       "Alt+PageUp",
		"<Mod4><Shift>F5":     "Super+Shift+F5",
		"CTRL+comma":          "Ctrl+,",
		"ALT+minus":           "Alt+-",
		"<Control>apostrophe": "Ctrl+'",
		"LOGO+bracketleft":    "Super+[",
	}
	for in, want := range tests {
		got, ok := ToCanonical(in)
		if !ok || got != want {
			t.Errorf("ToCanonical(%q) = %q, %v; want %q, true", in, got, ok, want)
		}
	}
	for _, in := range []string{"<Mod2>a", "XF86AudioPlay", "<Control>KP_7", "<Control>plus"} {
		if got, ok := ToCanonical(in); ok {
			t.Errorf("ToCanonical(%q) = %q, true; want failure", in, got)
		}
	}
}

func TestFromCanonical(t *testing.T) {
	tests := map[string]string{
		"Ctrl+Alt+M":       "<Control><Alt>m",
		"Ctrl+Shift+K":     "<Control><Shift>k",
		"Super+Space":      "<Super>space",
		"Ctrl+Enter":       "<Control>Return",
		"Alt+PageUp":       "<Alt>Page_Up",
		"Super+Shift+F5":   "<Shift><Super>F5",
		"Ctrl+,":           "<Control>comma",
		"Alt+-":            "<Alt>minus",
		"Ctrl+'":           "<Control>apostrophe",
		"Super+[":          "<Super>bracketleft",
		"Ctrl+Backspace":   "<Control>BackSpace",
		"Ctrl+Escape":      "<Control>Escape",
		"Ctrl+Tab":         "<Control>Tab",
		"Ctrl+Delete":      "<Control>Delete",
		"Ctrl+Home":        "<Control>Home",
		"Ctrl+End":         "<Control>End",
		"Ctrl+PageDown":    "<Control>Page_Down",
		"Ctrl+Left":        "<Control>Left",
		"Ctrl+Right":       "<Control>Right",
		"Ctrl+Up":          "<Control>Up",
		"Ctrl+Down":        "<Control>Down",
		"Ctrl+Plus":        "<Control>plus",
		"Ctrl++":           "<Control>plus",
		"Ctrl+Num7":        "<Control>KP_7",
		"Ctrl+PrintScreen": "<Control>Print",
	}
	for in, want := range tests {
		got, ok := FromCanonical(in)
		if !ok || got != want {
			t.Errorf("FromCanonical(%q) = %q, %v; want %q, true", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "Ctrl+", "Hyper+A", "Ctrl+UnknownKey"} {
		if got, ok := FromCanonical(in); ok {
			t.Errorf("FromCanonical(%q) = %q, true; want failure", in, got)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	for _, gnome := range []string{
		"<Control><Alt>m", "<Control><Shift>k", "<Super>space", "<Control>Return",
		"<Alt>Page_Up", "<Shift><Super>F5", "<Control>comma", "<Alt>minus",
		"<Control>apostrophe", "<Super>bracketleft", "<Control>BackSpace",
		"<Control>Escape", "<Control>Tab", "<Control>Delete", "<Control>Home",
		"<Control>End", "<Control>Page_Down", "<Control>Left", "<Control>Right",
		"<Control>Up", "<Control>Down",
	} {
		canon, ok := ToCanonical(gnome)
		if !ok {
			t.Fatalf("ToCanonical(%q) failed", gnome)
		}
		back, ok := FromCanonical(canon)
		if !ok {
			t.Fatalf("FromCanonical(%q) failed", canon)
		}
		norm, ok := Normalize(gnome)
		if !ok || back != norm {
			t.Errorf("round trip %q: %q -> %q -> %q, want %q", gnome, canon, back, norm, gnome)
		}
	}
}
