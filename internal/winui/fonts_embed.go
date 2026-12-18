//go:build windows || darwin

package winui

import (
	"embed"
	"os"
	"path/filepath"
)

//go:embed fonts/*.ttf
var embeddedFonts embed.FS

func preparePersianFonts() []string {
	entries, err := embeddedFonts.ReadDir("fonts")
	if err != nil || len(entries) == 0 {
		return nil
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
			base = cacheDir
		} else {
			base = os.TempDir()
		}
	}
	fontDir := filepath.Join(base, "WatchIt", "fonts")
	if err := os.MkdirAll(fontDir, 0o755); err != nil {
		return nil
	}

	var paths []string
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		data, err := embeddedFonts.ReadFile("fonts/" + ent.Name())
		if err != nil || len(data) == 0 {
			continue
		}
		dst := filepath.Join(fontDir, ent.Name())
		if st, sErr := os.Stat(dst); sErr != nil || st.Size() != int64(len(data)) {
			_ = os.WriteFile(dst, data, 0o644)
		}
		paths = append(paths, dst)
	}
	return paths
}
