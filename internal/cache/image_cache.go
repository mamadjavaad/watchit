package cache

import (
	"context"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"watchit/internal/scraper"
)

const (
	maxImageBytes  = 8 << 20 // 8 MB max per image
	maxMemEntries  = 96
	workerCount    = 6
	failCooldown   = 30 * time.Second
	cacheQueueSize = 256
)

// ImageCache provides non-blocking async image fetching backed by disk and RAM caches.
type ImageCache struct {
	dir        string
	httpClient *http.Client
	onReady    func(url string, data []byte)

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	jobs   chan string

	mu       sync.Mutex
	mem      map[string][]byte
	memOrder []string
	pending  map[string]struct{}
	failed   map[string]time.Time
}

// NewImageCache creates an ImageCache storing files in %LOCALAPPDATA%\WatchIt\cache\images.
func NewImageCache(onReady func(url string, data []byte)) *ImageCache {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
			base = cacheDir
		} else {
			base = os.TempDir()
		}
	}
	dir := filepath.Join(base, "WatchIt", "cache", "images")
	_ = os.MkdirAll(dir, 0o755)

	tr := &http.Transport{
		MaxIdleConns:        24,
		MaxIdleConnsPerHost: 12,
		IdleConnTimeout:     60 * time.Second,
		ForceAttemptHTTP2:   true,
	}

	ctx, cancel := context.WithCancel(context.Background())
	ic := &ImageCache{
		dir: dir,
		httpClient: &http.Client{
			Transport: tr,
			Timeout:   20 * time.Second,
		},
		onReady: onReady,
		ctx:     ctx,
		cancel:  cancel,
		jobs:    make(chan string, cacheQueueSize),
		mem:     make(map[string][]byte),
		pending: make(map[string]struct{}),
		failed:  make(map[string]time.Time),
	}

	for i := 0; i < workerCount; i++ {
		ic.wg.Add(1)
		go ic.worker()
	}
	return ic
}

// Close cancels background downloads and waits for workers to exit.
func (ic *ImageCache) Close() {
	ic.cancel()
	ic.wg.Wait()
}

// Get returns cached bytes immediately if already in memory, or schedules an async disk/network load.
func (ic *ImageCache) Get(rawURL string) ([]byte, bool) {
	if rawURL == "" || strings.HasPrefix(rawURL, "data:") {
		return nil, false
	}

	ic.mu.Lock()
	if b, ok := ic.mem[rawURL]; ok {
		ic.mu.Unlock()
		return b, true
	}
	if _, busy := ic.pending[rawURL]; busy {
		ic.mu.Unlock()
		return nil, false
	}
	if failAt, hasFail := ic.failed[rawURL]; hasFail && time.Since(failAt) < failCooldown {
		ic.mu.Unlock()
		return nil, false
	}
	ic.pending[rawURL] = struct{}{}
	ic.mu.Unlock()

	select {
	case ic.jobs <- rawURL:
	default:
		// Queue full; drop pending mark so it can be retried on next frame.
		ic.mu.Lock()
		delete(ic.pending, rawURL)
		ic.mu.Unlock()
	}
	return nil, false
}

func (ic *ImageCache) worker() {
	defer ic.wg.Done()
	for {
		select {
		case <-ic.ctx.Done():
			return
		case rawURL := <-ic.jobs:
			data, err := ic.loadOrFetch(rawURL)
			ic.mu.Lock()
			delete(ic.pending, rawURL)
			if err != nil || len(data) == 0 {
				ic.failed[rawURL] = time.Now()
				ic.mu.Unlock()
				continue
			}
			delete(ic.failed, rawURL)
			ic.putMemLocked(rawURL, data)
			ic.mu.Unlock()

			if ic.onReady != nil {
				ic.onReady(rawURL, data)
			}
		}
	}
}

func (ic *ImageCache) putMemLocked(rawURL string, data []byte) {
	if _, exists := ic.mem[rawURL]; !exists {
		if len(ic.memOrder) >= maxMemEntries {
			evict := ic.memOrder[0]
			ic.memOrder = ic.memOrder[1:]
			delete(ic.mem, evict)
		}
		ic.memOrder = append(ic.memOrder, rawURL)
	}
	ic.mem[rawURL] = data
}

func (ic *ImageCache) loadOrFetch(rawURL string) ([]byte, error) {
	diskPath := ic.diskPath(rawURL)
	if data, err := os.ReadFile(diskPath); err == nil && len(data) > 0 {
		return data, nil
	}

	req, err := http.NewRequestWithContext(ic.ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", scraper.UserAgent)
	req.Header.Set("Referer", scraper.ActiveBaseURL()+"/")

	resp, err := ic.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("image HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("empty image body")
	}

	// Best-effort atomic disk write.
	tmpPath := diskPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err == nil {
		_ = os.Rename(tmpPath, diskPath)
	}
	return data, nil
}

func (ic *ImageCache) diskPath(rawURL string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(rawURL))
	return filepath.Join(ic.dir, fmt.Sprintf("%016x.img", h.Sum64()))
}
