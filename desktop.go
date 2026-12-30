package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// displayName returns a readable name for appID from its desktop entry, or
// appID itself when no entry is found.
func displayName(appID string) string {
	if appID == "" {
		return ""
	}
	for _, dir := range dataDirs() {
		if name := desktopName(filepath.Join(dir, "applications", appID+".desktop")); name != "" {
			return name
		}
	}
	return appID
}

func dataDirs() []string {
	var dirs []string
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		dirs = append(dirs, d)
	} else if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".local", "share"))
	}
	if d := os.Getenv("XDG_DATA_DIRS"); d != "" {
		dirs = append(dirs, filepath.SplitList(d)...)
	} else {
		dirs = append(dirs, "/usr/local/share", "/usr/share")
	}
	return dirs
}

func desktopName(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	inEntry := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if !inEntry {
			continue
		}
		if name, ok := strings.CutPrefix(line, "Name="); ok {
			return strings.TrimSpace(name)
		}
	}
	return ""
}
