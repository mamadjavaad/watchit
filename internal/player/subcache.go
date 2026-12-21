//go:build windows || darwin

package player

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"watchit/internal/mediacache"
)

const (
	maxSubCacheBytes  = 20 * 1024 * 1024 // 20 MiB total across all movies
	maxCuesPerTrack   = 8000
	subDedupTolerance = 0.08
)

type diskSubCache struct {
	URL    string                  `json:"url"`
	Tracks map[string][]SubtitleCue `json:"tracks"`
}

func subCacheDir(cacheMgr *mediacache.Manager) string {
	if cacheMgr == nil {
		return ""
	}
	base := cacheMgr.Stats().CacheDir
	if base == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(base), "subs")
}

func subCachePath(dir, mediaURL string) string {
	if dir == "" || mediaURL == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(mediaURL))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+".json")
}

func loadSubCache(dir, mediaURL string) map[int][]SubtitleCue {
	p := subCachePath(dir, mediaURL)
	if p == "" {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil || len(raw) == 0 {
		return nil
	}
	var dc diskSubCache
	if err := json.Unmarshal(raw, &dc); err != nil || len(dc.Tracks) == 0 {
		return nil
	}
	out := make(map[int][]SubtitleCue, len(dc.Tracks))
	for k, cues := range dc.Tracks {
		idx, convErr := strconv.Atoi(k)
		if convErr != nil || idx < 0 || len(cues) == 0 {
			continue
		}
		if len(cues) > maxCuesPerTrack {
			cues = cues[:maxCuesPerTrack]
		}
		out[idx] = cues
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func saveSubCache(dir, mediaURL string, tracks map[int][]SubtitleCue) {
	p := subCachePath(dir, mediaURL)
	if p == "" || len(tracks) == 0 {
		return
	}
	dc := diskSubCache{
		URL:    mediaURL,
		Tracks: make(map[string][]SubtitleCue, len(tracks)),
	}
	totalCues := 0
	for idx, cues := range tracks {
		if idx < 0 || len(cues) == 0 {
			continue
		}
		dc.Tracks[strconv.Itoa(idx)] = cues
		totalCues += len(cues)
	}
	if totalCues == 0 {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	data, err := json.Marshal(dc)
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(p)
		if err2 := os.Rename(tmp, p); err2 != nil {
			_ = os.Remove(tmp)
		}
	}
	evictSubCache(dir, maxSubCacheBytes)
}

func evictSubCache(dir string, maxBytes int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type fileEntry struct {
		path    string
		size    int64
		modTime int64
	}
	var files []fileEntry
	var total int64
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		info, infoErr := e.Info()
		if infoErr != nil {
			continue
		}
		sz := info.Size()
		total += sz
		files = append(files, fileEntry{
			path:    filepath.Join(dir, e.Name()),
			size:    sz,
			modTime: info.ModTime().UnixNano(),
		})
	}
	if total <= maxBytes {
		return
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime < files[j].modTime
	})
	for _, f := range files {
		if total <= maxBytes {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
		}
	}
}

func clearSubCache(dir string) {
	if dir == "" {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func removeSubCache(dir, mediaURL string) {
	p := subCachePath(dir, mediaURL)
	if p != "" {
		_ = os.Remove(p)
	}
}

// mergeSubtitleCue inserts cue into a Start-sorted slice, deduplicating near-identical cues,
// and capping length at maxCuesPerTrack.
func mergeSubtitleCue(cues []SubtitleCue, cue SubtitleCue) []SubtitleCue {
	if cue.Text == "" || cue.End < cue.Start {
		return cues
	}
	n := len(cues)
	// Find insertion point (first element with Start > cue.Start)
	pos := sort.Search(n, func(i int) bool {
		return cues[i].Start > cue.Start
	})
	// Check nearby elements for duplicates
	lo := pos - 4
	if lo < 0 {
		lo = 0
	}
	hi := pos + 4
	if hi > n {
		hi = n
	}
	for i := lo; i < hi; i++ {
		if cues[i].Text == cue.Text &&
			math.Abs(cues[i].Start-cue.Start) < subDedupTolerance &&
			math.Abs(cues[i].End-cue.End) < subDedupTolerance {
			return cues
		}
	}
	if n >= maxCuesPerTrack {
		return cues
	}
	if pos == n {
		return append(cues, cue)
	}
	cues = append(cues, SubtitleCue{})
	copy(cues[pos+1:], cues[pos:])
	cues[pos] = cue
	return cues
}
