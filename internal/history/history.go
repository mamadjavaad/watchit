package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// MaxEntries caps the persisted Continue Watching list size.
const MaxEntries = 20

// Entry tracks a movie or TV series episode watched in the online player.
type Entry struct {
	Key          string  `json:"key"`
	PageURL      string  `json:"page_url"`
	Title        string  `json:"title"`
	ImageURL     string  `json:"image_url"`
	PosterURL    string  `json:"poster_url"`
	IsSeries     bool    `json:"is_series"`
	SeasonTitle  string  `json:"season_title,omitempty"`
	EpisodeLabel string  `json:"episode_label,omitempty"`
	Quality      string  `json:"quality,omitempty"`
	AudioKind    string  `json:"audio_kind,omitempty"`
	StreamURL    string  `json:"stream_url"`
	Position     float64 `json:"position"`
	Duration     float64 `json:"duration"`
	UpdatedAt    int64   `json:"updated_at"`
}

var saveMu sync.Mutex

func historyFilePath() string {
	if dir := os.Getenv("WATCHIT_DATA_DIR"); dir != "" {
		return filepath.Join(dir, "history.json")
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		if cfg, err := os.UserConfigDir(); err == nil && cfg != "" {
			base = cfg
		} else {
			base = os.TempDir()
		}
	}
	return filepath.Join(base, "WatchIt", "history.json")
}

// Load reads persisted Continue Watching entries sorted newest first.
func Load() []Entry {
	return loadFromPath(historyFilePath())
}

func loadFromPath(path string) []Entry {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil
	}
	var raw []Entry
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	out := make([]Entry, 0, len(raw))
	for _, e := range raw {
		if e.Key == "" {
			e.Key = e.PageURL
		}
		if e.Key == "" {
			e.Key = e.StreamURL
		}
		if e.Key == "" || e.StreamURL == "" {
			continue
		}
		if e.Position < 0 {
			e.Position = 0
		}
		if e.Duration < 0 {
			e.Duration = 0
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	if len(out) > MaxEntries {
		out = out[:MaxEntries]
	}
	return out
}

// Save atomically writes Continue Watching entries to %LOCALAPPDATA%\WatchIt\history.json.
func Save(entries []Entry) error {
	return saveToPath(historyFilePath(), entries)
}

func saveToPath(path string, entries []Entry) error {
	saveMu.Lock()
	defer saveMu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if entries == nil {
		entries = []Entry{}
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Upsert replaces any existing item with the same Key, prepends e at index 0, and caps at MaxEntries.
func Upsert(entries []Entry, e Entry) []Entry {
	if e.Key == "" {
		e.Key = e.PageURL
	}
	if e.Key == "" {
		e.Key = e.StreamURL
	}
	if e.Key == "" || e.StreamURL == "" {
		cp := make([]Entry, len(entries))
		copy(cp, entries)
		return cp
	}
	if e.Position < 0 {
		e.Position = 0
	}
	if e.Duration < 0 {
		e.Duration = 0
	}
	if e.UpdatedAt == 0 {
		e.UpdatedAt = time.Now().Unix()
	}

	out := make([]Entry, 0, MaxEntries)
	out = append(out, e)
	for _, item := range entries {
		if item.Key == e.Key {
			continue
		}
		out = append(out, item)
		if len(out) >= MaxEntries {
			break
		}
	}
	return out
}

// Remove deletes the entry matching key while preserving existing order.
func Remove(entries []Entry, key string) []Entry {
	if key == "" || len(entries) == 0 {
		cp := make([]Entry, len(entries))
		copy(cp, entries)
		return cp
	}
	out := make([]Entry, 0, len(entries))
	for _, item := range entries {
		if item.Key == key {
			continue
		}
		out = append(out, item)
	}
	return out
}
