package mediacache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"watchit/internal/scraper"
)

const (
	defaultWorkers   = 2 // Safe for strict nginx limit_conn CDNs while keeping parallel acceleration.
	demandRetryCount = 6
	bgRetryCount     = 2
	chunkIdleTimeout = 12 * time.Second
	chunkMaxDuration = 45 * time.Second
)

var demandBackoffs = []time.Duration{
	400 * time.Millisecond,
	800 * time.Millisecond,
	1200 * time.Millisecond,
	2000 * time.Millisecond,
	3000 * time.Millisecond,
	4000 * time.Millisecond,
}

// DefaultHTTPClient returns an HTTP client tuned for range streaming and parallel chunk fetching.
// It intentionally avoids a global Client.Timeout so long streams and pause-to-buffer never drop.
func DefaultHTTPClient() *http.Client {
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DisableCompression:    true,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       60 * time.Second,
	}
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("too many redirects (%d)", len(via))
			}
			if len(via) > 0 {
				if ua := via[0].Header.Get("User-Agent"); ua != "" && req.Header.Get("User-Agent") == "" {
					req.Header.Set("User-Agent", ua)
				}
				if rng := via[0].Header.Get("Range"); rng != "" && req.Header.Get("Range") == "" {
					req.Header.Set("Range", rng)
				}
			}
			return nil
		},
	}
}

type chunkFlight struct {
	done     chan struct{}
	data     []byte
	err      error
	waiters  int
	promoted atomic.Bool // true when a demand reader is waiting on this flight
}

// Proxy relays a single media URL over 127.0.0.1 using Go's native TLS stack.
// When upstream supports HTTP Range and a Manager is provided, it enables
// 512 KiB disk caching with a strictly bounded demand-first parallel worker pool.
type Proxy struct {
	mgr       *Manager
	targetURL string
	routePath string
	localURL  string
	ln        net.Listener
	server    *http.Server
	client    *http.Client
	ownClient bool

	ctx       context.Context
	cancel    context.CancelFunc
	stopWatch func() bool
	closeOnce sync.Once
	workerWG  sync.WaitGroup

	probeMu sync.Mutex
	probed  bool

	mu              sync.Mutex
	passthrough     bool
	entry           *cacheEntry
	totalSize       int64
	contentType     string
	etag            string
	lastModified    string
	numChunks       int
	currentChunk    int
	maxWorkers      int
	activeWorkers   int
	consecNetErrors int
	readAheadChunks int
	demand          map[int]*chunkFlight
	inFlight        map[int]*chunkFlight
	cooldown        map[int]time.Time
	notifyCh        chan struct{}
	workersStarted  bool
}

// StartProxy starts a local loopback proxy for targetURL.
// Passing mgr == nil runs in direct pass-through mode (Go TLS proxy only).
func StartProxy(parentCtx context.Context, mgr *Manager, targetURL string, client *http.Client) (*Proxy, error) {
	if _, err := url.ParseRequestURI(targetURL); err != nil {
		return nil, fmt.Errorf("invalid media url: %w", err)
	}
	ownClient := false
	if client == nil {
		client = DefaultHTTPClient()
		ownClient = true
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		if ownClient {
			if tr, ok := client.Transport.(*http.Transport); ok {
				tr.CloseIdleConnections()
			}
		}
		return nil, fmt.Errorf("media proxy listen: %w", err)
	}

	var randBuf [12]byte
	if _, err := rand.Read(randBuf[:]); err != nil {
		_ = ln.Close()
		if ownClient {
			if tr, ok := client.Transport.(*http.Transport); ok {
				tr.CloseIdleConnections()
			}
		}
		return nil, fmt.Errorf("media proxy token: %w", err)
	}

	ext := ""
	if u, parseErr := url.Parse(targetURL); parseErr == nil {
		e := path.Ext(u.Path)
		if len(e) > 1 && len(e) <= 8 && !strings.ContainsAny(e, "/\\?&") {
			ext = e
		}
	}
	routePath := "/" + hex.EncodeToString(randBuf[:]) + ext

	baseCtx := parentCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(baseCtx)

	readAhead := 64 // 32 MiB default at 512 KiB chunks
	if mgr != nil {
		halfLimitChunks := int((mgr.LimitBytes() / ChunkSize) / 2)
		if halfLimitChunks < 24 {
			readAhead = 24
		} else if halfLimitChunks > 192 {
			readAhead = 192
		} else {
			readAhead = halfLimitChunks
		}
	}

	p := &Proxy{
		mgr:             mgr,
		targetURL:       targetURL,
		routePath:       routePath,
		localURL:        "http://" + ln.Addr().String() + routePath,
		ln:              ln,
		client:          client,
		ownClient:       ownClient,
		ctx:             ctx,
		cancel:          cancel,
		maxWorkers:      defaultWorkers,
		readAheadChunks: readAhead,
		demand:          make(map[int]*chunkFlight),
		inFlight:        make(map[int]*chunkFlight),
		cooldown:        make(map[int]time.Time),
		notifyCh:        make(chan struct{}),
		passthrough:     mgr == nil,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", p.serve)
	p.server = &http.Server{Handler: mux}

	if parentCtx != nil {
		p.stopWatch = context.AfterFunc(parentCtx, func() {
			p.Close()
		})
	}

	go func() {
		_ = p.server.Serve(ln)
	}()

	return p, nil
}

// URL returns the local loopback URL for ffmpeg / ExoPlayer.
func (p *Proxy) URL() string {
	return p.localURL
}

// ActiveWorkers returns the current configured max concurrent fetcher workers (2 normally, 1 if throttled).
func (p *Proxy) ActiveWorkers() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.passthrough {
		return 0
	}
	return p.maxWorkers
}

// BufferedFraction returns the contiguous cached frontier ahead of the playhead as a fraction in [0, 1].
func (p *Proxy) BufferedFraction() float64 {
	p.mu.Lock()
	if p.passthrough || p.mgr == nil || p.entry == nil || p.totalSize <= 0 {
		p.mu.Unlock()
		return 0
	}
	mgr := p.mgr
	entry := p.entry
	total := p.totalSize
	cur := p.currentChunk
	p.mu.Unlock()

	endByte := mgr.contiguousCachedEnd(entry, cur)
	if endByte <= 0 {
		return 0
	}
	frac := float64(endByte) / float64(total)
	if frac < 0 {
		return 0
	}
	if frac > 1 {
		return 1
	}
	return frac
}

// Close cancels background read-ahead workers, shuts down the loopback server, and releases the cache entry.
func (p *Proxy) Close() {
	p.closeOnce.Do(func() {
		if p.stopWatch != nil {
			p.stopWatch()
		}
		p.cancel()
		p.broadcast()
		if p.server != nil {
			_ = p.server.Close()
		}
		if p.ln != nil {
			_ = p.ln.Close()
		}
		p.workerWG.Wait()

		p.mu.Lock()
		entry := p.entry
		p.entry = nil
		p.mu.Unlock()
		if p.mgr != nil && entry != nil {
			p.mgr.releaseEntry(entry)
		}
		if p.ownClient {
			if tr, ok := p.client.Transport.(*http.Transport); ok {
				tr.CloseIdleConnections()
			}
		}
	})
}

func (p *Proxy) broadcast() {
	p.mu.Lock()
	ch := p.notifyCh
	p.notifyCh = make(chan struct{})
	p.mu.Unlock()
	close(ch)
}

func (p *Proxy) waitNotify(ctx context.Context) bool {
	p.mu.Lock()
	ch := p.notifyCh
	p.mu.Unlock()
	select {
	case <-ctx.Done():
		return false
	case <-ch:
		return true
	}
}

func (p *Proxy) ensureProbed(reqCtx context.Context) {
	if p.mgr == nil {
		return
	}
	p.probeMu.Lock()
	defer p.probeMu.Unlock()
	if p.probed {
		return
	}
	p.probed = true

	// Use GET with Range: bytes=0-0 because many movie CDNs mishandle HEAD or omit Accept-Ranges.
	probeReq, err := http.NewRequestWithContext(reqCtx, http.MethodGet, p.targetURL, nil)
	if err != nil {
		p.setPassthrough()
		return
	}
	probeReq.Header.Set("User-Agent", scraper.UserAgent)
	probeReq.Header.Set("Range", "bytes=0-0")

	resp, err := p.client.Do(probeReq)
	if err != nil {
		p.setPassthrough()
		return
	}
	_, _ = io.CopyN(io.Discard, resp.Body, 4)
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent {
		p.setPassthrough()
		return
	}
	totalSize, ok := parseTotalSizeFromContentRange(resp.Header.Get("Content-Range"))
	if !ok || totalSize <= 0 {
		p.setPassthrough()
		return
	}

	ct := resp.Header.Get("Content-Type")
	etag := resp.Header.Get("ETag")
	lastMod := resp.Header.Get("Last-Modified")

	entry, err := p.mgr.acquireEntry(p.targetURL, totalSize, ct, etag, lastMod)
	if err != nil {
		p.setPassthrough()
		return
	}

	numChunks := int((totalSize + ChunkSize - 1) / ChunkSize)
	p.mu.Lock()
	p.entry = entry
	p.totalSize = totalSize
	p.contentType = ct
	p.etag = etag
	p.lastModified = lastMod
	p.numChunks = numChunks
	p.passthrough = false
	p.mgr.setProtectedWindow(entry, 0, minInt(numChunks-1, p.readAheadChunks))
	shouldStart := !p.workersStarted
	p.workersStarted = true
	p.mu.Unlock()

	if shouldStart {
		for i := 0; i < defaultWorkers; i++ {
			p.workerWG.Add(1)
			go p.workerLoop(i)
		}
	}
}

func (p *Proxy) setPassthrough() {
	p.mu.Lock()
	p.passthrough = true
	p.mu.Unlock()
}

func (p *Proxy) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != p.routePath {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	reqCtx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stop := context.AfterFunc(p.ctx, cancel)
	defer stop()

	p.ensureProbed(reqCtx)

	p.mu.Lock()
	isPass := p.passthrough
	totalSize := p.totalSize
	ct := p.contentType
	etag := p.etag
	lastMod := p.lastModified
	p.mu.Unlock()

	if isPass {
		p.servePassthrough(reqCtx, w, r)
		return
	}

	start := int64(0)
	end := totalSize - 1
	statusCode := http.StatusOK

	if rngHdr := strings.TrimSpace(r.Header.Get("Range")); rngHdr != "" {
		s, e, ok := parseByteRange(rngHdr, totalSize)
		if !ok {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", totalSize))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		start = s
		end = e
		statusCode = http.StatusPartialContent
	}

	dst := w.Header()
	if ct != "" {
		dst.Set("Content-Type", ct)
	}
	if etag != "" {
		dst.Set("ETag", etag)
	}
	if lastMod != "" {
		dst.Set("Last-Modified", lastMod)
	}
	dst.Set("Accept-Ranges", "bytes")
	dst.Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	if statusCode == http.StatusPartialContent {
		dst.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, totalSize))
	}

	w.WriteHeader(statusCode)
	if r.Method == http.MethodHead {
		return
	}

	// Update playhead and wake workers.
	p.updatePlayhead(int(start / ChunkSize))

	flusher, canFlush := w.(http.Flusher)
	for pos := start; pos <= end; {
		if reqCtx.Err() != nil {
			return
		}
		chunkIdx := int(pos / ChunkSize)
		p.updatePlayhead(chunkIdx)

		data, err := p.ensureChunk(reqCtx, chunkIdx)
		if err != nil {
			return
		}
		chunkStart := int64(chunkIdx) * ChunkSize
		off := pos - chunkStart
		if off < 0 || off >= int64(len(data)) {
			return
		}
		avail := int64(len(data)) - off
		want := end - pos + 1
		if avail > want {
			avail = want
		}
		n, wErr := w.Write(data[off : off+avail])
		if canFlush {
			flusher.Flush()
		}
		if wErr != nil {
			return
		}
		pos += int64(n)
	}
}

func (p *Proxy) servePassthrough(reqCtx context.Context, w http.ResponseWriter, r *http.Request) {
	upReq, err := http.NewRequestWithContext(reqCtx, r.Method, p.targetURL, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	upReq.Header.Set("User-Agent", scraper.UserAgent)
	for _, h := range []string{"Range", "If-Range", "Accept"} {
		if v := r.Header.Get(h); v != "" {
			upReq.Header.Set(h, v)
		}
	}

	resp, err := p.client.Do(upReq)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	dst := w.Header()
	for _, h := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
		if v := resp.Header.Get(h); v != "" {
			dst.Set(h, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func (p *Proxy) updatePlayhead(chunkIdx int) {
	p.mu.Lock()
	if chunkIdx < 0 {
		chunkIdx = 0
	}
	if p.numChunks > 0 && chunkIdx >= p.numChunks {
		chunkIdx = p.numChunks - 1
	}
	changed := chunkIdx != p.currentChunk
	p.currentChunk = chunkIdx
	entry := p.entry
	winMax := minInt(p.numChunks-1, chunkIdx+p.readAheadChunks)
	winMin := chunkIdx - 2
	if winMin < 0 {
		winMin = 0
	}
	p.mu.Unlock()

	if p.mgr != nil && entry != nil {
		p.mgr.setProtectedWindow(entry, winMin, winMax)
	}
	if changed {
		p.broadcast()
	}
}

// workerLoop executes ALL upstream chunk requests (both demand and read-ahead)
// so total concurrent upstream connections NEVER exceed p.maxWorkers.
func (p *Proxy) workerLoop(workerID int) {
	defer p.workerWG.Done()
	for {
		if p.ctx.Err() != nil {
			return
		}
		idx, fl, isDemand := p.claimNextWork(workerID)
		if idx < 0 {
			if !p.waitNotify(p.ctx) {
				return
			}
			continue
		}
		data, err := p.fetchChunkWithRetry(idx, fl, isDemand)
		p.finishFlight(idx, fl, data, err)
	}
}

func (p *Proxy) claimNextWork(workerID int) (int, *chunkFlight, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.passthrough || p.entry == nil || p.numChunks <= 0 {
		return -1, nil, false
	}
	// Strictly respect adaptive worker cap (2 normally, 1 if CDN throttles).
	if workerID >= p.maxWorkers {
		return -1, nil, false
	}

	// Priority 1: serve queued demand chunks (lowest chunk index first).
	if len(p.demand) > 0 {
		bestIdx := -1
		var bestFl *chunkFlight
		for idx, fl := range p.demand {
			if _, busy := p.inFlight[idx]; busy {
				continue
			}
			if bestIdx < 0 || idx < bestIdx {
				bestIdx = idx
				bestFl = fl
			}
		}
		if bestIdx >= 0 {
			delete(p.demand, bestIdx)
			p.inFlight[bestIdx] = bestFl
			p.activeWorkers++
			return bestIdx, bestFl, true
		}
		// All demand entries are already inFlight; yield rather than competing with read-ahead.
		return -1, nil, false
	}

	// Priority 2: read ahead only when no demand chunks are waiting.
	start := p.currentChunk
	if start < 0 {
		start = 0
	}
	end := minInt(p.numChunks-1, start+p.readAheadChunks)
	now := time.Now()
	for idx := start; idx <= end; idx++ {
		if _, busy := p.inFlight[idx]; busy {
			continue
		}
		if until, cooling := p.cooldown[idx]; cooling && now.Before(until) {
			continue
		}
		if p.mgr.hasChunk(p.entry, idx) {
			continue
		}
		fl := &chunkFlight{done: make(chan struct{})}
		p.inFlight[idx] = fl
		p.activeWorkers++
		return idx, fl, false
	}
	return -1, nil, false
}

// ensureChunk returns cached bytes or enqueues a high-priority demand request into the bounded worker pool.
func (p *Proxy) ensureChunk(reqCtx context.Context, idx int) ([]byte, error) {
	p.mu.Lock()
	entry := p.entry
	p.mu.Unlock()

	if data, ok := p.mgr.readChunk(entry, idx); ok {
		return data, nil
	}

	var fl *chunkFlight
	needWake := false
	p.mu.Lock()
	if existing, busy := p.inFlight[idx]; busy {
		fl = existing
		fl.waiters++
		fl.promoted.Store(true)
	} else if existing, queued := p.demand[idx]; queued {
		fl = existing
		fl.waiters++
		fl.promoted.Store(true)
	} else {
		fl = &chunkFlight{done: make(chan struct{}), waiters: 1}
		fl.promoted.Store(true)
		p.demand[idx] = fl
		needWake = true
	}
	p.mu.Unlock()

	if needWake {
		p.broadcast()
	}

	select {
	case <-fl.done:
		p.mu.Lock()
		if fl.waiters > 0 {
			fl.waiters--
		}
		p.mu.Unlock()
		return fl.data, fl.err
	case <-reqCtx.Done():
		p.mu.Lock()
		if fl.waiters > 0 {
			fl.waiters--
		}
		if fl.waiters == 0 && p.demand[idx] == fl {
			delete(p.demand, idx)
		}
		p.mu.Unlock()
		return nil, reqCtx.Err()
	case <-p.ctx.Done():
		p.mu.Lock()
		if fl.waiters > 0 {
			fl.waiters--
		}
		if fl.waiters == 0 && p.demand[idx] == fl {
			delete(p.demand, idx)
		}
		p.mu.Unlock()
		return nil, p.ctx.Err()
	}
}

func (p *Proxy) finishFlight(idx int, fl *chunkFlight, data []byte, err error) {
	fl.data = data
	fl.err = err
	close(fl.done)

	p.mu.Lock()
	delete(p.inFlight, idx)
	if p.demand[idx] == fl {
		delete(p.demand, idx)
	}
	if p.activeWorkers > 0 {
		p.activeWorkers--
	}
	if err != nil && !fl.promoted.Load() {
		p.cooldown[idx] = time.Now().Add(2 * time.Second)
	} else if err == nil {
		delete(p.cooldown, idx)
		p.consecNetErrors = 0
	}
	p.mu.Unlock()
	p.broadcast()
}

func (p *Proxy) throttleDown() {
	p.mu.Lock()
	dropped := false
	if p.maxWorkers > 1 {
		p.maxWorkers = 1
		dropped = true
	}
	p.mu.Unlock()
	if dropped {
		p.broadcast()
	}
	select {
	case <-time.After(750 * time.Millisecond):
	case <-p.ctx.Done():
	}
}

func (p *Proxy) fetchChunkWithRetry(idx int, fl *chunkFlight, isDemand bool) ([]byte, error) {
	p.mu.Lock()
	totalSize := p.totalSize
	entry := p.entry
	p.mu.Unlock()

	start := int64(idx) * ChunkSize
	if start >= totalSize {
		return nil, io.EOF
	}
	end := start + ChunkSize - 1
	if end >= totalSize {
		end = totalSize - 1
	}
	expectedLen := int(end - start + 1)

	var lastErr error
	for attempt := 0; ; attempt++ {
		limit := bgRetryCount
		if isDemand || fl.promoted.Load() {
			limit = demandRetryCount
		}
		if attempt >= limit {
			break
		}
		if p.ctx.Err() != nil {
			return nil, p.ctx.Err()
		}

		// Per-attempt ceiling + per-read idle stall watchdog so half-open CDN sockets never hang forever.
		attemptCtx, attemptCancel := context.WithTimeout(p.ctx, chunkMaxDuration)
		req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, p.targetURL, nil)
		if err != nil {
			attemptCancel()
			return nil, err
		}
		req.Header.Set("User-Agent", scraper.UserAgent)
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))

		resp, err := p.client.Do(req)
		if err != nil {
			attemptCancel()
			lastErr = err
			if p.ctx.Err() != nil {
				return nil, p.ctx.Err()
			}
			p.mu.Lock()
			p.consecNetErrors++
			shouldThrottle := p.consecNetErrors >= 2 && p.maxWorkers > 1
			p.mu.Unlock()
			if shouldThrottle {
				p.throttleDown()
			} else {
				sleepCtx(p.ctx, retryBackoff(attempt, isDemand || fl.promoted.Load()))
			}
			continue
		}

		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == 509 {
			_ = resp.Body.Close()
			attemptCancel()
			lastErr = fmt.Errorf("upstream HTTP %d", resp.StatusCode)
			p.throttleDown()
			if isDemand || fl.promoted.Load() {
				sleepCtx(p.ctx, retryBackoff(attempt, true))
			}
			continue
		}
		if resp.StatusCode == http.StatusOK && start > 0 {
			// Server ignored Range header for a non-zero offset; don't drain gigabytes.
			_ = resp.Body.Close()
			attemptCancel()
			return nil, fmt.Errorf("upstream ignored Range header (HTTP 200) for chunk %d", idx)
		}
		if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			attemptCancel()
			return nil, fmt.Errorf("upstream HTTP %d for chunk %d", resp.StatusCode, idx)
		}

		buf := make([]byte, expectedLen)
		n, rErr := readChunkWithIdleTimeout(resp.Body, buf, attemptCancel)
		_ = resp.Body.Close()
		attemptCancel()

		if rErr != nil && rErr != io.ErrUnexpectedEOF {
			lastErr = rErr
			if p.ctx.Err() != nil {
				return nil, p.ctx.Err()
			}
			sleepCtx(p.ctx, retryBackoff(attempt, isDemand || fl.promoted.Load()))
			continue
		}
		if n != expectedLen {
			lastErr = fmt.Errorf("short chunk %d: got %d want %d", idx, n, expectedLen)
			sleepCtx(p.ctx, retryBackoff(attempt, isDemand || fl.promoted.Load()))
			continue
		}

		if p.mgr != nil && entry != nil {
			_ = p.mgr.writeChunk(entry, idx, buf[:n])
		}
		return buf[:n], nil
	}
	return nil, lastErr
}

func readChunkWithIdleTimeout(body io.Reader, dst []byte, cancelAttempt context.CancelFunc) (int, error) {
	idleTimer := time.AfterFunc(chunkIdleTimeout, cancelAttempt)
	defer idleTimer.Stop()

	total := 0
	for total < len(dst) {
		n, err := body.Read(dst[total:])
		if n > 0 {
			total += n
			idleTimer.Reset(chunkIdleTimeout)
		}
		if err != nil {
			if err == io.EOF {
				if total == len(dst) {
					return total, nil
				}
				return total, io.ErrUnexpectedEOF
			}
			return total, err
		}
	}
	return total, nil
}

func retryBackoff(attempt int, isDemand bool) time.Duration {
	if !isDemand {
		return 600 * time.Millisecond
	}
	if attempt < 0 {
		attempt = 0
	}
	if attempt >= len(demandBackoffs) {
		return demandBackoffs[len(demandBackoffs)-1]
	}
	return demandBackoffs[attempt]
}

func sleepCtx(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

func parseTotalSizeFromContentRange(cr string) (int64, bool) {
	cr = strings.TrimSpace(cr)
	if !strings.HasPrefix(strings.ToLower(cr), "bytes ") {
		return 0, false
	}
	slash := strings.LastIndexByte(cr, '/')
	if slash < 0 || slash+1 >= len(cr) {
		return 0, false
	}
	totalStr := strings.TrimSpace(cr[slash+1:])
	if totalStr == "*" {
		return 0, false
	}
	n, err := strconv.ParseInt(totalStr, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func parseByteRange(hdr string, totalSize int64) (start, end int64, ok bool) {
	if !strings.HasPrefix(strings.ToLower(hdr), "bytes=") || totalSize <= 0 {
		return 0, 0, false
	}
	spec := strings.TrimSpace(hdr[6:])
	if comma := strings.IndexByte(spec, ','); comma >= 0 {
		spec = strings.TrimSpace(spec[:comma])
	}
	dash := strings.IndexByte(spec, '-')
	if dash < 0 {
		return 0, 0, false
	}
	left := strings.TrimSpace(spec[:dash])
	right := strings.TrimSpace(spec[dash+1:])

	if left == "" && right == "" {
		return 0, 0, false
	}
	if left == "" {
		suf, err := strconv.ParseInt(right, 10, 64)
		if err != nil || suf <= 0 {
			return 0, 0, false
		}
		if suf >= totalSize {
			return 0, totalSize - 1, true
		}
		return totalSize - suf, totalSize - 1, true
	}

	s, err := strconv.ParseInt(left, 10, 64)
	if err != nil || s < 0 || s >= totalSize {
		return 0, 0, false
	}
	if right == "" {
		return s, totalSize - 1, true
	}
	e, err := strconv.ParseInt(right, 10, 64)
	if err != nil || e < s {
		return 0, 0, false
	}
	if e >= totalSize {
		e = totalSize - 1
	}
	return s, e, true
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
