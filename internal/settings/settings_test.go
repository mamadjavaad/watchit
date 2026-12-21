package settings

import (
	"path/filepath"
	"testing"
)

func TestSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	// Missing file returns defaults
	def := loadFromPath(path)
	if def.AccentID != DefaultAccentID || def.GlowLevel != DefaultGlowLevel || def.SubSize != DefaultSubSize || def.SubColor != DefaultSubColor || def.CacheLimitMB != DefaultCacheLimitMB {
		t.Fatalf("expected defaults, got %+v", def)
	}

	want := Settings{
		AccentID:     "fluent_azure",
		GlowLevel:    "vivid",
		SubSize:      1.2,
		SubColor:     "yellow",
		CacheLimitMB: 1024,
	}
	if err := saveToPath(path, want); err != nil {
		t.Fatalf("saveToPath failed: %v", err)
	}
	got := loadFromPath(path)
	if got != want {
		t.Fatalf("expected %+v, got %+v", want, got)
	}
}
