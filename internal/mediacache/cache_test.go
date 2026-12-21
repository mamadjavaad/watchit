package mediacache

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func makePayload(size int) []byte {
	b := make([]byte, size)
	for i := range b {
		b[i] = byte((i*31 + 17) % 251)
	}
	return b
}

func TestProxyCachesAndServesRangeHeadersAndDiskReuse(t *testing.T) {
	payload := makePayload(int(2*ChunkSize + 300_000)) // ~2.3 MiB -> 3 chunks
	modTime := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)

	var reqCount atomic.Int64
	var seenUA atomic.Value
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCount.Add(1)
		seenUA.Store(r.Header.Get("User-Agent"))
		w.Header().Set("Content-Type", "video/x-matroska")
		http.ServeContent(w, r, "movie.mkv", modTime, bytes.NewReader(payload))
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), 500)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p1, err := StartProxy(ctx, mgr, srv.URL+"/movies/movie.mkv", srv.Client())
	if err != nil {
		t.Fatalf("StartProxy: %v", err)
	}

	parsed, err := url.Parse(p1.URL())
	if err != nil || parsed.Hostname() != "127.0.0.1" || !strings.HasSuffix(parsed.Path, ".mkv") {
		t.Fatalf("unexpected proxy URL: %s (err=%v)", p1.URL(), err)
	}

	// Full GET
	resp, err := http.Get(p1.URL())
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read full GET: %v", err)
	}
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "video/x-matroska" {
		t.Fatalf("unexpected status=%d ct=%q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if !bytes.Equal(body, payload) {
		t.Fatalf("payload mismatch: got %d want %d", len(body), len(payload))
	}
	if ua, _ := seenUA.Load().(string); ua == "" {
		t.Fatalf("expected User-Agent to be forwarded")
	}

	// Range GET spanning chunk boundary
	rangeStart := int(ChunkSize) - 100
	rangeEnd := int(ChunkSize) + 250
	req, _ := http.NewRequest(http.MethodGet, p1.URL(), nil)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", rangeStart, rangeEnd))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("range GET: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206, got %d", resp.StatusCode)
	}
	wantCR := fmt.Sprintf("bytes %d-%d/%d", rangeStart, rangeEnd, len(payload))
	if resp.Header.Get("Content-Range") != wantCR {
		t.Fatalf("Content-Range got %q want %q", resp.Header.Get("Content-Range"), wantCR)
	}
	if !bytes.Equal(body, payload[rangeStart:rangeEnd+1]) {
		t.Fatalf("range payload mismatch")
	}

	// HEAD
	resp, err = http.Head(p1.URL())
	if err != nil {
		t.Fatalf("HEAD: %v", err)
	}
	headBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(headBody) != 0 {
		t.Fatalf("unexpected HEAD status=%d bodyLen=%d", resp.StatusCode, len(headBody))
	}

	// 416 unsatisfiable range
	req, _ = http.NewRequest(http.MethodGet, p1.URL(), nil)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-", len(payload)+10))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("416 GET: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("expected 416, got %d", resp.StatusCode)
	}

	// Wrong path -> 404
	resp, err = http.Get("http://" + parsed.Host + "/wrong.mkv")
	if err != nil {
		t.Fatalf("wrong path: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}

	// Buffered fraction should be 1.0 once all 3 chunks are cached.
	if bf := p1.BufferedFraction(); bf < 0.99 {
		t.Fatalf("expected buffered fraction ~1.0, got %f", bf)
	}
	p1.Close()

	// Second proxy with same cache dir must serve strictly from disk (only 1 probe request allowed).
	before := reqCount.Load()
	p2, err := StartProxy(ctx, mgr, srv.URL+"/movies/movie.mkv", srv.Client())
	if err != nil {
		t.Fatalf("StartProxy p2: %v", err)
	}
	defer p2.Close()

	resp, err = http.Get(p2.URL())
	if err != nil {
		t.Fatalf("GET p2: %v", err)
	}
	body2, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !bytes.Equal(body2, payload) {
		t.Fatalf("p2 cached payload mismatch")
	}
	after := reqCount.Load()
	if after-before > 1 {
		t.Fatalf("expected disk cache hit (<=1 probe req), got %d upstream requests", after-before)
	}
}

func TestProxyAdaptiveThrottleOn429(t *testing.T) {
	payload := makePayload(int(ChunkSize + 512))
	var throttledOnce atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=0-0" && throttledOnce.CompareAndSwap(false, true) {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		http.ServeContent(w, r, "ep.mp4", time.Now(), bytes.NewReader(payload))
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), 500)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p, err := StartProxy(ctx, mgr, srv.URL+"/ep.mp4", srv.Client())
	if err != nil {
		t.Fatalf("StartProxy: %v", err)
	}
	defer p.Close()

	resp, err := http.Get(p.URL())
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	got, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload mismatch after 429 retry")
	}
	if w := p.ActiveWorkers(); w != 1 {
		t.Fatalf("expected adaptive fallback to 1 worker after 429, got %d", w)
	}
}

func TestProxyFallbackWhenUpstreamIgnoresRange(t *testing.T) {
	payload := makePayload(4096)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(payload)
		}
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), 500)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p, err := StartProxy(ctx, mgr, srv.URL+"/live.mp4", srv.Client())
	if err != nil {
		t.Fatalf("StartProxy: %v", err)
	}
	defer p.Close()

	resp, err := http.Get(p.URL())
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	got, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Equal(got, payload) {
		t.Fatalf("passthrough fallback failed: status=%d len=%d", resp.StatusCode, len(got))
	}
	if p.ActiveWorkers() != 0 {
		t.Fatalf("expected 0 workers in passthrough mode, got %d", p.ActiveWorkers())
	}
}

func TestManagerLRUEvictionAndClear(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir, 100) // 100 MiB min cap

	// Create entry A (older) and entry B (newer).
	eA, err := mgr.acquireEntry("https://example.com/a.mkv", 2*ChunkSize, "video/x-matroska", "", "")
	if err != nil {
		t.Fatalf("acquire A: %v", err)
	}
	chunk := makePayload(int(ChunkSize))
	_ = mgr.writeChunk(eA, 0, chunk)
	_ = mgr.writeChunk(eA, 1, chunk)
	mgr.releaseEntry(eA)

	// Make A strictly older than B.
	mgr.mu.Lock()
	eA.meta.LastAccess = time.Now().Add(-1 * time.Hour).Unix()
	_ = mgr.writeMetaLocked(eA)
	mgr.mu.Unlock()

	eB, err := mgr.acquireEntry("https://example.com/b.mkv", ChunkSize, "video/x-matroska", "", "")
	if err != nil {
		t.Fatalf("acquire B: %v", err)
	}
	_ = mgr.writeChunk(eB, 0, chunk)
	mgr.releaseEntry(eB)

	st := mgr.Stats()
	if st.EntryCount != 2 || st.UsedBytes != 3*ChunkSize {
		t.Fatalf("unexpected stats before evict: %+v", st)
	}

	// Simulate shrinking limit below 3 MiB using internal field to test eviction deterministically.
	mgr.mu.Lock()
	mgr.limitBytes = 2 * ChunkSize
	mgr.evictLocked()
	mgr.mu.Unlock()

	st = mgr.Stats()
	if st.EntryCount != 1 || st.UsedBytes != ChunkSize {
		t.Fatalf("expected oldest entry A evicted, got stats: %+v", st)
	}

	// RemoveURL removes B cleanly.
	if err := mgr.RemoveURL("https://example.com/b.mkv"); err != nil {
		t.Fatalf("RemoveURL: %v", err)
	}
	if st = mgr.Stats(); st.EntryCount != 0 || st.UsedBytes != 0 {
		t.Fatalf("expected empty cache after RemoveURL, got %+v", st)
	}

	// Clear on newly added entry.
	eC, _ := mgr.acquireEntry("https://example.com/c.mkv", ChunkSize, "video/mp4", "", "")
	_ = mgr.writeChunk(eC, 0, chunk)
	mgr.releaseEntry(eC)
	if err := mgr.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if st = mgr.Stats(); st.EntryCount != 0 || st.UsedBytes != 0 {
		t.Fatalf("expected empty cache after Clear, got %+v", st)
	}
}

func TestProxyRespectsStrictWorkerCapAndRecoversFrom503(t *testing.T) {
	payload := makePayload(int(4*ChunkSize + 1000)) // 5 chunks
	var active atomic.Int64
	var peak atomic.Int64
	var injected503 atomic.Int64

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "bytes=0-0" {
			http.ServeContent(w, r, "cap.mkv", time.Now(), bytes.NewReader(payload))
			return
		}
		cur := active.Add(1)
		defer active.Add(-1)
		for {
			prev := peak.Load()
			if cur <= prev || peak.CompareAndSwap(prev, cur) {
				break
			}
		}
		// Inject two transient 503s to verify demand retry + adaptive throttle.
		if injected503.Add(1) <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		time.Sleep(15 * time.Millisecond)
		http.ServeContent(w, r, "cap.mkv", time.Now(), bytes.NewReader(payload))
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), 500)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p, err := StartProxy(ctx, mgr, srv.URL+"/cap.mkv", srv.Client())
	if err != nil {
		t.Fatalf("StartProxy: %v", err)
	}
	defer p.Close()

	// Fire 2 simultaneous range reads spanning multiple chunks.
	errCh := make(chan error, 2)
	readRange := func(start, end int) {
		req, _ := http.NewRequest(http.MethodGet, p.URL(), nil)
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			errCh <- err
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			errCh <- err
			return
		}
		want := payload[start : end+1]
		if !bytes.Equal(body, want) {
			errCh <- fmt.Errorf("mismatch for %d-%d: got %d want %d", start, end, len(body), len(want))
			return
		}
		errCh <- nil
	}

	go readRange(0, int(2*ChunkSize)-1)
	go readRange(int(2*ChunkSize), len(payload)-1)

	for i := 0; i < 2; i++ {
		if err := <-errCh; err != nil {
			t.Fatalf("concurrent range read failed: %v", err)
		}
	}

	if gotPeak := peak.Load(); gotPeak > 2 {
		t.Fatalf("upstream concurrency exceeded worker cap: peak=%d cap=2", gotPeak)
	}
	if w := p.ActiveWorkers(); w != 1 {
		t.Fatalf("expected adaptive fallback to 1 worker after 503s, got %d", w)
	}
}

func TestProxyEndOfFileProbeDoesNotHijackPlayheadOrBufferBar(t *testing.T) {
	total := int(20 * ChunkSize) // 5 MiB -> 20 chunks of 256 KiB
	payload := makePayload(total)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rng := r.Header.Get("Range"); rng != "" {
			if s, _, ok := parseByteRange(rng, int64(total)); ok && s >= 4*ChunkSize && s < int64(total)-ChunkSize {
				time.Sleep(30 * time.Millisecond)
			}
		}
		http.ServeContent(w, r, "movie.mkv", time.Now(), bytes.NewReader(payload))
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), 500)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p, err := StartProxy(ctx, mgr, srv.URL+"/movie.mkv", srv.Client())
	if err != nil {
		t.Fatalf("StartProxy: %v", err)
	}
	defer p.Close()

	// 1. Header probe (32 KiB)
	req, _ := http.NewRequest(http.MethodGet, p.URL(), nil)
	req.Header.Set("Range", "bytes=0-32767")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("header probe: %v", err)
	}
	_, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	// 2. End-of-file MKV Cues / MP4 moov probe (last 32 KiB)
	req, _ = http.NewRequest(http.MethodGet, p.URL(), nil)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", total-32768, total-1))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("EOF probe: %v", err)
	}
	_, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	if bf := p.BufferedFraction(); bf != 0 {
		t.Fatalf("expected BufferedFraction == 0 after header/EOF probes, got %f", bf)
	}

	// 3. Real sequential playback of first 1 MiB (4 chunks).
	req, _ = http.NewRequest(http.MethodGet, p.URL(), nil)
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", int(4*ChunkSize)-1))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("playback range: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read playback range: %v", err)
	}
	if !bytes.Equal(body, payload[:4*ChunkSize]) {
		t.Fatalf("playback payload mismatch")
	}

	bf := p.BufferedFraction()
	if bf <= 0 || bf >= 0.95 {
		t.Fatalf("expected honest partial BufferedFraction in (0, 0.95), got %f", bf)
	}
}
