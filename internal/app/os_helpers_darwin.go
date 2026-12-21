//go:build darwin

package app

import (
	"os/exec"
	"strings"
)

func openBrowserURL(rawURL string) error {
	if rawURL == "" {
		return nil
	}
	return exec.Command("open", rawURL).Start()
}

func pickSubtitleFile() (string, error) {
	script := `POSIX path of (choose file of type {"srt", "vtt", "public.plain-text"} with prompt "Select Subtitle File (.srt / .vtt)")`
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		// User cancelled file chooser (osascript exits 1 on Cancel).
		return "", nil
	}
	return strings.TrimSpace(string(out)), nil
}
