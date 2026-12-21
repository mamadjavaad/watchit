package mediacache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"watchit/internal/settings"
)

// ChunkSize is the fixed size of each on-disk cache chunk (256 KiB).
// Smaller chunks speed up seek responsiveness and keep opportunistic caching tightly aligned.
// Using discrete chunk files prevents NTFS/FAT32 sparse-file zero-fill traps
// and enforces exact disk usage accounting across Windows, macOS, and Android.
const ChunkSize int64 = 256 << 10

const (
	metaFileName  = "meta.json"
	chunksDirName = "chunks"
	tmpSuffix     = ".tmp"
)

// Stats describes current disk cache usage and limits.
type Stats struct {
	UsedBytes  int64  `json:"used_bytes"`
	LimitBytes int64  `json:"limit_bytes"`
	LimitMB    int    `json:"limit_mb"`
	EntryCount int    `json:"entry_count"`
	CacheDir   string `json:"cache_dir"`
}

type entryMeta struct {
	URL          string `json:"url"`
	Size         int64  `json:"size"`
	ContentType  string `json:"content_type,omitempty"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	ChunkSize    int64  `json:"chunk_size"`
	LastAccess   int64  `json:"last_access"`
}

type cacheEntry struct {
	key          string
	dir          string
	chunksDir    string
	meta         entryMeta
	chunks       map[int]int64 // chunk index -> on-disk byte size
	totalBytes   int64
	activeRefs   int
	lastChunk    int
	protectedMin int
	protectedMax int
}

// Manager coordinates on-disk chunk storage, exact byte accounting, and LRU eviction.
type Manager struct {
	mu         sync.Mutex
	cacheDir   string
	limitBytes int64
	limitMB    int
	totalBytes int64
	entries    map[string]*cacheEntry
}

// DefaultCacheDir chooses the platform-appropriate writable cache directory.
// On Windows, cache lives inside the application folder (next to watchit.exe) instead of Drive C.
func DefaultCacheDir() string {
	if env := strings.TrimSpace(os.Getenv("WATCHIT_CACHE_DIR")); env != "" {
		return env
	}

	userCacheFallback := func() string {
		if base, err := os.UserCacheDir(); err == nil && base != "" {
			return filepath.Join(base, "WatchIt", "media")
		}
		return filepath.Join(os.TempDir(), "WatchIt", "media")
	}

	wdFallback := func() string {
		if wd, err := os.Getwd(); err == nil && wd != "" {
			p := filepath.Join(wd, "cache", "media")
			if isDirWritable(p) {
				return p
			}
		}
		return userCacheFallback()
	}

	switch runtime.GOOS {
	case "windows":
		if exe, err := os.Executable(); err == nil && exe != "" {
			exeDir := filepath.Dir(exe)
			if isInsideTempDir(exeDir) {
				return wdFallback()
			}
			appCache := filepath.Join(exeDir, "cache", "media")
			if isDirWritable(appCache) {
				return appCache
			}
		}
		return wdFallback()

	case "darwin":
		if exe, err := os.Executable(); err == nil && exe != "" {
			clean := filepath.ToSlash(exe)
			// Avoid writing inside signed .app bundles (breaks code signature & fails in read-only /Applications).
			if strings.Contains(clean, ".app/Contents/MacOS") {
				return userCacheFallback()
			}
			appCache := filepath.Join(filepath.Dir(exe), "cache", "media")
			if isDirWritable(appCache) {
				return appCache
			}
		}
		return userCacheFallback()

	default:
		if dataDir := strings.TrimSpace(os.Getenv("WATCHIT_DATA_DIR")); dataDir != "" {
			p := filepath.Join(dataDir, "cache", "media")
			if isDirWritable(p) {
				return p
			}
		}
		return userCacheFallback()
	}
}

func isInsideTempDir(dir string) bool {
	tmp := os.TempDir()
	if tmp == "" {
		return false
	}
	cleanDir := strings.ToLower(filepath.Clean(dir))
	cleanTmp := strings.ToLower(filepath.Clean(tmp))
	if cleanDir == cleanTmp {
		return true
	}
	if !strings.HasSuffix(cleanTmp, string(filepath.Separator)) {
		cleanTmp += string(filepath.Separator)
	}
	return strings.HasPrefix(cleanDir, cleanTmp)
}

func isDirWritable(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	probe := filepath.Join(dir, ".probe")
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(probe)
	return true
}

func clampLimitMB(limitMB int) int {
	if limitMB < settings.MinCacheLimitMB || limitMB > settings.MaxCacheLimitMB {
		return settings.DefaultCacheLimitMB
	}
	return limitMB
}

func urlKey(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	return hex.EncodeToString(sum[:])[:24]
}

// NewManager creates or opens a disk cache directory with the given MB limit.
func NewManager(cacheDir string, limitMB int) *Manager {
	if strings.TrimSpace(cacheDir) == "" {
		cacheDir = DefaultCacheDir()
	}
	limitMB = clampLimitMB(limitMB)
	m := &Manager{
		cacheDir:   cacheDir,
		limitMB:    limitMB,
		limitBytes: int64(limitMB) * 1024 * 1024,
		entries:    make(map[string]*cacheEntry),
	}
	_ = os.MkdirAll(cacheDir, 0o755)
	m.scanLocked()
	m.evictLocked()
	return m
}

func (m *Manager) scanLocked() {
	dirEntries, err := os.ReadDir(m.cacheDir)
	if err != nil {
		return
	}
	for _, de := range dirEntries {
		if !de.IsDir() {
			continue
		}
		key := de.Name()
		eDir := filepath.Join(m.cacheDir, key)
		metaPath := filepath.Join(eDir, metaFileName)
		raw, err := os.ReadFile(metaPath)
		if err != nil {
			_ = os.RemoveAll(eDir)
			continue
		}
		var meta entryMeta
		if err := json.Unmarshal(raw, &meta); err != nil || meta.URL == "" || meta.Size <= 0 || meta.ChunkSize != ChunkSize {
			_ = os.RemoveAll(eDir)
			continue
		}
		cDir := filepath.Join(eDir, chunksDirName)
		entry := &cacheEntry{
			key:       key,
			dir:       eDir,
			chunksDir: cDir,
			meta:      meta,
			chunks:    make(map[int]int64),
		}
		if chunkFiles, err := os.ReadDir(cDir); err == nil {
			for _, cf := range chunkFiles {
				if cf.IsDir() {
					continue
				}
				name := cf.Name()
				if strings.HasSuffix(name, tmpSuffix) {
					_ = os.Remove(filepath.Join(cDir, name))
					continue
				}
				idx, ok := parseChunkFilename(name)
				if !ok {
					_ = os.Remove(filepath.Join(cDir, name))
					continue
				}
				info, err := cf.Info()
				if err != nil || info.Size() <= 0 {
					_ = os.Remove(filepath.Join(cDir, name))
					continue
				}
				entry.chunks[idx] = info.Size()
				entry.totalBytes += info.Size()
			}
		}
		entry.lastChunk = int((meta.Size - 1) / ChunkSize)
		m.entries[key] = entry
		m.totalBytes += entry.totalBytes
	}
}

func chunkFilename(idx int) string {
	return fmt.Sprintf("%06d.chk", idx)
}

func parseChunkFilename(name string) (int, bool) {
	if !strings.HasSuffix(name, ".chk") {
		return 0, false
	}
	base := strings.TrimSuffix(name, ".chk")
	n, err := strconv.Atoi(base)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func (e *cacheEntry) chunkPath(idx int) string {
	return filepath.Join(e.chunksDir, chunkFilename(idx))
}

func (m *Manager) writeMetaLocked(e *cacheEntry) error {
	if err := os.MkdirAll(e.chunksDir, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(e.meta)
	if err != nil {
		return err
	}
	metaPath := filepath.Join(e.dir, metaFileName)
	tmp := metaPath + tmpSuffix
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, metaPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Stats returns a snapshot of current cache disk usage and configuration.
func (m *Manager) Stats() Stats {
	m.mu.Lock()
	defer m.mu.Unlock()
	return Stats{
		UsedBytes:  m.totalBytes,
		LimitBytes: m.limitBytes,
		LimitMB:    m.limitMB,
		EntryCount: len(m.entries),
		CacheDir:   m.cacheDir,
	}
}

// LimitBytes returns the configured cache size cap in bytes.
func (m *Manager) LimitBytes() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.limitBytes
}

// SetLimitMB updates the disk cache limit and immediately evicts LRU data if needed.
func (m *Manager) SetLimitMB(limitMB int) {
	limitMB = clampLimitMB(limitMB)
	m.mu.Lock()
	m.limitMB = limitMB
	m.limitBytes = int64(limitMB) * 1024 * 1024
	m.evictLocked()
	m.mu.Unlock()
}

// Clear removes all inactive cached media entries from disk.
func (m *Manager) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var firstErr error
	for key, e := range m.entries {
		if e.activeRefs > 0 {
			continue
		}
		if err := os.RemoveAll(e.dir); err != nil && firstErr == nil {
			firstErr = err
			continue
		}
		m.totalBytes -= e.totalBytes
		if m.totalBytes < 0 {
			m.totalBytes = 0
		}
		delete(m.entries, key)
	}
	return firstErr
}

// RemoveURL removes the cached entry for rawURL if it is not currently active.
func (m *Manager) RemoveURL(rawURL string) error {
	if strings.TrimSpace(rawURL) == "" {
		return nil
	}
	key := urlKey(rawURL)
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[key]
	if !ok || e.activeRefs > 0 {
		return nil
	}
	if err := os.RemoveAll(e.dir); err != nil {
		return err
	}
	m.totalBytes -= e.totalBytes
	if m.totalBytes < 0 {
		m.totalBytes = 0
	}
	delete(m.entries, key)
	return nil
}

// acquireEntry looks up or creates a cacheEntry, validates upstream metadata, and increments activeRefs.
func (m *Manager) acquireEntry(rawURL string, size int64, contentType, etag, lastMod string) (*cacheEntry, error) {
	key := urlKey(rawURL)
	now := time.Now().Unix()

	m.mu.Lock()
	defer m.mu.Unlock()

	e, ok := m.entries[key]
	if ok {
		// Validate upstream file size / chunk size; wipe stale chunks if upstream changed.
		metaChanged := e.meta.Size != size || e.meta.ChunkSize != ChunkSize
		if !metaChanged && etag != "" && e.meta.ETag != "" && e.meta.ETag != etag {
			metaChanged = true
		}
		if metaChanged {
			_ = os.RemoveAll(e.chunksDir)
			m.totalBytes -= e.totalBytes
			if m.totalBytes < 0 {
				m.totalBytes = 0
			}
			e.chunks = make(map[int]int64)
			e.totalBytes = 0
			e.meta.Size = size
			e.meta.ChunkSize = ChunkSize
			e.meta.ContentType = contentType
			e.meta.ETag = etag
			e.meta.LastModified = lastMod
		} else {
			if e.meta.ContentType == "" && contentType != "" {
				e.meta.ContentType = contentType
			}
			if e.meta.ETag == "" && etag != "" {
				e.meta.ETag = etag
			}
			if e.meta.LastModified == "" && lastMod != "" {
				e.meta.LastModified = lastMod
			}
		}
		e.meta.LastAccess = now
		e.lastChunk = int((size - 1) / ChunkSize)
		e.activeRefs++
		if err := m.writeMetaLocked(e); err != nil {
			e.activeRefs--
			return nil, err
		}
		return e, nil
	}

	eDir := filepath.Join(m.cacheDir, key)
	cDir := filepath.Join(eDir, chunksDirName)
	e = &cacheEntry{
		key:       key,
		dir:       eDir,
		chunksDir: cDir,
		meta: entryMeta{
			URL:          rawURL,
			Size:         size,
			ContentType:  contentType,
			ETag:         etag,
			LastModified: lastMod,
			ChunkSize:    ChunkSize,
			LastAccess:   now,
		},
		chunks:    make(map[int]int64),
		lastChunk: int((size - 1) / ChunkSize),
	}
	if err := m.writeMetaLocked(e); err != nil {
		return nil, err
	}
	e.activeRefs = 1
	m.entries[key] = e
	return e, nil
}

func (m *Manager) releaseEntry(e *cacheEntry) {
	if e == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if e.activeRefs > 0 {
		e.activeRefs--
	}
	e.meta.LastAccess = time.Now().Unix()
	_ = m.writeMetaLocked(e)
	m.evictLocked()
}

func (m *Manager) setProtectedWindow(e *cacheEntry, minChunk, maxChunk int) {
	if e == nil {
		return
	}
	m.mu.Lock()
	e.protectedMin = minChunk
	e.protectedMax = maxChunk
	m.mu.Unlock()
}

func (m *Manager) hasChunk(e *cacheEntry, idx int) bool {
	if e == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := e.chunks[idx]
	return ok
}

func (m *Manager) contiguousCachedEnd(e *cacheEntry, startChunk int) int64 {
	if e == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if e.meta.Size <= 0 {
		return 0
	}
	c := startChunk
	if c < 0 {
		c = 0
	}
	for c <= e.lastChunk {
		if _, ok := e.chunks[c]; !ok {
			break
		}
		c++
	}
	if c <= startChunk {
		return int64(startChunk) * ChunkSize
	}
	endByte := int64(c) * ChunkSize
	if endByte > e.meta.Size {
		endByte = e.meta.Size
	}
	return endByte
}

func (m *Manager) readChunk(e *cacheEntry, idx int) ([]byte, bool) {
	if e == nil {
		return nil, false
	}
	m.mu.Lock()
	expectedSize, ok := e.chunks[idx]
	path := e.chunkPath(idx)
	m.mu.Unlock()
	if !ok {
		return nil, false
	}

	data, err := os.ReadFile(path)
	if err != nil || int64(len(data)) != expectedSize {
		m.mu.Lock()
		if curSz, exists := e.chunks[idx]; exists {
			delete(e.chunks, idx)
			e.totalBytes -= curSz
			m.totalBytes -= curSz
			if e.totalBytes < 0 {
				e.totalBytes = 0
			}
		}
		m.mu.Unlock()
		_ = os.Remove(path)
		return nil, false
	}
	return data, true
}

func (m *Manager) writeChunk(e *cacheEntry, idx int, data []byte) error {
	if e == nil || len(data) == 0 {
		return nil
	}
	m.mu.Lock()
	cDir := e.chunksDir
	dst := e.chunkPath(idx)
	m.mu.Unlock()

	if err := os.MkdirAll(cDir, 0o755); err != nil {
		return err
	}
	tmp := dst + "." + strconv.FormatInt(time.Now().UnixNano(), 36) + tmpSuffix
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}

	m.mu.Lock()
	if prev, exists := e.chunks[idx]; exists {
		e.totalBytes -= prev
		m.totalBytes -= prev
	}
	sz := int64(len(data))
	e.chunks[idx] = sz
	e.totalBytes += sz
	m.totalBytes += sz
	e.meta.LastAccess = time.Now().Unix()
	m.evictLocked()
	m.mu.Unlock()
	return nil
}

// evictLocked removes least-recently-used entries first, then trims non-protected chunks
// of active entries (keeping chunk 0, lastChunk, and [protectedMin..protectedMax]).
func (m *Manager) evictLocked() {
	if m.totalBytes <= m.limitBytes {
		return
	}

	// Pass 1: evict inactive entries oldest-first.
	var inactive []*cacheEntry
	for _, e := range m.entries {
		if e.activeRefs == 0 {
			inactive = append(inactive, e)
		}
	}
	sort.Slice(inactive, func(i, j int) bool {
		return inactive[i].meta.LastAccess < inactive[j].meta.LastAccess
	})
	for _, e := range inactive {
		if m.totalBytes <= m.limitBytes {
			return
		}
		if err := os.RemoveAll(e.dir); err != nil {
			continue
		}
		m.totalBytes -= e.totalBytes
		if m.totalBytes < 0 {
			m.totalBytes = 0
		}
		delete(m.entries, e.key)
	}

	if m.totalBytes <= m.limitBytes {
		return
	}

	// Pass 2: trim non-protected chunks of active entries, furthest behind playhead first.
	type victim struct {
		entry *cacheEntry
		idx   int
		size  int64
		dist  int // larger = evict earlier
	}
	var victims []victim
	for _, e := range m.entries {
		for idx, sz := range e.chunks {
			if idx == 0 || idx == e.lastChunk {
				continue
			}
			if idx >= e.protectedMin && idx <= e.protectedMax {
				continue
			}
			var dist int
			if idx < e.protectedMin {
				// Prioritize chunks furthest behind the playhead.
				dist = 1_000_000 + (e.protectedMin - idx)
			} else {
				dist = idx - e.protectedMax
			}
			victims = append(victims, victim{entry: e, idx: idx, size: sz, dist: dist})
		}
	}
	sort.Slice(victims, func(i, j int) bool {
		return victims[i].dist > victims[j].dist
	})

	for _, v := range victims {
		if m.totalBytes <= m.limitBytes {
			return
		}
		_ = os.Remove(v.entry.chunkPath(v.idx))
		delete(v.entry.chunks, v.idx)
		v.entry.totalBytes -= v.size
		if v.entry.totalBytes < 0 {
			v.entry.totalBytes = 0
		}
		m.totalBytes -= v.size
		if m.totalBytes < 0 {
			m.totalBytes = 0
		}
	}
}
