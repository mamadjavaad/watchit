package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const (
	DefaultAccentID  = "midnight_indigo"
	DefaultGlowLevel = "cinema"
)

// Settings stores persisted user UI preferences.
type Settings struct {
	AccentID  string `json:"accent_id"`
	GlowLevel string `json:"glow_level"` // "off", "subtle", "cinema", "vivid"
}

// Default returns the default Netflix-inspired cinema theme settings.
func Default() Settings {
	return Settings{
		AccentID:  DefaultAccentID,
		GlowLevel: DefaultGlowLevel,
	}
}

func settingsFilePath() string {
	if dir := os.Getenv("WATCHIT_DATA_DIR"); dir != "" {
		return filepath.Join(dir, "settings.json")
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		if cfg, err := os.UserConfigDir(); err == nil && cfg != "" {
			base = cfg
		} else {
			base = os.TempDir()
		}
	}
	return filepath.Join(base, "WatchIt", "settings.json")
}

// Load reads persisted settings from disk, falling back to Default() if missing or invalid.
func Load() Settings {
	return loadFromPath(settingsFilePath())
}

func loadFromPath(path string) Settings {
	def := Default()
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return def
	}
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return def
	}
	if s.AccentID == "" {
		s.AccentID = def.AccentID
	}
	switch s.GlowLevel {
	case "off", "subtle", "cinema", "vivid":
	default:
		s.GlowLevel = def.GlowLevel
	}
	return s
}

// Save writes settings atomically to %LOCALAPPDATA%\WatchIt\settings.json.
func Save(s Settings) error {
	return saveToPath(settingsFilePath(), s)
}

func saveToPath(path string, s Settings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
